import {
  decodePublicMenuItems,
  isCurrencyCode,
  type CurrencyCode,
  type MenuItem,
} from "./menu";

export type PublicQueueType = "TABLE" | "PICKUP";

export type PublicRestaurant = {
  name: string;
  description: string | null;
  logoUrl: string | null;
  isActive: boolean;
  enabledQueueTypes: PublicQueueType[];
  currencyCode: CurrencyCode;
  menuItems: MenuItem[];
};

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

function isPublicQueueType(value: unknown): value is PublicQueueType {
  return value === "TABLE" || value === "PICKUP";
}

export function decodePublicRestaurant(data: unknown): PublicRestaurant {
  if (
    !isRecord(data) ||
    typeof data.name !== "string" ||
    data.name.trim() === "" ||
    (typeof data.description !== "string" && data.description !== null) ||
    (typeof data.logoUrl !== "string" && data.logoUrl !== null) ||
    (typeof data.logoUrl === "string" &&
      !/^\/api\/public\/restaurants\/[a-z0-9]+(?:-[a-z0-9]+)*\/logo(?:\?v=\d+)?$/.test(
        data.logoUrl,
      )) ||
    typeof data.isActive !== "boolean" ||
    !isCurrencyCode(data.currencyCode) ||
    !Array.isArray(data.enabledQueueTypes) ||
    !data.enabledQueueTypes.every(isPublicQueueType) ||
    !Array.isArray(data.menuItems)
  ) {
    throw new TypeError("The restaurant response is invalid.");
  }

  return {
    name: data.name,
    description: data.description,
    logoUrl: data.logoUrl,
    isActive: data.isActive,
    enabledQueueTypes: data.enabledQueueTypes,
    currencyCode: data.currencyCode,
    menuItems: decodePublicMenuItems(data.menuItems),
  };
}
