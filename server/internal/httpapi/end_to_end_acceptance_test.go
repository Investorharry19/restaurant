package httpapi

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"restaurant/server/internal/push"
	"restaurant/server/internal/realtime"
)

type acceptanceResolver struct{}

func (acceptanceResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}}, nil
}

type acceptancePushSender struct {
	mu        sync.Mutex
	responses map[string][]int
	calls     map[string]int
	payloads  chan []byte
}

func newAcceptancePushSender() *acceptancePushSender {
	return &acceptancePushSender{
		responses: map[string][]int{
			"https://push.example.test/table":   {http.StatusCreated},
			"https://push.example.test/expired": {http.StatusGone},
			"https://push.example.test/pickup":  {http.StatusServiceUnavailable, http.StatusCreated},
		},
		calls:    make(map[string]int),
		payloads: make(chan []byte, 8),
	}
}

func (sender *acceptancePushSender) SendNotification(
	ctx context.Context,
	payload []byte,
	subscription *webpush.Subscription,
	_ *webpush.Options,
) (*http.Response, error) {
	sender.mu.Lock()
	statuses := sender.responses[subscription.Endpoint]
	call := sender.calls[subscription.Endpoint]
	sender.calls[subscription.Endpoint]++
	sender.mu.Unlock()
	if len(statuses) == 0 {
		return nil, fmt.Errorf("unexpected push endpoint %q", subscription.Endpoint)
	}
	if call >= len(statuses) {
		call = len(statuses) - 1
	}
	select {
	case sender.payloads <- append([]byte(nil), payload...):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return &http.Response{
		StatusCode: statuses[call],
		Body:       io.NopCloser(strings.NewReader("")),
	}, nil
}

func TestDatabaseCustomerStaffPushAcceptance(t *testing.T) {
	db := openAcceptanceTestDatabase(t)
	fixture := newConcurrencyFixture(t, db)
	resolver := acceptanceResolver{}
	tokenEncryptionKey := []byte("0123456789abcdef0123456789abcdef")
	eventHub := realtime.NewHub()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	fixture.handler = NewHandlerWithPush(
		db,
		logger,
		nil,
		false,
		24*time.Hour,
		"",
		"https://restaurant.example.test",
		nil,
		eventHub,
		PushSettings{
			VAPIDPublicKey:     "acceptance-public-key",
			TokenEncryptionKey: tokenEncryptionKey,
			EndpointResolver:   resolver,
		},
	)

	restaurantResponse := fixture.publicRequest(
		http.MethodGet,
		"/api/public/restaurants/"+fixture.restaurantSlug,
		"",
	)
	assertAcceptanceStatus(t, restaurantResponse, http.StatusOK)

	tableTicket := fixture.createCustomerTicket(t, `{"type":"TABLE","displayName":"Guest","partySize":2}`)
	status := fixture.getCustomerTicket(t, tableTicket.PublicToken)
	if status != "WAITING" {
		t.Fatalf("new table ticket status = %q, want WAITING", status)
	}

	tableEndpoint := "https://push.example.test/table"
	expiredEndpoint := "https://push.example.test/expired"
	for _, endpoint := range []string{tableEndpoint, tableEndpoint, expiredEndpoint} {
		response := fixture.savePushSubscription(t, tableTicket.PublicToken, endpoint)
		assertAcceptanceStatus(t, response, http.StatusOK)
	}
	workerContext, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	publisher := realtime.NewPublisher(db, logger, eventHub)
	go publisher.Run(workerContext)
	assertPendingOutboxPublished(t, db, fixture.restaurantID)

	var activeTableSubscriptions int
	if err := db.QueryRow(`
		SELECT count(*) FROM push_subscriptions
		WHERE restaurant_id = $1 AND endpoint = $2 AND is_active
	`, fixture.restaurantID, tableEndpoint).Scan(&activeTableSubscriptions); err != nil {
		t.Fatalf("count renewed table subscriptions: %v", err)
	}
	if activeTableSubscriptions != 1 {
		t.Fatalf("active renewed table subscriptions = %d, want 1", activeTableSubscriptions)
	}

	streamWriter, cancelStream, streamDone := fixture.startTicketStream(t, tableTicket.PublicToken)
	defer func() {
		cancelStream()
		select {
		case <-streamDone:
		case <-time.After(time.Second):
			t.Error("ticket event stream did not stop after cancellation")
		}
	}()

	callResponse := fixture.request(
		http.MethodPost,
		"/api/staff/queues/"+fixture.queueID+"/call-next",
		"{}",
	)
	assertAcceptanceStatus(t, callResponse, http.StatusOK)
	var called struct {
		TicketID string `json:"ticketId"`
	}
	decodeAcceptanceData(t, callResponse, &called)
	if called.TicketID == "" {
		t.Fatal("call-next response omitted ticket ID")
	}
	select {
	case <-streamWriter.flushed:
	case <-time.After(3 * time.Second):
		t.Fatal("customer event stream did not receive the call event")
	}
	cancelStream()
	select {
	case <-streamDone:
	case <-time.After(time.Second):
		t.Fatal("ticket event stream did not stop after cancellation")
	}
	if !strings.Contains(streamWriter.Body.String(), `"status":"CALLED"`) {
		t.Fatalf("ticket event stream omitted CALLED status: %s", streamWriter.Body.String())
	}
	if status := fixture.getCustomerTicket(t, tableTicket.PublicToken); status != "CALLED" {
		t.Fatalf("called table ticket status = %q, want CALLED", status)
	}
	assertNotificationStatus(t, db, called.TicketID+":TABLE_CALLED", "PENDING")

	sender := newAcceptancePushSender()
	worker, err := push.NewWorkerWithSender(
		db,
		logger,
		push.Settings{
			AppBaseURL:         "https://restaurant.example.test",
			VAPIDPublicKey:     "acceptance-public-key",
			VAPIDPrivateKey:    "acceptance-private-key",
			VAPIDSubject:       "mailto:acceptance@example.test",
			TokenEncryptionKey: tokenEncryptionKey,
		},
		sender,
		resolver,
	)
	if err != nil {
		t.Fatalf("create push worker with acceptance sender: %v", err)
	}
	go worker.Run(workerContext)
	assertNotificationStatusEventually(t, db, called.TicketID+":TABLE_CALLED", "SENT")
	assertAttemptOutcomeCount(t, db, called.TicketID+":TABLE_CALLED", "SENT", 1)
	assertAttemptOutcomeCount(t, db, called.TicketID+":TABLE_CALLED", "INVALID", 1)
	assertSubscriptionActive(t, db, expiredEndpoint, false)

	arrivedResponse := fixture.request(
		http.MethodPatch,
		"/api/owner/workspaces/"+fixture.restaurantSlug+"/queue/"+called.TicketID,
		`{"status":"ARRIVED"}`,
	)
	assertAcceptanceStatus(t, arrivedResponse, http.StatusOK)
	assignmentResponse := fixture.request(
		http.MethodPost,
		"/api/owner/workspaces/"+fixture.restaurantSlug+"/tables/"+fixture.tableID+"/assignments",
		fmt.Sprintf(`{"ticketId":%q}`, called.TicketID),
	)
	assertAcceptanceStatus(t, assignmentResponse, http.StatusCreated)
	if status := fixture.getCustomerTicket(t, tableTicket.PublicToken); status != "SEATED" {
		t.Fatalf("table ticket after assignment = %q, want SEATED", status)
	}

	orderResponse := fixture.request(
		http.MethodPost,
		"/api/owner/workspaces/"+fixture.restaurantSlug+"/orders",
		`{"notes":"Acceptance pickup order"}`,
	)
	assertAcceptanceStatus(t, orderResponse, http.StatusCreated)
	var order struct {
		ID         string `json:"id"`
		PickupCode string `json:"pickupCode"`
	}
	decodeAcceptanceData(t, orderResponse, &order)
	if order.ID == "" || order.PickupCode == "" {
		t.Fatal("order creation response omitted its ID or pickup code")
	}

	pickupTicket := fixture.createCustomerTicket(
		t,
		fmt.Sprintf(
			`{"type":"PICKUP","displayName":"Pickup Guest","pickupCode":%q}`,
			order.PickupCode,
		),
	)
	if status := fixture.getCustomerTicket(t, pickupTicket.PublicToken); status != "WAITING" {
		t.Fatalf("new pickup ticket status = %q, want WAITING", status)
	}
	assertAcceptanceStatus(
		t,
		fixture.savePushSubscription(t, pickupTicket.PublicToken, "https://push.example.test/pickup"),
		http.StatusOK,
	)
	assertAcceptanceStatus(
		t,
		fixture.savePushSubscription(t, pickupTicket.PublicToken, "https://push.example.test/pickup"),
		http.StatusOK,
	)

	for _, orderStatus := range []string{"ACCEPTED", "PREPARING", "READY"} {
		response := fixture.request(
			http.MethodPatch,
			"/api/owner/workspaces/"+fixture.restaurantSlug+"/orders/"+order.ID+"/status",
			fmt.Sprintf(`{"status":%q}`, orderStatus),
		)
		assertAcceptanceStatus(t, response, http.StatusOK)
	}
	var pickupTicketID string
	if err := db.QueryRow(`
		SELECT id::text FROM queue_tickets WHERE order_id = $1
	`, order.ID).Scan(&pickupTicketID); err != nil {
		t.Fatalf("load pickup ticket ID: %v", err)
	}
	pickupNotificationKey := pickupTicketID + ":PICKUP_READY"
	if status := fixture.getCustomerTicket(t, pickupTicket.PublicToken); status != "READY" {
		t.Fatalf("pickup ticket after READY transition = %q, want READY", status)
	}
	assertNotificationRetryEventually(t, db, pickupNotificationKey)
	if _, err := db.Exec(`
		UPDATE notifications SET next_attempt_at = now()
		WHERE idempotency_key = $1 AND status = 'PENDING'
	`, pickupNotificationKey); err != nil {
		t.Fatalf("make retry due for acceptance: %v", err)
	}
	assertNotificationStatusEventually(t, db, pickupNotificationKey, "SENT")
	assertAttemptOutcomeCount(t, db, pickupNotificationKey, "RETRY", 1)
	assertAttemptOutcomeCount(t, db, pickupNotificationKey, "SENT", 1)

	pickupCompleteResponse := fixture.request(
		http.MethodPatch,
		"/api/owner/workspaces/"+fixture.restaurantSlug+"/orders/"+order.ID+"/status",
		`{"status":"PICKED_UP"}`,
	)
	assertAcceptanceStatus(t, pickupCompleteResponse, http.StatusOK)
	if status := fixture.getCustomerTicket(t, pickupTicket.PublicToken); status != "PICKED_UP" {
		t.Fatalf("pickup ticket after completion = %q, want PICKED_UP", status)
	}

	payloads := make([]map[string]string, 0, 4)
	for range 4 {
		select {
		case payload := <-sender.payloads:
			var decoded map[string]string
			if err := json.Unmarshal(payload, &decoded); err != nil {
				t.Fatalf("decode fake push payload: %v", err)
			}
			payloads = append(payloads, decoded)
		case <-time.After(2 * time.Second):
			t.Fatal("fake sender did not receive all expected push attempts")
		}
	}
	assertPayloadHasTicketLink(t, payloads, tableTicket.PublicToken)
	assertPayloadHasTicketLink(t, payloads, pickupTicket.PublicToken)

	var activePickupSubscriptions int
	if err := db.QueryRow(`
		SELECT count(*) FROM push_subscriptions
		WHERE queue_ticket_id = $1 AND is_active
	`, pickupTicketID).Scan(&activePickupSubscriptions); err != nil {
		t.Fatalf("count renewed pickup subscriptions: %v", err)
	}
	if activePickupSubscriptions != 1 {
		t.Fatalf("active pickup subscriptions = %d, want 1 after renewal", activePickupSubscriptions)
	}
}

type acceptanceTicket struct {
	PublicToken string `json:"publicToken"`
}

func (fixture *concurrencyFixture) publicRequest(method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	fixture.publicRequestCount++
	request.RemoteAddr = fmt.Sprintf("192.0.2.%d:1234", fixture.publicRequestCount%250)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Requested-With", "XMLHttpRequest")
	response := httptest.NewRecorder()
	fixture.handler.ServeHTTP(response, request)
	return response
}

func (fixture *concurrencyFixture) createCustomerTicket(t *testing.T, body string) acceptanceTicket {
	t.Helper()
	response := fixture.publicRequest(
		http.MethodPost,
		"/api/public/restaurants/"+fixture.restaurantSlug+"/queue-tickets",
		body,
	)
	assertAcceptanceStatus(t, response, http.StatusCreated)
	var ticket acceptanceTicket
	decodeAcceptanceData(t, response, &ticket)
	if ticket.PublicToken == "" {
		t.Fatal("customer ticket response omitted its public token")
	}
	return ticket
}

func (fixture *concurrencyFixture) getCustomerTicket(t *testing.T, token string) string {
	t.Helper()
	response := fixture.publicRequest(
		http.MethodGet,
		"/api/public/tickets/"+token,
		"",
	)
	assertAcceptanceStatus(t, response, http.StatusOK)
	var ticket struct {
		Status string `json:"status"`
	}
	decodeAcceptanceData(t, response, &ticket)
	return ticket.Status
}

func (fixture *concurrencyFixture) savePushSubscription(
	t *testing.T,
	token string,
	endpoint string,
) *httptest.ResponseRecorder {
	t.Helper()
	publicKey := base64.RawURLEncoding.EncodeToString(append([]byte{4}, make([]byte, 64)...))
	authKey := base64.RawURLEncoding.EncodeToString(make([]byte, 16))
	body := fmt.Sprintf(
		`{"endpoint":%q,"keys":{"p256dh":%q,"auth":%q}}`,
		endpoint,
		publicKey,
		authKey,
	)
	return fixture.publicRequest(
		http.MethodPut,
		"/api/public/tickets/"+token+"/push-subscriptions",
		body,
	)
}

func (fixture *concurrencyFixture) startTicketStream(
	t *testing.T,
	token string,
) (*streamTestWriter, context.CancelFunc, <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/public/tickets/"+token+"/events",
		nil,
	).WithContext(ctx)
	writer := &streamTestWriter{
		ResponseRecorder: httptest.NewRecorder(),
		flushed:          make(chan struct{}, 4),
	}
	done := make(chan struct{})
	go func() {
		fixture.handler.ServeHTTP(writer, request)
		close(done)
	}()
	select {
	case <-writer.flushed:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("ticket event stream did not flush its connection comment")
	}
	return writer, cancel, done
}

