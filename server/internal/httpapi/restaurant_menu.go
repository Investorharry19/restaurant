package httpapi

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

var menuItemIDPattern = orderIDPattern

type publicMenuItem struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	PriceCents  int64   `json:"priceCents"`
}

type workspaceMenuItem struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	PriceCents  int64     `json:"priceCents"`
	IsAvailable bool      `json:"isAvailable"`
	CreatedAt   time.Time `json:"createdAt"`
}

type menuItemRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceCents  int64  `json:"priceCents"`
	IsAvailable *bool  `json:"isAvailable"`
}

func (controller *ownerWorkspaceController) listMenuItems(w http.ResponseWriter, r *http.Request) {
	identity, ok := workspaceIdentityFromContext(r.Context())
	if !ok {
		writeMappedError(w, r, controller.logger, workspaceNotFound())
		return
	}

	rows, err := controller.db.QueryContext(r.Context(), `
		SELECT id::text, name, description, price_cents, is_available, created_at
		FROM menu_items
		WHERE restaurant_id = $1
		ORDER BY created_at, id
	`, identity.restaurantID)
	if err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("list restaurant menu items: %w", err))
		return
	}
	defer rows.Close()

	items := make([]workspaceMenuItem, 0)
	for rows.Next() {
		var item workspaceMenuItem
		var description sql.NullString
		if err := rows.Scan(
			&item.ID,
			&item.Name,
			&description,
			&item.PriceCents,
			&item.IsAvailable,
			&item.CreatedAt,
		); err != nil {
			writeMappedError(w, r, controller.logger, fmt.Errorf("scan restaurant menu item: %w", err))
			return
		}
		if description.Valid {
			item.Description = &description.String
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("read restaurant menu items: %w", err))
		return
	}
	if err := writeSuccess(w, http.StatusOK, "Menu loaded.", items); err != nil {
		loggerFromContext(r.Context(), controller.logger).ErrorContext(
			r.Context(), "write restaurant menu response", "error", err,
		)
	}
}

func (controller *ownerWorkspaceController) createMenuItem(w http.ResponseWriter, r *http.Request) {
	if !validateBrowserMutation(w, r, controller.logger) {
		return
	}
	identity, ok := workspaceIdentityFromContext(r.Context())
	if !ok {
		writeMappedError(w, r, controller.logger, workspaceNotFound())
		return
	}
	var body menuItemRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeMappedError(w, r, controller.logger, err)
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	body.Description = strings.TrimSpace(body.Description)
	if err := validateMenuItemRequest(body); err != nil {
		writeMappedError(w, r, controller.logger, err)
		return
	}
	isAvailable := true
	if body.IsAvailable != nil {
		isAvailable = *body.IsAvailable
	}

	tx, err := controller.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("begin menu item creation: %w", err))
		return
	}
	defer tx.Rollback()
	var currencyCode string
	if err := tx.QueryRowContext(r.Context(), `
		SELECT currency_code FROM restaurants
		WHERE id = $1 AND is_active
		FOR SHARE
	`, identity.restaurantID).Scan(&currencyCode); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeMappedError(w, r, controller.logger, workspaceNotFound())
			return
		}
		writeMappedError(w, r, controller.logger, fmt.Errorf("load restaurant currency for menu item: %w", err))
		return
	}

	item, err := insertWorkspaceMenuItem(r, tx, identity.restaurantID, body, isAvailable)
	if err != nil {
		writeMappedError(w, r, controller.logger, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("commit menu item creation: %w", err))
		return
	}
	if err := writeSuccess(w, http.StatusCreated, "Menu item created.", item); err != nil {
		loggerFromContext(r.Context(), controller.logger).ErrorContext(
			r.Context(), "write created menu item response", "error", err,
		)
	}
}

func insertWorkspaceMenuItem(
	r *http.Request,
	tx *sql.Tx,
	restaurantID string,
	body menuItemRequest,
	isAvailable bool,
) (workspaceMenuItem, error) {
	var item workspaceMenuItem
	var description sql.NullString
	err := tx.QueryRowContext(r.Context(), `
		INSERT INTO menu_items (restaurant_id, name, description, price_cents, is_available)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5)
		RETURNING id::text, name, description, price_cents, is_available, created_at
	`, restaurantID, body.Name, body.Description, body.PriceCents, isAvailable).Scan(
		&item.ID,
		&item.Name,
		&description,
		&item.PriceCents,
		&item.IsAvailable,
		&item.CreatedAt,
	)
	if err != nil {
		return workspaceMenuItem{}, fmt.Errorf("insert restaurant menu item: %w", err)
	}
	if description.Valid {
		item.Description = &description.String
	}
	return item, nil
}

