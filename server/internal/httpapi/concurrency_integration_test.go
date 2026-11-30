package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"restaurant/server/internal/database"
)

type concurrencyFixture struct {
	db                 *sql.DB
	handler            http.Handler
	restaurantID       string
	userID             string
	restaurantSlug     string
	sessionToken       string
	queueID            string
	tableID            string
	publicRequestCount int
}

func TestDatabaseConcurrencyAcceptance(t *testing.T) {
	db := openAcceptanceTestDatabase(t)
	fixture := newConcurrencyFixture(t, db)

	t.Run("call next claims distinct tickets", func(t *testing.T) {
		fixture.createTableTicket(t, "WAITING", 2)
		fixture.createTableTicket(t, "WAITING", 2)
		path := "/api/staff/queues/" + fixture.queueID + "/call-next"

		responses := runConcurrently(
			func() *httptest.ResponseRecorder {
				return fixture.request(http.MethodPost, path, "{}")
			},
			func() *httptest.ResponseRecorder {
				return fixture.request(http.MethodPost, path, "{}")
			},
		)
		seenTickets := make(map[string]struct{}, len(responses))
		for _, response := range responses {
			if response.Code != http.StatusOK {
				t.Fatalf("call-next status = %d, body = %s; want %d",
					response.Code, response.Body.String(), http.StatusOK)
			}
			var envelope struct {
				Data struct {
					TicketID string `json:"ticketId"`
				} `json:"data"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
				t.Fatalf("decode call-next response: %v", err)
			}
			if envelope.Data.TicketID == "" {
				t.Fatal("call-next response omitted ticket ID")
			}
			seenTickets[envelope.Data.TicketID] = struct{}{}
		}
		if len(seenTickets) != 2 {
			t.Fatalf("claimed %d distinct tickets, want 2", len(seenTickets))
		}

		var called int
		if err := db.QueryRow(`
			SELECT count(*) FROM queue_tickets
			WHERE restaurant_id = $1 AND queue_id = $2 AND status = 'CALLED'
		`, fixture.restaurantID, fixture.queueID).Scan(&called); err != nil {
			t.Fatalf("count called tickets: %v", err)
		}
		if called != 2 {
			t.Fatalf("called ticket count = %d, want 2", called)
		}
	})

	t.Run("table assignment conflict is atomic", func(t *testing.T) {
		firstTicketID := fixture.createTableTicket(t, "ARRIVED", 2)
		secondTicketID := fixture.createTableTicket(t, "ARRIVED", 2)
		path := fmt.Sprintf(
			"/api/owner/workspaces/%s/tables/%s/assignments",
			fixture.restaurantSlug,
			fixture.tableID,
		)
		request := func(ticketID string) func() *httptest.ResponseRecorder {
			body := fmt.Sprintf(`{"ticketId":%q}`, ticketID)
			return func() *httptest.ResponseRecorder {
				return fixture.request(http.MethodPost, path, body)
			}
		}
		responses := runConcurrently(request(firstTicketID), request(secondTicketID))

		created := 0
		conflicts := 0
		for _, response := range responses {
			switch response.Code {
			case http.StatusCreated:
				created++
			case http.StatusConflict:
				conflicts++
			default:
				t.Fatalf("assignment status = %d, body = %s; want %d or %d",
					response.Code, response.Body.String(), http.StatusCreated, http.StatusConflict)
			}
		}
		if created != 1 || conflicts != 1 {
			t.Fatalf("assignment outcomes: created=%d conflicts=%d, want one of each", created, conflicts)
		}

		var assignments, seated int
		if err := db.QueryRow(`
			SELECT count(*) FROM table_assignments
			WHERE restaurant_id = $1 AND table_id = $2 AND released_at IS NULL
		`, fixture.restaurantID, fixture.tableID).Scan(&assignments); err != nil {
			t.Fatalf("count active table assignments: %v", err)
		}
		if err := db.QueryRow(`
			SELECT count(*) FROM queue_tickets
			WHERE restaurant_id = $1 AND id IN ($2, $3) AND status = 'SEATED'
		`, fixture.restaurantID, firstTicketID, secondTicketID).Scan(&seated); err != nil {
			t.Fatalf("count seated tickets: %v", err)
		}
		if assignments != 1 || seated != 1 {
			t.Fatalf("assignment state: assignments=%d seated=%d, want 1 each", assignments, seated)
		}
	})

	t.Run("order status transition serializes", func(t *testing.T) {
		orderID := fixture.createOrder(t)
		path := "/api/staff/orders/" + orderID + "/status"
		responses := runConcurrently(
			func() *httptest.ResponseRecorder {
				return fixture.request(http.MethodPatch, path, `{"status":"ACCEPTED"}`)
			},
			func() *httptest.ResponseRecorder {
				return fixture.request(http.MethodPatch, path, `{"status":"ACCEPTED"}`)
			},
		)
		updated := 0
		conflicts := 0
		for _, response := range responses {
			switch response.Code {
			case http.StatusOK:
				updated++
			case http.StatusConflict:
				conflicts++
			default:
				t.Fatalf("order update status = %d, body = %s; want %d or %d",
					response.Code, response.Body.String(), http.StatusOK, http.StatusConflict)
			}
		}
		if updated != 1 || conflicts != 1 {
			t.Fatalf("order outcomes: updated=%d conflicts=%d, want one of each", updated, conflicts)
		}

		var status string
		var auditCount int
		if err := db.QueryRow(`
			SELECT status FROM orders WHERE id = $1 AND restaurant_id = $2
		`, orderID, fixture.restaurantID).Scan(&status); err != nil {
			t.Fatalf("load order status: %v", err)
		}
		if err := db.QueryRow(`
			SELECT count(*) FROM audit_logs
			WHERE restaurant_id = $1 AND resource_id = $2 AND action = 'order.status.updated'
		`, fixture.restaurantID, orderID).Scan(&auditCount); err != nil {
			t.Fatalf("count order audit rows: %v", err)
		}
		if status != "ACCEPTED" || auditCount != 1 {
			t.Fatalf("order result: status=%q audit rows=%d, want ACCEPTED and 1 audit row", status, auditCount)
		}
	})
}

func TestDatabaseTenantIsolationAcceptance(t *testing.T) {
	db := openAcceptanceTestDatabase(t)
	tenantA := newConcurrencyFixture(t, db)
	tenantB := newConcurrencyFixture(t, db)
	waitingTicketID := tenantB.createTableTicket(t, "WAITING", 2)
	arrivedTicketID := tenantB.createTableTicket(t, "ARRIVED", 2)
	orderID := tenantB.createOrder(t)

	t.Run("workspace slug is restricted to the active tenant", func(t *testing.T) {
		path := "/api/owner/workspaces/" + tenantB.restaurantSlug + "/tables"
		response := tenantA.request(http.MethodGet, path, "")
		if response.Code != http.StatusNotFound {
			t.Fatalf("cross-tenant workspace status = %d, body = %s; want %d",
				response.Code, response.Body.String(), http.StatusNotFound)
		}
	})

	t.Run("queue IDs cannot claim another tenant ticket", func(t *testing.T) {
		path := "/api/staff/queues/" + tenantB.queueID + "/call-next"
		response := tenantA.request(http.MethodPost, path, "{}")
		if response.Code != http.StatusConflict {
			t.Fatalf("cross-tenant call-next status = %d, body = %s; want %d",
				response.Code, response.Body.String(), http.StatusConflict)
		}

		assertTenantTicketStatus(t, db, tenantB.restaurantID, waitingTicketID, "WAITING")
	})

	t.Run("table and ticket IDs cannot create cross-tenant assignments", func(t *testing.T) {
		path := fmt.Sprintf(
			"/api/owner/workspaces/%s/tables/%s/assignments",
			tenantA.restaurantSlug,
			tenantB.tableID,
		)
		body := fmt.Sprintf(`{"ticketId":%q}`, arrivedTicketID)
		response := tenantA.request(http.MethodPost, path, body)
		if response.Code != http.StatusConflict {
			t.Fatalf("cross-tenant assignment status = %d, body = %s; want %d",
				response.Code, response.Body.String(), http.StatusConflict)
		}

		path = fmt.Sprintf(
			"/api/owner/workspaces/%s/tables/%s/assignments",
			tenantA.restaurantSlug,
			tenantA.tableID,
		)
		response = tenantA.request(http.MethodPost, path, body)
		if response.Code != http.StatusNotFound {
			t.Fatalf("cross-tenant ticket assignment status = %d, body = %s; want %d",
				response.Code, response.Body.String(), http.StatusNotFound)
		}

		assertTenantTicketStatus(t, db, tenantB.restaurantID, arrivedTicketID, "ARRIVED")
		var assignments int
		if err := db.QueryRow(`
			SELECT count(*) FROM table_assignments
			WHERE restaurant_id = $1 AND queue_ticket_id = $2
		`, tenantB.restaurantID, arrivedTicketID).Scan(&assignments); err != nil {
			t.Fatalf("count cross-tenant assignments: %v", err)
		}
		if assignments != 0 {
			t.Fatalf("cross-tenant assignment count = %d, want 0", assignments)
		}
	})

	t.Run("order IDs cannot update another tenant order", func(t *testing.T) {
		path := "/api/staff/orders/" + orderID + "/status"
		response := tenantA.request(http.MethodPatch, path, `{"status":"ACCEPTED"}`)
		if response.Code != http.StatusNotFound {
			t.Fatalf("cross-tenant order status = %d, body = %s; want %d",
				response.Code, response.Body.String(), http.StatusNotFound)
		}

		var status string
		if err := db.QueryRow(`
			SELECT status FROM orders WHERE id = $1 AND restaurant_id = $2
		`, orderID, tenantB.restaurantID).Scan(&status); err != nil {
			t.Fatalf("load cross-tenant order status: %v", err)
		}
		if status != "PENDING" {
			t.Fatalf("cross-tenant order status changed to %q, want PENDING", status)
		}
	})
}

func assertTenantTicketStatus(t *testing.T, db *sql.DB, restaurantID, ticketID, expected string) {
	t.Helper()
	var status string
	if err := db.QueryRow(`
		SELECT status FROM queue_tickets WHERE id = $1 AND restaurant_id = $2
	`, ticketID, restaurantID).Scan(&status); err != nil {
		t.Fatalf("load tenant ticket status: %v", err)
	}
	if status != expected {
		t.Fatalf("tenant ticket status = %q, want %q", status, expected)
	}
}

func openAcceptanceTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	databaseURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to a disposable database ending in _test")
	}
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	if !strings.HasSuffix(strings.Trim(parsed.Path, "/"), "_test") {
		t.Fatal("TEST_DATABASE_URL must target a database whose name ends in _test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to concurrency test database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close concurrency test database: %v", err)
		}
	})

	migrationsDir, err := filepath.Abs(filepath.Join("..", "..", "migrations"))
	if err != nil {
		t.Fatalf("resolve migrations directory: %v", err)
	}
	if _, err := database.Migrate(ctx, db, migrationsDir); err != nil {
		t.Fatalf("migrate concurrency test database: %v", err)
	}
	return db
}

func newConcurrencyFixture(t *testing.T, db *sql.DB) *concurrencyFixture {
	t.Helper()
	randomSuffix := make([]byte, 8)
	if _, err := rand.Read(randomSuffix); err != nil {
		t.Fatalf("generate concurrency fixture IDs: %v", err)
	}
	suffix := hex.EncodeToString(randomSuffix)
	restaurantSlug := "stage7-" + suffix
	email := "stage7-" + suffix + "@example.test"

	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin concurrency fixture: %v", err)
	}
	defer tx.Rollback()

	fixture := &concurrencyFixture{
		db:             db,
		restaurantSlug: restaurantSlug,
	}
	if err := tx.QueryRow(`
		INSERT INTO restaurants (
			name, slug, timezone, table_queue_enabled, pickup_queue_enabled
		)
		VALUES ('Stage 7 concurrency test', $1, 'UTC', true, true)
		RETURNING id::text
	`, restaurantSlug).Scan(&fixture.restaurantID); err != nil {
		t.Fatalf("create concurrency test restaurant: %v", err)
	}
	if err := tx.QueryRow(`
		INSERT INTO users (name, email, password_hash)
		VALUES ('Stage 7 Test User', $1, 'unused-test-password-hash')
		RETURNING id::text
	`, email).Scan(&fixture.userID); err != nil {
		t.Fatalf("create concurrency test user: %v", err)
	}
	if _, err := tx.Exec(`
		INSERT INTO restaurant_memberships (restaurant_id, user_id, role)
		VALUES ($1, $2, 'OWNER')
	`, fixture.restaurantID, fixture.userID); err != nil {
		t.Fatalf("create concurrency test membership: %v", err)
	}

	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		t.Fatalf("generate concurrency test session: %v", err)
	}
	tokenHash := sha256.Sum256(token)
	fixture.sessionToken = base64.RawURLEncoding.EncodeToString(token)
	clear(token)
	if _, err := tx.Exec(`
		INSERT INTO staff_sessions (user_id, session_token_hash, active_restaurant_id, expires_at)
		VALUES ($1, $2, $3, now() + interval '1 hour')
	`, fixture.userID, tokenHash[:], fixture.restaurantID); err != nil {
		t.Fatalf("create concurrency test session: %v", err)
	}

	businessDate := time.Now().UTC().Format("2006-01-02")
	if err := tx.QueryRow(`
		INSERT INTO queues (restaurant_id, type, business_date)
		VALUES ($1, 'TABLE', $2)
		RETURNING id::text
	`, fixture.restaurantID, businessDate).Scan(&fixture.queueID); err != nil {
		t.Fatalf("create concurrency test queue: %v", err)
	}
	if err := tx.QueryRow(`
		INSERT INTO restaurant_tables (restaurant_id, name, capacity)
		VALUES ($1, 'Test Table', 10)
		RETURNING id::text
	`, fixture.restaurantID).Scan(&fixture.tableID); err != nil {
		t.Fatalf("create concurrency test table: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit concurrency fixture: %v", err)
	}

	fixture.handler = NewHandler(
		db,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		nil,
		false,
	)
	t.Cleanup(func() {
		fixture.cleanup(t)
	})
	return fixture
}

func (fixture *concurrencyFixture) createTableTicket(t *testing.T, status string, partySize int) string {
	t.Helper()
	var sessionID string
	if err := fixture.db.QueryRow(`
		INSERT INTO customer_sessions (restaurant_id, display_name, expires_at)
		VALUES ($1, 'Concurrency Test Guest', now() + interval '1 day')
		RETURNING id::text
	`, fixture.restaurantID).Scan(&sessionID); err != nil {
		t.Fatalf("create concurrency test customer session: %v", err)
	}
	var ticketNumber int64
	if err := fixture.db.QueryRow(`
		SELECT COALESCE(max(ticket_number), 0) + 1
		FROM queue_tickets WHERE queue_id = $1
	`, fixture.queueID).Scan(&ticketNumber); err != nil {
		t.Fatalf("allocate concurrency test ticket number: %v", err)
	}
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		t.Fatalf("generate concurrency test ticket token: %v", err)
	}
	tokenHash := sha256.Sum256(token)
	clear(token)

	var ticketID string
	if err := fixture.db.QueryRow(`
		INSERT INTO queue_tickets (
			restaurant_id, queue_id, customer_session_id, ticket_number,
			public_token_hash, type, status, party_size, expires_at
		)
		VALUES ($1, $2, $3, $4, $5, 'TABLE', $6, $7, now() + interval '1 day')
		RETURNING id::text
	`, fixture.restaurantID, fixture.queueID, sessionID, ticketNumber, tokenHash[:],
		status, partySize).Scan(&ticketID); err != nil {
		t.Fatalf("create concurrency test ticket: %v", err)
	}
	return ticketID
}

func (fixture *concurrencyFixture) createOrder(t *testing.T) string {
	t.Helper()
	pickupCodeHash := sha256.Sum256([]byte("stage7-" + fixture.restaurantSlug))
	var orderID string
	if err := fixture.db.QueryRow(`
		INSERT INTO orders (restaurant_id, business_date, order_number, pickup_code_hash, created_by_user_id)
		VALUES ($1, $2, 1, $3, $4)
		RETURNING id::text
	`, fixture.restaurantID, time.Now().UTC().Format("2006-01-02"), pickupCodeHash[:],
		fixture.userID).Scan(&orderID); err != nil {
		t.Fatalf("create concurrency test order: %v", err)
	}
	return orderID
}

func (fixture *concurrencyFixture) request(method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.AddCookie(&http.Cookie{
		Name:  staffSessionCookieName,
		Value: fixture.sessionToken,
	})
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Requested-With", "XMLHttpRequest")
	response := httptest.NewRecorder()
	fixture.handler.ServeHTTP(response, request)
	return response
}

func (fixture *concurrencyFixture) cleanup(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	statements := []string{
		`DELETE FROM notification_attempts WHERE notification_id IN (SELECT id FROM notifications WHERE restaurant_id = $1)`,
		`DELETE FROM notifications WHERE restaurant_id = $1`,
		`DELETE FROM push_subscriptions WHERE restaurant_id = $1`,
		`DELETE FROM event_outbox WHERE restaurant_id = $1`,
		`DELETE FROM audit_logs WHERE restaurant_id = $1`,
		`DELETE FROM table_assignments WHERE restaurant_id = $1`,
		`DELETE FROM queue_tickets WHERE restaurant_id = $1`,
		`DELETE FROM orders WHERE restaurant_id = $1`,
		`DELETE FROM restaurant_order_counters WHERE restaurant_id = $1`,
		`DELETE FROM customer_sessions WHERE restaurant_id = $1`,
		`DELETE FROM queues WHERE restaurant_id = $1`,
		`DELETE FROM restaurant_tables WHERE restaurant_id = $1`,
		`DELETE FROM restaurant_staff_invitations WHERE restaurant_id = $1`,
		`DELETE FROM staff_sessions WHERE active_restaurant_id = $1`,
		`DELETE FROM restaurant_memberships WHERE restaurant_id = $1`,
	}
	for _, statement := range statements {
		if _, err := fixture.db.ExecContext(ctx, statement, fixture.restaurantID); err != nil {
			t.Errorf("clean up concurrency fixture: %v", err)
		}
	}
	if _, err := fixture.db.ExecContext(ctx,
		`DELETE FROM users WHERE id = $1`, fixture.userID); err != nil {
		t.Errorf("delete concurrency test user: %v", err)
	}
	if _, err := fixture.db.ExecContext(ctx,
		`DELETE FROM restaurants WHERE id = $1`, fixture.restaurantID); err != nil {
		t.Errorf("delete concurrency test restaurant: %v", err)
	}
}

func runConcurrently(requests ...func() *httptest.ResponseRecorder) []*httptest.ResponseRecorder {
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, len(requests))
	for _, makeRequest := range requests {
		go func(makeRequest func() *httptest.ResponseRecorder) {
			<-start
			responses <- makeRequest()
		}(makeRequest)
	}
	close(start)

	results := make([]*httptest.ResponseRecorder, 0, len(requests))
	for range requests {
		results = append(results, <-responses)
	}
	return results
}
