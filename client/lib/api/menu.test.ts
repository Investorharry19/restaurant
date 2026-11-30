import { describe, expect, it } from "vitest";
import {
  decodeMenuOrderItems,
  decodePublicMenuItems,
  decodeWorkspaceMenuItems,
} from "./menu";

describe("menu API decoders", () => {
  const item = {
    id: "c4c8ddbc-00d0-468c-9bbf-c91a695da60e",
    name: "Margherita pizza",
    description: "Tomato, basil, and mozzarella.",
    priceCents: 1450,
  };

  it("decodes customer-facing and manager menu items", () => {
    expect(decodePublicMenuItems([item])).toEqual([item]);
    expect(
      decodeWorkspaceMenuItems([
        { ...item, isAvailable: false, createdAt: "2026-01-01T12:00:00Z" },
      ]),
    ).toMatchObject([{ ...item, isAvailable: false }]);
  });

  it("rejects malformed menu prices and order quantities", () => {
    expect(() => decodePublicMenuItems([{ ...item, priceCents: 0 }])).toThrow(
      "The menu item response is invalid.",
    );
    expect(() =>
      decodeMenuOrderItems([
        { name: "Margherita pizza", quantity: 21, unitPriceCents: 1450 },
      ]),
    ).toThrow("The order items response is invalid.");
  });
});
