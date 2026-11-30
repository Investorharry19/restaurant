package httpapi

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const maxPickupOrderItems = 25

type createPickupOrderRequest struct {
	DisplayName string                  `json:"displayName"`
	Phone       string                  `json:"phone"`
	Notes       string                  `json:"notes"`
	Items       []createPickupOrderItem `json:"items"`
}

type createPickupOrderItem struct {
	MenuItemID string `json:"menuItemId"`
	Quantity   int    `json:"quantity"`
}

type resolvedPickupOrderItem struct {
	ID             string
	Name           string
	Quantity       int
	UnitPriceCents int64
}

func validatePickupOrderRequest(body createPickupOrderRequest) error {
	if utf8.RuneCountInString(body.DisplayName) < 1 ||
		utf8.RuneCountInString(body.DisplayName) > 120 ||
		utf8.RuneCountInString(body.Phone) > 50 ||
		utf8.RuneCountInString(body.Notes) > 2000 ||
		len(body.Items) < 1 ||
		len(body.Items) > maxPickupOrderItems {
		return invalidPickupOrder()
	}

	seen := make(map[string]struct{}, len(body.Items))
	for _, item := range body.Items {
		if !menuItemIDPattern.MatchString(item.MenuItemID) ||
			item.Quantity < 1 || item.Quantity > 20 {
			return invalidPickupOrder()
		}
		if _, exists := seen[item.MenuItemID]; exists {
			return invalidPickupOrder()
		}
		seen[item.MenuItemID] = struct{}{}
	}
	return nil
}

func invalidPickupOrder() *APIError {
	return &APIError{
		Status:  http.StatusBadRequest,
		Code:    "PICKUP_ORDER_INVALID",
		Message: "Enter your name and choose 1 to 25 menu items with quantities from 1 to 20.",
	}
}

