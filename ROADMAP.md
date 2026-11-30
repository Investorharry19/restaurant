# Delivery Roadmap

This is the durable progress record for implementing `prd.md` and `design.md`. Work one milestone at a time; update this file before ending each implementation session.

## Current position

- **Active workstream:** Phase 7 — Hardening and deployment
- **Status:** End-to-end database acceptance passed for migrations 1–9, concurrency, tenant isolation, realtime, and the push worker harness. Physical device push and external Resend delivery remain environment-dependent.
- **Next task:** Configure Resend and VAPID credentials, then verify the remaining live-device and email/onboarding acceptance flows.
- **Decision rule:** The PRD defines behavior and engineering constraints; `design.md` governs every frontend visual decision. Ask before changing either source of truth.

## Project shape

- `client/`: Next.js App Router, TypeScript, customer and staff experiences.
- `server/`: Go modular monolith; standard-library `net/http`; PostgreSQL persistence and migrations.
- `server/internal/`: focused configuration, database, HTTP, and domain packages. Keep business rules out of handlers.
- `server/migrations/`: ordered SQL migrations.
- `PRODUCT.md`: durable product facts; `prd.md` and `design.md` remain the detailed specifications.

The browser talks to the Go API through a same-origin `/api/*` proxy. The Go API is the only layer that owns business rules and database access.

## Milestones

### Restaurant platform onboarding

**Status: Implementation complete; awaiting Resend configuration, branding migration, and end-to-end acceptance.**

- [x] Add platform administrator accounts, sessions, onboarding applications, and audit-log schema.
- [x] Implement owner application submission, private status lookup, platform administrator authentication, and transactional approval/rejection.
- [x] Build the owner application and status pages, plus the administrator application review interface.
- [x] Require a registered, email-verified owner session before rendering or submitting a business application.
- [x] Add Resend-backed verification links, one-time tokens, owner sessions, and account sign-in.
- [x] Accept and validate optional restaurant logos, show them on public restaurant pages and downloadable QR codes.
- [x] Require actionable rejection feedback and let owners edit and resubmit declined applications from their private status link.
- [x] Document onboarding endpoints, Resend setup, and administrator bootstrap steps.
- [x] Apply local database migrations through `000005_verified_owner_accounts.sql`.
- [ ] Verify migration `000009_restaurant_branding.sql` logo upload/display/QR plus rejection/resubmission end-to-end.
- [ ] Configure Resend and verify registration, email verification, application, status, approval, and rejection end-to-end.

**Exit gate:** An owner can submit and track an application; an administrator can safely approve or decline it, with decisions visible to the owner.

### Phase 0 — Repository inspection and foundation

**Status: Complete**

- [x] Inspect the existing Next.js app, Go directory, package scripts, and local toolchain.
- [x] Confirm Next.js + Go `net/http` + PostgreSQL as the project stack.
- [x] Add validated Go environment configuration, PostgreSQL connectivity, and a migration runner.
- [x] Add the `net/http` server, middleware, bounded timeouts, graceful shutdown, health/readiness endpoints, and standard API envelopes.
- [x] Add the same-origin API proxy and a typed, runtime-checked frontend API client.
- [x] Add shared local-development, lint, formatting, test, and typecheck commands with setup documentation.
- [x] Verify backend tests, frontend lint/typecheck/tests/build, and static analysis.
- [x] Verify database connectivity, migrations, and the running API against PostgreSQL.
- [ ] Run `go test -race ./...` on a host with CGO and a C compiler.

**Exit gate:** Both apps start, PostgreSQL connects, migrations run, and the foundation tests pass.

**Verification record:**

- `make check` passes: Go tests, `go vet`, Staticcheck, frontend ESLint, TypeScript, Vitest, Prettier, and production build.
- An isolated PostgreSQL 18 cluster accepted the migration; `/healthz` and `/readyz` both returned HTTP 200 from the running API.
- The existing Next.js dev server for this workspace returned HTTP 200. A second dev server was not started because Next.js reported the existing server lock.
- `go test -race ./...` could not run because `CGO_ENABLED=0` and no C compiler is installed. The `go-test-race` target is available for a configured host.
- No project `.env` was created or changed; verification used an isolated, temporary database.

