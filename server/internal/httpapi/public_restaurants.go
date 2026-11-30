package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

type publicRestaurant struct {
	Name              string           `json:"name"`
	Description       *string          `json:"description"`
	LogoURL           *string          `json:"logoUrl"`
	CurrencyCode      string           `json:"currencyCode"`
	MenuItems         []publicMenuItem `json:"menuItems"`
	IsActive          bool             `json:"isActive"`
	EnabledQueueTypes []string         `json:"enabledQueueTypes"`
}

type publicRestaurantReader interface {
	FindBySlug(context.Context, string) (publicRestaurant, error)
	FindLogoBySlug(context.Context, string) ([]byte, string, error)
}

func (reader postgresPublicRestaurantReader) FindLogoBySlug(
	ctx context.Context,
	slug string,
) ([]byte, string, error) {
	var data []byte
	var contentType string
	err := reader.db.QueryRowContext(ctx, `
		SELECT logo_data, logo_content_type
		FROM restaurants
		WHERE slug = $1 AND logo_data IS NOT NULL
	`, slug).Scan(&data, &contentType)
	if err != nil {
		return nil, "", err
	}
	return data, contentType, nil
}

type postgresPublicRestaurantReader struct {
	db *sql.DB
}

func (reader postgresPublicRestaurantReader) FindBySlug(
	ctx context.Context,
	slug string,
) (publicRestaurant, error) {
	const query = `
		SELECT id::text, name, description, is_active, table_queue_enabled,
		       pickup_queue_enabled, logo_data IS NOT NULL, updated_at, currency_code
		FROM restaurants
		WHERE slug = $1
	`

	var restaurant publicRestaurant
	var restaurantID string
	var description sql.NullString
	var tableQueueEnabled bool
	var pickupQueueEnabled bool
	var hasLogo bool
	var updatedAt time.Time
	if err := reader.db.QueryRowContext(ctx, query, slug).Scan(
		&restaurantID,
		&restaurant.Name,
		&description,
		&restaurant.IsActive,
		&tableQueueEnabled,
		&pickupQueueEnabled,
		&hasLogo,
		&updatedAt,
		&restaurant.CurrencyCode,
	); err != nil {
		return publicRestaurant{}, err
	}
	restaurant.MenuItems = make([]publicMenuItem, 0)

	if description.Valid {
		restaurant.Description = &description.String
	}
	if hasLogo {
		logoURL := "/api/public/restaurants/" + url.PathEscape(slug) +
			"/logo?v=" + fmt.Sprintf("%d", updatedAt.UnixNano())
		restaurant.LogoURL = &logoURL
	}
	if restaurant.IsActive && pickupQueueEnabled {
		rows, err := reader.db.QueryContext(ctx, `
			SELECT id::text, name, description, price_cents
			FROM menu_items
			WHERE restaurant_id = $1 AND is_available
			ORDER BY created_at, id
		`, restaurantID)
		if err != nil {
			return publicRestaurant{}, fmt.Errorf("list public restaurant menu: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var item publicMenuItem
			var itemDescription sql.NullString
			if err := rows.Scan(
				&item.ID,
				&item.Name,
				&itemDescription,
				&item.PriceCents,
			); err != nil {
				return publicRestaurant{}, fmt.Errorf("scan public restaurant menu item: %w", err)
			}
			if itemDescription.Valid {
				item.Description = &itemDescription.String
			}
			restaurant.MenuItems = append(restaurant.MenuItems, item)
		}
		if err := rows.Err(); err != nil {
			return publicRestaurant{}, fmt.Errorf("read public restaurant menu: %w", err)
		}
	}
	restaurant.EnabledQueueTypes = enabledQueueTypes(tableQueueEnabled, pickupQueueEnabled)
	return restaurant, nil
}

func enabledQueueTypes(tableEnabled, pickupEnabled bool) []string {
	types := make([]string, 0, 2)
	if tableEnabled {
		types = append(types, "TABLE")
	}
	if pickupEnabled {
		types = append(types, "PICKUP")
	}
	return types
}

func registerPublicRestaurantRoutes(
	mux *http.ServeMux,
	reader publicRestaurantReader,
	logger *slog.Logger,
) {
	mux.HandleFunc(
		"GET /api/public/restaurants/{slug}",
		publicRestaurantHandler(reader, logger),
	)
	mux.HandleFunc(
		"GET /api/public/restaurants/{slug}/logo",
		publicRestaurantLogoHandler(reader, logger),
	)
}

func publicRestaurantLogoHandler(reader publicRestaurantReader, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, contentType, err := reader.FindLogoBySlug(r.Context(), r.PathValue("slug"))
		if errors.Is(err, sql.ErrNoRows) {
			writeMappedError(w, r, logger, &APIError{
				Status:  http.StatusNotFound,
				Code:    "RESTAURANT_LOGO_NOT_FOUND",
				Message: "Restaurant logo not found.",
			})
			return
		}
		if err != nil {
			writeMappedError(w, r, logger, fmt.Errorf("load public restaurant logo: %w", err))
			return
		}
		writeRestaurantLogo(w, r, logger, data, contentType, "public, max-age=3600")
	}
}

func publicRestaurantHandler(
	reader publicRestaurantReader,
	logger *slog.Logger,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		restaurant, err := reader.FindBySlug(r.Context(), r.PathValue("slug"))
		if errors.Is(err, sql.ErrNoRows) {
			writeMappedError(w, r, logger, &APIError{
				Status:  http.StatusNotFound,
				Code:    "RESTAURANT_NOT_FOUND",
				Message: "Restaurant not found.",
			})
			return
		}
		if err != nil {
			writeMappedError(w, r, logger, err)
			return
		}
		if restaurant.CurrencyCode == "" {
			restaurant.CurrencyCode = "USD"
		}
		if restaurant.MenuItems == nil {
			restaurant.MenuItems = make([]publicMenuItem, 0)
		}

		if err := writeSuccess(w, http.StatusOK, "Restaurant loaded.", restaurant); err != nil {
			loggerFromContext(r.Context(), logger).ErrorContext(
				r.Context(),
				"write public restaurant response",
				"error", err,
			)
		}
	}
}