func (controller *publicTicketController) createPickupOrder(w http.ResponseWriter, r *http.Request) {
	setPrivateTicketHeaders(w)
	if !validateBrowserMutation(w, r, controller.logger) {
		return
	}
	if !controller.limiter.allow(requestIP(r)) {
		writeMappedError(w, r, controller.logger, &APIError{
			Status:  http.StatusTooManyRequests,
			Code:    "ORDER_RATE_LIMITED",
			Message: "Too many pickup orders were submitted. Try again later.",
		})
		return
	}
	var body createPickupOrderRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeMappedError(w, r, controller.logger, err)
		return
	}
	body.DisplayName = strings.TrimSpace(customerNamePattern.ReplaceAllString(body.DisplayName, " "))
	body.Phone = strings.TrimSpace(body.Phone)
	body.Notes = strings.TrimSpace(body.Notes)
	if err := validatePickupOrderRequest(body); err != nil {
		writeMappedError(w, r, controller.logger, err)
		return
	}

	tx, err := controller.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("begin customer pickup order: %w", err))
		return
	}
	defer tx.Rollback()

	var restaurantID string
	var timezone string
	var currencyCode string
	var restaurantActive bool
	var pickupEnabled bool
	err = tx.QueryRowContext(r.Context(), `
		SELECT id::text, timezone, currency_code, is_active, pickup_queue_enabled
		FROM restaurants
		WHERE slug = $1
		FOR SHARE
	`, r.PathValue("slug")).Scan(
		&restaurantID,
		&timezone,
		&currencyCode,
		&restaurantActive,
		&pickupEnabled,
	)
	if errors.Is(err, sql.ErrNoRows) {
		writeMappedError(w, r, controller.logger, &APIError{
			Status:  http.StatusNotFound,
			Code:    "RESTAURANT_NOT_FOUND",
			Message: "Restaurant not found.",
		})
		return
	}
	if err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("load restaurant for pickup order: %w", err))
		return
	}
	if !restaurantActive || !pickupEnabled {
		writeMappedError(w, r, controller.logger, &APIError{
			Status:  http.StatusConflict,
			Code:    "QUEUE_UNAVAILABLE",
			Message: "This restaurant is not accepting pickup orders right now.",
		})
		return
	}

	requestedItems := append([]createPickupOrderItem(nil), body.Items...)
	sort.Slice(requestedItems, func(i, j int) bool {
		return requestedItems[i].MenuItemID < requestedItems[j].MenuItemID
	})
	resolvedItems := make(map[string]resolvedPickupOrderItem, len(requestedItems))
	for _, requested := range requestedItems {
		var item resolvedPickupOrderItem
		item.ID = requested.MenuItemID
		item.Quantity = requested.Quantity
		err := tx.QueryRowContext(r.Context(), `
			SELECT name, price_cents
			FROM menu_items
			WHERE id = $1 AND restaurant_id = $2 AND is_available
			FOR SHARE
		`, requested.MenuItemID, restaurantID).Scan(&item.Name, &item.UnitPriceCents)
		if errors.Is(err, sql.ErrNoRows) {
			writeMappedError(w, r, controller.logger, &APIError{
				Status:  http.StatusConflict,
				Code:    "MENU_ITEM_UNAVAILABLE",
				Message: "One or more selected items are no longer available. Review the menu and try again.",
			})
			return
		}
		if err != nil {
			writeMappedError(w, r, controller.logger, fmt.Errorf("load menu item for customer order: %w", err))
			return
		}
		resolvedItems[item.ID] = item
	}

	businessDate, err := restaurantBusinessDate(time.Now(), timezone)
	if err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("calculate pickup business date: %w", err))
		return
	}
	expiresAt := time.Now().UTC().Add(customerRecordTTL)
	var sessionID string
	if err := tx.QueryRowContext(r.Context(), `
		INSERT INTO customer_sessions (restaurant_id, display_name, phone, expires_at)
		VALUES ($1, $2, NULLIF($3, ''), $4)
		RETURNING id::text
	`, restaurantID, body.DisplayName, body.Phone, expiresAt).Scan(&sessionID); err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("create pickup customer session: %w", err))
		return
	}

	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO restaurant_order_counters (restaurant_id, business_date, next_order_number)
		VALUES ($1, $2, 1)
		ON CONFLICT (restaurant_id, business_date) DO NOTHING
	`, restaurantID, businessDate); err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("initialize pickup order counter: %w", err))
		return
	}
	var orderNumber int64
	if err := tx.QueryRowContext(r.Context(), `
		UPDATE restaurant_order_counters
		SET next_order_number = next_order_number + 1
		WHERE restaurant_id = $1 AND business_date = $2
		RETURNING next_order_number - 1
	`, restaurantID, businessDate).Scan(&orderNumber); err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("allocate pickup order number: %w", err))
		return
	}

	pickupCode, err := randomPickupCode()
	if err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("generate pickup order token: %w", err))
		return
	}
	pickupCodeHash := sha256.Sum256([]byte(pickupCode))
	var orderID string
	if err := tx.QueryRowContext(r.Context(), `
		INSERT INTO orders (
			restaurant_id, business_date, order_number, pickup_code_hash,
			notes, currency_code
		)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6)
		RETURNING id::text
	`, restaurantID, businessDate, orderNumber, pickupCodeHash[:],
		body.Notes, currencyCode).Scan(&orderID); err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("create customer pickup order: %w", err))
		return
	}
	for _, requested := range body.Items {
		item := resolvedItems[requested.MenuItemID]
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO order_items (
				order_id, restaurant_id, item_name, quantity, unit_price_cents
			)
			VALUES ($1, $2, $3, $4, $5)
		`, orderID, restaurantID, item.Name, item.Quantity, item.UnitPriceCents); err != nil {
			writeMappedError(w, r, controller.logger, fmt.Errorf("save customer pickup order item: %w", err))
			return
		}
	}

	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO queues (restaurant_id, type, business_date)
		VALUES ($1, 'PICKUP', $2)
		ON CONFLICT (restaurant_id, type, business_date) DO NOTHING
	`, restaurantID, businessDate); err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("create pickup queue: %w", err))
		return
	}
	var queueID string
	var ticketNumber int64
	if err := tx.QueryRowContext(r.Context(), `
		UPDATE queues
		SET next_ticket_number = next_ticket_number + 1
		WHERE restaurant_id = $1 AND type = 'PICKUP' AND business_date = $2 AND is_open
		RETURNING id::text, next_ticket_number - 1
	`, restaurantID, businessDate).Scan(&queueID, &ticketNumber); errors.Is(err, sql.ErrNoRows) {
		writeMappedError(w, r, controller.logger, &APIError{
			Status:  http.StatusConflict,
			Code:    "QUEUE_CLOSED",
			Message: "This pickup queue is not accepting orders right now.",
		})
		return
	} else if err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("allocate pickup ticket number: %w", err))
		return
	}

	tokenString, tokenHash, err := newPublicTicketToken()
	if err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("generate pickup ticket token: %w", err))
		return
	}
	var ticketID string
	if err := tx.QueryRowContext(r.Context(), `
		INSERT INTO queue_tickets (
			restaurant_id, queue_id, customer_session_id, order_id,
			ticket_number, public_token_hash, type, status, expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, 'PICKUP', 'WAITING', $7)
		RETURNING id::text
	`, restaurantID, queueID, sessionID, orderID, ticketNumber, tokenHash[:], expiresAt).Scan(&ticketID); err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("create pickup ticket for customer order: %w", err))
		return
	}
	if err := enqueueRestaurantEvent(
		r.Context(),
		tx,
		restaurantID,
		"",
		"order.created",
		map[string]any{
			"orderId":     orderID,
			"orderNumber": orderNumber,
			"status":      "PENDING",
		},
	); err != nil {
		writeMappedError(w, r, controller.logger, err)
		return
	}
	if err := enqueueRestaurantEvent(
		r.Context(),
		tx,
		restaurantID,
		ticketID,
		"pickup.ticket.created",
		map[string]any{
			"ticketNumber": ticketNumber,
			"type":         "PICKUP",
			"status":       "WAITING",
		},
	); err != nil {
		writeMappedError(w, r, controller.logger, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("commit customer pickup order: %w", err))
		return
	}

	response := createCustomerTicketResponse{
		PublicToken:  tokenString,
		TicketNumber: ticketNumber,
		Type:         "PICKUP",
		Status:       "WAITING",
		ExpiresAt:    expiresAt,
	}
	if err := writeSuccess(w, http.StatusCreated, "Pickup order submitted.", response); err != nil {
		loggerFromContext(r.Context(), controller.logger).ErrorContext(
			r.Context(), "write customer pickup order response", "error", err,
		)
	}
}