### Phase 1 — Restaurant and staff foundation

**Status: In progress**

- [x] Add and apply the initial restaurant, user, membership, staff-session, and audit-log schema migration.
- [ ] Implement restaurant profile and membership services with validated inputs and tenant-scoped queries.
- [x] Add owner bootstrap, Argon2id password hashing, staff login/logout/current-session/restaurant-selection endpoints.
- [x] Add staff session authorization middleware and a required custom-header guard for browser mutations.
- [ ] Add staff account management and endpoint-level deactivation/tenant-isolation tests.
- [ ] Write audit records for important staff actions.

**Verification record:**

- `go run ./cmd/migrate` applied migration `000001_restaurant_staff_foundation.sql` to the isolated PostgreSQL 18 test cluster.
- Exercised restaurant/user/membership/session/audit inserts, active-restaurant membership linkage, and case-insensitive email uniqueness; the test transaction was rolled back.
- `go test ./...` passes.

**Exit gate:** An owner/manager can authenticate and access only their restaurant; tenant isolation is tested.

### Phase 2 — Customer QR and queue tickets

**Status: Implementation complete; awaiting migration and live PostgreSQL acceptance.**

- [x] Build the diner-facing `/` landing page explaining the table-wait and pickup paths without unsupported product claims.
- [x] Build the mobile-first `/r/[slug]` entry screen with restaurant details, enabled queue choices, loading/error/unavailable states, and selection feedback.
- [x] Add runtime validation and focused tests for the public restaurant response.
- [x] Implement the Go public restaurant lookup endpoint and connect it to the existing `/r/[slug]` client contract.
- [x] Add the order, customer-session, daily queue, and ticket schema migration.
- [x] Implement staff bootstrap/authentication and order creation/status APIs required for staff-entered pickup orders.
- [x] Implement customer sessions, table/pickup ticket creation, timezone-aware numbering, 256-bit secure ticket tokens, and ticket status retrieval.
- [x] Add server-calculated table queue position, accessible table/pickup forms, and a private customer ticket-status page with manual refresh.
- [ ] Apply migration `000003_orders_and_customer_tickets.sql` and verify the flows against PostgreSQL.

**Exit gate:** A customer can securely join a queue and retrieve their ticket after a refresh.

**Homepage verification:** `pnpm exec eslint app/page.tsx`, `pnpm exec tsc --noEmit`, `pnpm test` (2 files, 5 tests), `pnpm exec prettier --check app/page.tsx app/homepage.module.css`, and `pnpm run build` pass. The running app returned HTTP 200 with the headline, QR entry, both queue choices, and three-step explanation. The integrated browser screenshot/viewport controls timed out during responsive capture; no desktop/mobile screenshot review is claimed.

**Public lookup verification:** The Go handler uses the standard success/error envelopes, returns only public restaurant fields, and covers configured queue types in stable order. Tests cover active and inactive restaurants, missing slugs, internal error redaction, and empty/single/both queue configurations. `go test ./...` passes. Migration `000002_restaurant_queue_settings.sql` must be applied with `go run ./cmd/migrate` before running the endpoint against the local PostgreSQL database.

**Ticket verification:** `go test ./...` and `go vet ./...` pass. Frontend Vitest (3 files, 10 tests), TypeScript, targeted ESLint, and Prettier pass. Browser checks exercised mocked table and pickup creation/status responses; the table form was visually checked on mobile, and ticket status on desktop and mobile. No production build or live PostgreSQL migration/API test was run; the existing Next.js dev server was left undisturbed and the local database was not modified.

### Phase 3 — Staff queue and table operations

**Status: Implemented; database-backed concurrency acceptance pending**

