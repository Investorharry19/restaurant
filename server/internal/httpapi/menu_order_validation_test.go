package httpapi

import "testing"

func TestValidateMenuItemRequest(t *testing.T) {
	tests := []struct {
		name    string
		request menuItemRequest
		valid   bool
	}{
		{
			name:    "valid price and item name",
			request: menuItemRequest{Name: "Margherita pizza", PriceCents: 1450},
			valid:   true,
		},
		{
			name:    "zero price",
			request: menuItemRequest{Name: "Margherita pizza", PriceCents: 0},
		},
		{
			name: "price exceeds limit",
			request: menuItemRequest{
				Name:       "Margherita pizza",
				PriceCents: 100_000_001,
			},
		},
		{
			name:    "empty item name",
			request: menuItemRequest{Name: "", PriceCents: 1450},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateMenuItemRequest(test.request)
			if test.valid && err != nil {
				t.Fatalf("expected valid menu item, got %v", err)
			}
			if !test.valid && err == nil {
				t.Fatal("expected invalid menu item")
			}
		})
	}
}

func TestValidatePickupOrderRequest(t *testing.T) {
	itemID := "c4c8ddbc-00d0-468c-9bbf-c91a695da60e"
	validRequest := createPickupOrderRequest{
		DisplayName: "Alex",
		Items: []createPickupOrderItem{
			{MenuItemID: itemID, Quantity: 2},
		},
	}

	if err := validatePickupOrderRequest(validRequest); err != nil {
		t.Fatalf("expected valid pickup order, got %v", err)
	}

	tests := []struct {
		name    string
		request createPickupOrderRequest
	}{
		{
			name: "empty item list",
			request: createPickupOrderRequest{
				DisplayName: "Alex",
			},
		},
		{
			name: "quantity above limit",
			request: createPickupOrderRequest{
				DisplayName: "Alex",
				Items: []createPickupOrderItem{
					{MenuItemID: itemID, Quantity: 21},
				},
			},
		},
		{
			name: "duplicate item",
			request: createPickupOrderRequest{
				DisplayName: "Alex",
				Items: []createPickupOrderItem{
					{MenuItemID: itemID, Quantity: 1},
					{MenuItemID: itemID, Quantity: 2},
				},
			},
		},
		{
			name: "malformed item ID",
			request: createPickupOrderRequest{
				DisplayName: "Alex",
				Items: []createPickupOrderItem{
					{MenuItemID: "not-a-uuid", Quantity: 1},
				},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := validatePickupOrderRequest(test.request); err == nil {
				t.Fatal("expected invalid pickup order")
			}
		})
	}
}

func TestSupportedMenuCurrenciesUseTwoDecimalCurrencyCodes(t *testing.T) {
	for _, currencyCode := range []string{"USD", "EUR", "CAD"} {
		if !supportedMenuCurrency(currencyCode) {
			t.Errorf("supportedMenuCurrency(%q) = false, want true", currencyCode)
		}
	}
	for _, currencyCode := range []string{"usd", "JPY", "KWD"} {
		if supportedMenuCurrency(currencyCode) {
			t.Errorf("supportedMenuCurrency(%q) = true, want false", currencyCode)
		}
	}
}
