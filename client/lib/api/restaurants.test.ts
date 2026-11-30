import { describe, expect, it } from "vitest";
import { decodePublicRestaurant } from "./restaurants";

describe("decodePublicRestaurant", () => {
  it("decodes a public restaurant and its enabled queue types", () => {
    expect(
      decodePublicRestaurant({
        name: "Sample Restaurant",
        description: "A sample description.",
        logoUrl: "/api/public/restaurants/sample-restaurant/logo",
        isActive: true,
        enabledQueueTypes: ["TABLE", "PICKUP"],
        currencyCode: "USD",
        menuItems: [
          {
            id: "c4c8ddbc-00d0-468c-9bbf-c91a695da60e",
            name: "Margherita pizza",
            description: null,
            priceCents: 1450,
          },
        ],
      }),
    ).toEqual({
      name: "Sample Restaurant",
      description: "A sample description.",
      logoUrl: "/api/public/restaurants/sample-restaurant/logo",
      isActive: true,
      enabledQueueTypes: ["TABLE", "PICKUP"],
      currencyCode: "USD",
      menuItems: [
        {
          id: "c4c8ddbc-00d0-468c-9bbf-c91a695da60e",
          name: "Margherita pizza",
          description: null,
          priceCents: 1450,
        },
      ],
    });
    expect(
      decodePublicRestaurant({
        name: "Sample Restaurant",
        description: null,
        logoUrl:
          "/api/public/restaurants/sample-restaurant/logo?v=1764520000000000000",
        isActive: true,
        enabledQueueTypes: [],
        currencyCode: "USD",
        menuItems: [],
      }).logoUrl,
    ).toBe(
      "/api/public/restaurants/sample-restaurant/logo?v=1764520000000000000",
    );
  });

  it("rejects unknown queue types and incomplete responses", () => {
    expect(() =>
      decodePublicRestaurant({
        name: "Sample Restaurant",
        description: null,
        logoUrl: null,
        isActive: true,
        enabledQueueTypes: ["DELIVERY"],
        currencyCode: "USD",
        menuItems: [],
      }),
    ).toThrow("The restaurant response is invalid.");

    expect(() =>
      decodePublicRestaurant({
        name: "Sample Restaurant",
        description: null,
        logoUrl: "https://example.com/logo.png",
        isActive: true,
        enabledQueueTypes: [],
        currencyCode: "USD",
        menuItems: [],
      }),
    ).toThrow("The restaurant response is invalid.");

    expect(() =>
      decodePublicRestaurant({
        name: "Sample Restaurant",
        description: null,
        logoUrl: null,
        isActive: true,
        enabledQueueTypes: ["PICKUP"],
        currencyCode: "XYZ",
        menuItems: [],
      }),
    ).toThrow("The restaurant response is invalid.");

    expect(() => decodePublicRestaurant({ name: "Sample Restaurant" })).toThrow(
      "The restaurant response is invalid.",
    );
  });
});