func assertAcceptanceStatus(t *testing.T, response *httptest.ResponseRecorder, expected int) {
	t.Helper()
	if response.Code != expected {
		t.Fatalf("response status = %d, body = %s; want %d", response.Code, response.Body.String(), expected)
	}
}

func decodeAcceptanceData(t *testing.T, response *httptest.ResponseRecorder, destination any) {
	t.Helper()
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response envelope: %v", err)
	}
	if err := json.Unmarshal(envelope.Data, destination); err != nil {
		t.Fatalf("decode response data: %v", err)
	}
}

func assertNotificationStatus(t *testing.T, db *sql.DB, idempotencyKey, expected string) {
	t.Helper()
	var status string
	if err := db.QueryRow(`
		SELECT status FROM notifications WHERE idempotency_key = $1
	`, idempotencyKey).Scan(&status); err != nil {
		t.Fatalf("load notification %q: %v", idempotencyKey, err)
	}
	if status != expected {
		t.Fatalf("notification %q status = %q, want %q", idempotencyKey, status, expected)
	}
}

func assertPendingOutboxPublished(t *testing.T, db *sql.DB, restaurantID string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var pending int
		err := db.QueryRow(`
			SELECT count(*) FROM event_outbox
			WHERE restaurant_id = $1 AND published_at IS NULL
		`, restaurantID).Scan(&pending)
		if err == nil && pending == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("realtime publisher did not drain the acceptance outbox")
}

