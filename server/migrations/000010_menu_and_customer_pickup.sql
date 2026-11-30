-- +goose Up
ALTER TABLE restaurants
    ADD COLUMN currency_code text NOT NULL DEFAULT 'USD',
    ADD CONSTRAINT restaurants_currency_code_check CHECK (
        currency_code IN (
            'AED', 'AUD', 'BDT', 'BRL', 'CAD', 'CHF', 'CZK', 'DKK', 'EGP',
            'EUR', 'GBP', 'GHS', 'HKD', 'IDR', 'INR', 'KES', 'LKR', 'MAD',
            'MYR', 'NGN', 'NOK', 'NPR', 'NZD', 'PHP', 'PKR', 'PLN', 'SAR',
            'SEK', 'SGD', 'THB', 'TRY', 'TWD', 'UAH', 'USD', 'ZAR'
        )
    );

ALTER TABLE orders
    ALTER COLUMN created_by_user_id DROP NOT NULL,
    ADD COLUMN currency_code text NOT NULL DEFAULT 'USD',
    ADD CONSTRAINT orders_currency_code_check CHECK (
        currency_code IN (
            'AED', 'AUD', 'BDT', 'BRL', 'CAD', 'CHF', 'CZK', 'DKK', 'EGP',
            'EUR', 'GBP', 'GHS', 'HKD', 'IDR', 'INR', 'KES', 'LKR', 'MAD',
            'MYR', 'NGN', 'NOK', 'NPR', 'NZD', 'PHP', 'PKR', 'PLN', 'SAR',
            'SEK', 'SGD', 'THB', 'TRY', 'TWD', 'UAH', 'USD', 'ZAR'
        )
    );

CREATE TABLE menu_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id uuid NOT NULL REFERENCES restaurants (id) ON DELETE RESTRICT,
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    description text CHECK (description IS NULL OR char_length(description) <= 500),
    price_cents bigint NOT NULL CHECK (price_cents BETWEEN 1 AND 100000000),
    is_available boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, restaurant_id)
);

CREATE INDEX menu_items_restaurant_created_idx
    ON menu_items (restaurant_id, created_at, id);

CREATE TABLE order_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id uuid NOT NULL,
    restaurant_id uuid NOT NULL,
    item_name text NOT NULL CHECK (char_length(item_name) BETWEEN 1 AND 120),
    quantity integer NOT NULL CHECK (quantity BETWEEN 1 AND 20),
    unit_price_cents bigint NOT NULL CHECK (unit_price_cents BETWEEN 1 AND 100000000),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (order_id, restaurant_id)
        REFERENCES orders (id, restaurant_id) ON DELETE RESTRICT
);

CREATE INDEX order_items_order_idx ON order_items (order_id, id);

-- +goose Down
DROP TABLE order_items;
DROP TABLE menu_items;
ALTER TABLE orders
    DROP CONSTRAINT orders_currency_code_check,
    DROP COLUMN currency_code,
    ALTER COLUMN created_by_user_id SET NOT NULL;
ALTER TABLE restaurants
    DROP CONSTRAINT restaurants_currency_code_check,
    DROP COLUMN currency_code;