- [x] Staff queue dashboard and call/arrive/no-show/cancel actions.
- [x] Add atomic call-next using row locks with `SKIP LOCKED`.
- [x] Table CRUD, availability, safe assignment/release, and transactional audit events.
- [x] Enqueue queue and table events in the same transaction as each mutation.
- [x] Verify concurrent call-next and assignment conflicts against PostgreSQL.
- [x] Verify tenant isolation against PostgreSQL.

**Exit gate:** Staff can manage a table queue through seating without duplicate calls or assignments.

### Phase 4 — Orders and pickup

**Status: Implemented; database-backed pickup lifecycle acceptance pending**

- [x] Add staff order creation/listing and daily order numbering.
- [x] Add hashed pickup codes and valid order status transitions that update customer pickup tickets.
- [x] Add order status auditing and transactional outbox events.
- [x] Workspace provides order entry and kitchen status controls.
- [x] Expand analytics to report persisted wait, arrival, seating, preparation, pickup, service, cancellation, no-show, and active-queue metrics.
- [ ] Verify order and pickup status transitions against PostgreSQL.

**Exit gate:** Staff can manage an order from acceptance through pickup.

### Phase 5 — Real-time updates

**Status: Implementation in place; live reconnect acceptance pending**

- [x] Add migration-backed transactional outbox and polling publisher.
- [x] Add restaurant-authorized and private ticket-token-authorized SSE streams.
- [x] Make workspace and ticket clients refetch canonical API state on stream open/events; retain periodic workspace refresh as a fallback.
- [x] Apply migration 7 locally.
- [ ] Verify event delivery, reconnect recovery, and slow-client cleanup against PostgreSQL.

**Exit gate:** Customer and staff screens update without manual refresh and recover correctly after reconnect.

**Verification record (current session):**

- `go test ./...` and `go vet ./...` pass.
- Frontend TypeScript, targeted ESLint, Prettier, and Vitest pass (5 files, 16 tests); `pnpm run build` passes.
- Migration `000007_realtime_outbox.sql` applied successfully; a second `go run ./cmd/migrate` reports no pending migrations at version 7.
- PostgreSQL accepted `EXPLAIN` for the call-next and expanded analytics queries. Transactional inserts into `event_outbox` and `audit_logs` were smoke-tested and rolled back.
- End-to-end simultaneous API calls, order/pickup status transitions, and live SSE reconnects have not yet been exercised against PostgreSQL.

### Phase 6 — Web Push notifications

**Status: Implementation in place; database acceptance complete; configured-device delivery pending**

- [x] Add customer-controlled permission UX, subscription enable/disable and renewal synchronization, plus a root-scoped service worker.
- [x] Add public VAPID-key and ticket-scoped subscription endpoints with endpoint validation and bounded subscription counts.
- [x] Encrypt private ticket links at rest and enqueue table-called/pickup-ready notifications transactionally.
- [x] Add a bounded dispatcher with retry/backoff, idempotency, invalid-subscription deactivation, and delivery-attempt history.
- [x] Document VAPID and encryption-key configuration; describe the API contract.
- [x] Apply migration `000008_web_push.sql` to the local PostgreSQL database.
- [ ] Verify opted-in push delivery and renewal on a supported HTTPS device with configured VAPID credentials.

**Exit gate:** An opted-in supported device receives the appropriate ticket/order notification; failures are observable and retryable.

**Verification record (current session):**

- `go test ./...` and `go vet ./...` pass.
- Frontend TypeScript, targeted ESLint, Prettier, and Vitest pass (5 files, 16 tests); service-worker syntax and OpenAPI formatting checks pass.
- Inspected the customer ticket experience in the local browser at desktop and mobile widths, including the browser-denied permission state; no layout overflow was observed.
- Migration `000008_web_push.sql` is applied to the configured workspace PostgreSQL database; migration 9 is also applied. Provider/device delivery acceptance was not run because device VAPID credentials and a supported HTTPS delivery target are not configured.

