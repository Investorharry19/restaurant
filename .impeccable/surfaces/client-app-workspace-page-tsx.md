---
version: 1
slug: "client-app-workspace-page-tsx"
primary_target: "client/app/workspace/[slug]/page.tsx"
related_targets:
  - "client/app/application/[token]/application-status.tsx"
  - "client/app/workspace/[slug]/workspace.tsx"
---

Scope: The authenticated restaurant owner workspace after platform approval. Mode: Operate. Success is an owner opening the correct restaurant workspace, sharing its live guest entry, and managing supported restaurant work without crossing tenant boundaries.

## Direction contract

THESIS: Keep active services on one readable live board; make the guest entry, QR, and every management area one clear action away.

WORLD: Inherit the established white, ink `#222222`, coral `#ff385c`, hairline, soft-corner system in `design.md`. Use the product's existing sans typography, restrained elevation, and 48px primary controls. Do not introduce a separate palette or logo.

FIRST VIEWPORT: A restaurant identity and live service summary sit above stable table-waitlist and pickup-order lanes. A compact guest-entry panel exposes the public page and downloadable QR. Persistent task navigation reaches tables, orders, staff, notifications, analytics, and restaurant settings.

VISITOR PATH: Open the workspace from an approved application or after owner sign-in. Review today's service state, share the live restaurant page or QR, and move to the relevant queue, table, order, staff, history, analytics, or settings task. The Go API resolves the authenticated owner's restaurant membership on every private operation.

STATES: Owner session loading, unauthenticated redirect, missing or inactive restaurant membership, initial setup, no active tickets, empty tables, no orders, no staff beyond owner, no notification history, stale/live refresh, profile validation, save success/failure, invitation delivery, unsupported operations, and API failure all have explicit UI.

SIGNATURE INTERACTION: The two queue lanes keep stable columns while statuses update in place. Guest entry exposes one copy-link action and a printable, scannable restaurant QR.

HONEST RISK: Never fabricate operational activity. Show explicit empty or not-yet-configured states when the backend has no data; never claim real-time updates or notification delivery unless implemented. Every API access and mutation is scoped to an active restaurant membership and role.