func (controller *ownerWorkspaceController) updateMenuItem(w http.ResponseWriter, r *http.Request) {
	if !validateBrowserMutation(w, r, controller.logger) {
		return
	}
	identity, ok := workspaceIdentityFromContext(r.Context())
	if !ok {
		writeMappedError(w, r, controller.logger, workspaceNotFound())
		return
	}
	itemID := r.PathValue("itemID")
	if !menuItemIDPattern.MatchString(itemID) {
		writeMappedError(w, r, controller.logger, menuItemNotFound())
		return
	}
	var body menuItemRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeMappedError(w, r, controller.logger, err)
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	body.Description = strings.TrimSpace(body.Description)
	if err := validateMenuItemRequest(body); err != nil {
		writeMappedError(w, r, controller.logger, err)
		return
	}
	if body.IsAvailable == nil {
		writeMappedError(w, r, controller.logger, invalidMenuItem())
		return
	}

	var item workspaceMenuItem
	var description sql.NullString
	err := controller.db.QueryRowContext(r.Context(), `
		UPDATE menu_items
		SET name = $1,
		    description = NULLIF($2, ''),
		    price_cents = $3,
		    is_available = $4,
		    updated_at = now()
		WHERE id = $5 AND restaurant_id = $6
		RETURNING id::text, name, description, price_cents, is_available, created_at
	`, body.Name, body.Description, body.PriceCents, *body.IsAvailable,
		itemID, identity.restaurantID).Scan(
		&item.ID,
		&item.Name,
		&description,
		&item.PriceCents,
		&item.IsAvailable,
		&item.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		writeMappedError(w, r, controller.logger, menuItemNotFound())
		return
	}
	if err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("update restaurant menu item: %w", err))
		return
	}
	if description.Valid {
		item.Description = &description.String
	}
	if err := writeSuccess(w, http.StatusOK, "Menu item updated.", item); err != nil {
		loggerFromContext(r.Context(), controller.logger).ErrorContext(
			r.Context(), "write updated menu item response", "error", err,
		)
	}
}

func (controller *ownerWorkspaceController) deleteMenuItem(w http.ResponseWriter, r *http.Request) {
	if !validateBrowserMutation(w, r, controller.logger) {
		return
	}
	identity, ok := workspaceIdentityFromContext(r.Context())
	if !ok {
		writeMappedError(w, r, controller.logger, workspaceNotFound())
		return
	}
	itemID := r.PathValue("itemID")
	if !menuItemIDPattern.MatchString(itemID) {
		writeMappedError(w, r, controller.logger, menuItemNotFound())
		return
	}
	result, err := controller.db.ExecContext(r.Context(), `
		DELETE FROM menu_items WHERE id = $1 AND restaurant_id = $2
	`, itemID, identity.restaurantID)
	if err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("delete restaurant menu item: %w", err))
		return
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		writeMappedError(w, r, controller.logger, fmt.Errorf("check deleted menu item: %w", err))
		return
	}
	if rowsAffected == 0 {
		writeMappedError(w, r, controller.logger, menuItemNotFound())
		return
	}
	if err := writeSuccess(w, http.StatusOK, "Menu item removed.", struct{}{}); err != nil {
		loggerFromContext(r.Context(), controller.logger).ErrorContext(
			r.Context(), "write deleted menu item response", "error", err,
		)
	}
}

func validateMenuItemRequest(body menuItemRequest) error {
	if utf8.RuneCountInString(body.Name) < 1 ||
		utf8.RuneCountInString(body.Name) > 120 ||
		utf8.RuneCountInString(body.Description) > 500 ||
		body.PriceCents < 1 ||
		body.PriceCents > 100_000_000 {
		return invalidMenuItem()
	}
	return nil
}

func invalidMenuItem() *APIError {
	return &APIError{
		Status:  http.StatusBadRequest,
		Code:    "MENU_ITEM_INVALID",
		Message: "Enter an item name, an optional description of at most 500 characters, and a price greater than zero.",
	}
}

func menuItemNotFound() *APIError {
	return &APIError{
		Status:  http.StatusNotFound,
		Code:    "MENU_ITEM_NOT_FOUND",
		Message: "This menu item is not available in the restaurant workspace.",
	}
}