### Phase 7 — Hardening and deployment

**Status: Core hardening complete; database-backed end-to-end acceptance complete; external device/email acceptance remains pending**

- [x] Complete broader security and privacy review.
- [x] Add/verify database-backed concurrency acceptance tests.
- [x] Add baseline security headers to the Next.js application.
- [x] Extend readiness checks to include PostgreSQL and recent realtime/push worker heartbeats.
- [x] Review rate-limit behavior for the production deployment topology.
- [x] Add container/deployment configuration and production environment documentation.
- [x] Complete end-to-end acceptance tests.

**Exit gate:** The MVP acceptance criteria in `prd.md` pass and production setup is documented.

**Verification record (in progress):**

- `go test ./...` and `go vet ./...` pass.
- `go test ./internal/httpapi` passes. Database-backed concurrency and tenant-isolation acceptance tests passed against a disposable PostgreSQL database after applying migrations 1 through 9; the test database was dropped afterward. Coverage verifies distinct concurrent call-next claims, one winning table assignment, one winning order transition, and rejected cross-tenant workspace/resource access without changing the other tenant's data. The tests require `TEST_DATABASE_URL` targeting a database name ending in `_test`.
- `go test -race ./...` could not run because `CGO_ENABLED=0`.
- Next.js config ESLint, TypeScript, Prettier, and development/production header checks pass.
- The workspace overview's available-table count now explicitly scopes assignments by restaurant. The broader security and privacy review found no actionable vulnerabilities in the reviewed scope.
- Rate-limit review: API counters are process-local and reset on restart; IP keys use `RemoteAddr`, which behind the Next.js `/api/*` rewrite identifies the Next.js peer, not the browser. The repository has no production ingress, shared limiter, or trusted-proxy policy. Production requires edge/ingress limits on public endpoints and a shared store for cross-replica application-level account limits if multiple API replicas are used. Documented these requirements in `README.md`; deployment-specific enforcement remains part of production setup.
- Added a non-root multi-stage Go container for Render, including API, migration, and one-time bootstrap commands; documented Vercel/Render environment configuration, migrations, TLS termination, and verification in `README.md`. Production mode now permits explicit TLS termination at a trusted proxy via `TLS_TERMINATED_BY_PROXY=true`; direct TLS remains supported. `go test ./...`, `go vet ./...`, and Linux/amd64 CGO-disabled builds of all four container binaries pass. Docker is unavailable in this environment, so the image build and live deployment were not exercised; no paid services were provisioned.
- Database-backed end-to-end acceptance passed on a disposable PostgreSQL `_test` database after applying migrations 1–9. The flow covers public restaurant lookup, table/pickup ticket creation and status, push subscription renewal, realtime stream delivery, call-next, arrival, table assignment, order transitions, push retry, invalid-subscription handling, and notification idempotency.
- The configured workspace PostgreSQL database reports migration version 9 with no pending migrations.
- Resend credentials authenticated successfully against the Resend API, and a live verification email was accepted for delivery to the configured sender address.
- The Next.js frontend and Go API started locally and both returned HTTP 200. A real browser journey reached the live restaurant page and created a private table ticket; browser notification permission remained blocked by the browser context, so real device push delivery could not be opted in automatically.
- The Linux/amd64 CGO-disabled container binary build remains verified, but Docker Desktop and the race-detection C toolchain were not installed because their package downloads stalled. Docker image build and live Vercel/Render deployment remain blocked by missing runtime credentials and infrastructure.

## Session handoff protocol

At the start of each work session:

1. Read this file and resume the active milestone's first unchecked item.
2. Read the corresponding PRD sections and `design.md` before frontend changes.
3. Inspect the affected code and tests; preserve work already in progress.

Before ending a session:

1. Run the smallest relevant checks and record the exact results.
2. Update checkboxes, milestone status, and the next concrete task here.
3. Record blockers or decisions rather than silently skipping requirements.
4. Mark a milestone complete only when its exit gate is verified.