func assertNotificationStatusEventually(t *testing.T, db *sql.DB, idempotencyKey, expected string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var status string
		err := db.QueryRow(`
			SELECT status FROM notifications WHERE idempotency_key = $1
		`, idempotencyKey).Scan(&status)
		if err == nil && status == expected {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	assertNotificationStatus(t, db, idempotencyKey, expected)
}

func assertNotificationRetryEventually(t *testing.T, db *sql.DB, idempotencyKey string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var status, errorCode string
		var attemptCount int
		err := db.QueryRow(`
			SELECT status, COALESCE(last_error_code, ''), attempt_count
			FROM notifications WHERE idempotency_key = $1
		`, idempotencyKey).Scan(&status, &errorCode, &attemptCount)
		if err == nil && status == "PENDING" && errorCode == "PROVIDER_TEMPORARY_FAILURE" &&
			attemptCount == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("notification %q was not scheduled for a transient retry", idempotencyKey)
}

func assertAttemptOutcomeCount(
	t *testing.T,
	db *sql.DB,
	idempotencyKey string,
	outcome string,
	expected int,
) {
	t.Helper()
	var count int
	if err := db.QueryRow(`
		SELECT count(*)
		FROM notification_attempts a
		JOIN notifications n ON n.id = a.notification_id
		WHERE n.idempotency_key = $1 AND a.outcome = $2
	`, idempotencyKey, outcome).Scan(&count); err != nil {
		t.Fatalf("count %s attempts for %q: %v", outcome, idempotencyKey, err)
	}
	if count != expected {
		t.Fatalf("notification %q has %d %s attempts, want %d", idempotencyKey, count, outcome, expected)
	}
}

func assertSubscriptionActive(t *testing.T, db *sql.DB, endpoint string, expected bool) {
	t.Helper()
	var active bool
	if err := db.QueryRow(`
		SELECT is_active FROM push_subscriptions WHERE endpoint = $1
	`, endpoint).Scan(&active); err != nil {
		t.Fatalf("load push subscription: %v", err)
	}
	if active != expected {
		t.Fatalf("push subscription %q active = %t, want %t", endpoint, active, expected)
	}
}

func assertPayloadHasTicketLink(t *testing.T, payloads []map[string]string, token string) {
	t.Helper()
	expected := "https://restaurant.example.test/t/" + token
	for _, payload := range payloads {
		if payload["url"] == expected {
			return
		}
	}
	t.Fatalf("fake push payloads did not contain link %q", expected)
}
