import type { DataDecoder } from "./client";

export const supportedCurrencyCodes = [
  "AED",
  "AUD",
  "BDT",
  "BRL",
  "CAD",
  "CHF",
  "CZK",
  "DKK",
  "EGP",
  "EUR",
  "GBP",
  "GHS",
  "HKD",
  "IDR",
  "INR",
  "KES",
  "LKR",
  "MAD",
  "MYR",
  "NGN",
  "NOK",
  "NPR",
  "NZD",
  "PHP",
  "PKR",
  "PLN",
  "SAR",
  "SEK",
  "SGD",
  "THB",
  "TRY",
  "TWD",
  "UAH",
  "USD",
  "ZAR",
] as const;

export type CurrencyCode = (typeof supportedCurrencyCodes)[number];

export type MenuItem = {
  id: string;
  name: string;
  description: string | null;
  priceCents: number;
};

export type WorkspaceMenuItem = MenuItem & {
  isAvailable: boolean;
  createdAt: string;
};

export type MenuOrderItem = {
  name: string;
  quantity: number;
  unitPriceCents: number;
};

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function isCurrencyCode(value: unknown): value is CurrencyCode {
  return (
    typeof value === "string" &&
    supportedCurrencyCodes.some((code) => code === value)
  );
}

function isMoneyAmount(value: unknown): value is number {
  return (
    typeof value === "number" &&
    Number.isSafeInteger(value) &&
    value >= 1 &&
    value <= 100_000_000
  );
}

function isDate(value: unknown): value is string {
  return typeof value === "string" && Number.isFinite(Date.parse(value));
}

export function decodeMenuItem(value: unknown): MenuItem {
  if (
    !isRecord(value) ||
    typeof value.id !== "string" ||
    !/^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(
      value.id,
    ) ||
    typeof value.name !== "string" ||
    value.name.trim() === "" ||
    (typeof value.description !== "string" && value.description !== null) ||
    (typeof value.description === "string" && value.description.length > 500) ||
    !isMoneyAmount(value.priceCents)
  ) {
    throw new TypeError("The menu item response is invalid.");
  }
  return {
    id: value.id,
    name: value.name,
    description: value.description,
    priceCents: value.priceCents,
  };
}

export const decodePublicMenuItems: DataDecoder<MenuItem[]> = (value) => {
  if (!Array.isArray(value)) {
    throw new TypeError("The public menu response is invalid.");
  }
  return value.map(decodeMenuItem);
};

export const decodeWorkspaceMenuItems: DataDecoder<WorkspaceMenuItem[]> = (
  value,
) => {
  if (!Array.isArray(value)) {
    throw new TypeError("The restaurant menu response is invalid.");
  }
  return value.map((item) => {
    const menuItem = decodeMenuItem(item);
    if (
      !isRecord(item) ||
      typeof item.isAvailable !== "boolean" ||
      !isDate(item.createdAt)
    ) {
      throw new TypeError("The restaurant menu response is invalid.");
    }
    return {
      ...menuItem,
      isAvailable: item.isAvailable,
      createdAt: item.createdAt,
    };
  });
};

export function decodeMenuOrderItems(value: unknown): MenuOrderItem[] {
  if (!Array.isArray(value)) {
    throw new TypeError("The order items response is invalid.");
  }
  return value.map((item) => {
    if (
      !isRecord(item) ||
      typeof item.name !== "string" ||
      item.name.trim() === "" ||
      typeof item.quantity !== "number" ||
      !Number.isSafeInteger(item.quantity) ||
      Number(item.quantity) < 1 ||
      Number(item.quantity) > 20 ||
      !isMoneyAmount(item.unitPriceCents)
    ) {
      throw new TypeError("The order items response is invalid.");
    }
    return {
      name: item.name,
      quantity: item.quantity,
      unitPriceCents: item.unitPriceCents,
    };
  });
}

export function formatMoney(cents: number, currencyCode: CurrencyCode): string {
  return new Intl.NumberFormat(undefined, {
    style: "currency",
    currency: currencyCode,
  }).format(cents / 100);
}
