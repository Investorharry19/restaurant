# Restaurant Queue & Order Notification Platform

The product and engineering requirements are in [prd.md](./prd.md). All frontend visual decisions must follow [design.md](./design.md). Use [ROADMAP.md](./ROADMAP.md) to resume and account for work between sessions; see [PRODUCT.md](./PRODUCT.md) for durable product context.

## Applications

- `client/` — Next.js App Router frontend for customers and restaurant staff.
- `server/` — Go modular-monolith API using only `net/http`.
- PostgreSQL — source of truth for application data.

The frontend uses a same-origin `/api/*` proxy to the Go API. It never connects directly to PostgreSQL and must not contain secrets.

## Local prerequisites

- Go 1.26 or later (required by the selected Goose migration-tool release).
- Node.js and pnpm (the client pins its package-manager version).
- PostgreSQL. `compose.yaml` provides a local database service when Docker Compose is available.
- Staticcheck (`go install honnef.co/go/tools/cmd/staticcheck@latest`) for the complete `make check` target.

## Local setup

1. Copy `.env.example` to `.env` and set values for your machine. Configure `RESEND_API_KEY` and `RESEND_FROM_EMAIL` with a Resend API key and a verified sender address to deliver owner verification emails. To enable browser push, set all three `VAPID_*` values and `PUSH_TOKEN_ENCRYPTION_KEY` together. Generate a VAPID pair with `npx web-push generate-vapid-keys`; use a `mailto:` or HTTPS URL for `VAPID_SUBJECT`. Generate the encryption key with `openssl rand -base64 32`. Keep the private VAPID key and encryption key server-side and back them up securely; the encryption key is persistent and rotating it requires a planned migration because stored ticket links are encrypted with it.
2. Copy `client/.env.example` to `client/.env.local`; set `API_INTERNAL_URL` there if the Go API is not at `http://localhost:8080`.
3. Start PostgreSQL, for example with `docker compose up -d postgres` (port `5433` on the host avoids clashing with a local PostgreSQL service), or use an existing local service and update `DATABASE_URL`.
4. From `server/`, run `go run ./cmd/migrate` to create or update the database schema.
5. Run `go run ./cmd/bootstrap` once from `server/` to create the first restaurant and owner account. It prompts for the owner password without echoing it; the password must be between 12 and 1024 bytes. For non-interactive use, set `BOOTSTRAP_PASSWORD` in the process environment; the command unsets it after reading and never logs the password.
6. Run `go run ./cmd/bootstrap-platform-admin` from `server/` to create a platform administrator for `/platform/login`. It prompts for a password without echoing it; use 12-1024 characters.
7. Run `go run ./cmd/api` from `server/`; the Go config loader reads the repository-root `.env` automatically. Existing process environment variables override values from the file. On Windows PowerShell, `.\scripts\dev.ps1 migrate` and `.\scripts\dev.ps1 api` are also available.
8. In another shell, run `pnpm install` and `pnpm dev` from `client/`.

Restaurant owners register and verify their email before they can open `/onboarding`. After submitting an application, they can use its private link to check application status. Platform administrators sign in at `/platform/login` and review applications at `/platform/applications`.

Owners can include an optional PNG or JPEG logo (up to 512 KiB) with an application. Approved logos appear on the public restaurant page and in the center of its downloadable QR code. If an application is declined, the administrator must give the owner a reason; the owner can follow the private status link to edit and resubmit it.

Staff sessions are stored server-side and use opaque, HttpOnly cookies. `SESSION_TTL_HOURS` defaults to 24 and `SESSION_COOKIE_DOMAIN` is optional; production cookies are always `Secure`.

The client uses `API_INTERNAL_URL` for its server-side proxy destination. The example uses `http://localhost:8080` for local development. Do not use a `NEXT_PUBLIC_` prefix for secrets.

## Production deployment: Vercel and Render

The supported deployment shape is a Next.js project on Vercel and the Go API plus PostgreSQL on Render. Render terminates public HTTPS and forwards requests to the API's HTTP container listener. The API image does not include TLS certificates.

### Deploy the API on Render

1. Create a Render-managed PostgreSQL database in the same region as the API service. Keep it on Render's private network and use its **internal** connection string for `DATABASE_URL`. Choose a production plan with backups appropriate to the data's recovery requirements; the local `compose.yaml` credentials and database are development-only.
2. Create a Render Web Service from this repository using the [Docker runtime](https://render.com/docs/docker). Leave the repository root directory unset. Set the Dockerfile path to `server/Dockerfile` and Docker build context to `server`. Configure the health check path as `/readyz`. The image binds to Render's `PORT` environment variable; do not hard-code or publish a database port.
3. Configure the service environment in Render. Set `APP_ENV=production` and `TLS_TERMINATED_BY_PROXY=true`; do not set `TLS_CERT_FILE` or `TLS_KEY_FILE` for this topology. Set the public frontend origin for `APP_BASE_URL`, `FRONTEND_URL`, and `CORS_ORIGINS` (for example, `https://restaurant.example`, with no path or trailing route). Set `DATABASE_URL` to the Render database's internal connection string. Production also requires `RESEND_API_KEY` and a valid `RESEND_FROM_EMAIL`.
4. Optionally enable push delivery by configuring all of `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY`, `VAPID_SUBJECT`, and `PUSH_TOKEN_ENCRYPTION_KEY` together. Keep the private VAPID and encryption keys in Render's secret environment settings, back them up securely, and do not rotate the encryption key without a migration plan.
5. Set the Render [pre-deploy command](https://render.com/docs/deploys#pre-deploy-command) to `/app/migrate` so migrations complete before each API deployment. Render only supports pre-deploy commands on paid web services. Review schema changes for compatibility with the currently running API before deploying; migrations are not run automatically when the API starts.
6. After the first successful migration, open a Render Shell and run `/app/bootstrap` once to create the initial restaurant/owner, then `/app/bootstrap-platform-admin` once to create a platform administrator. Both prompt interactively for credentials; do not add bootstrap passwords to the persistent service environment.

### Deploy the frontend on Vercel

1. Import the repository into Vercel and set the project Root Directory to `client`; use the detected Next.js framework and the repository's `pnpm-lock.yaml`.
2. Add `API_INTERNAL_URL` to the Vercel **Production** environment with the Render API's HTTPS origin (for example, `https://restaurant-api.onrender.com`). This is server-side configuration, not a `NEXT_PUBLIC_` variable. Add it to Preview only if those deployments should call the production API. Environment changes take effect after a new Vercel deployment; see [Vercel environment variables](https://vercel.com/docs/environment-variables).
3. Assign the production frontend domain, then make `APP_BASE_URL`, `FRONTEND_URL`, and `CORS_ORIGINS` on Render match its exact HTTPS origin. For preview origins, add only the exact origins you intend to allow; never use a wildcard.
4. Verify the Vercel site and the Render `/healthz` and `/readyz` endpoints. Then exercise sign-in, owner email verification, ticket creation, and push delivery if configured.

The Render API remains publicly reachable at its service URL; proxying browser traffic through Vercel does not make the API private, and CORS is not an access-control mechanism for non-browser clients. Apply abuse controls to the API's public endpoint itself, including direct requests that bypass Vercel. The API's process-local rate limits are defense in depth only; see [Production rate limiting and proxy requirements](#production-rate-limiting-and-proxy-requirements). Keep the database private and do not expose its port publicly.

## Production rate limiting and proxy requirements

The API's rate limiters keep counters in process memory. Limits therefore reset on restart and are not shared across API replicas. Most IP-based limits use the Go connection's `RemoteAddr`; the API does not trust `X-Forwarded-For` or `Forwarded`. With the client `/api/*` rewrite, the API normally sees the Next.js server as its peer rather than the browser's address. Do not treat these API limits as production-wide client-IP protection.

In production, enforce request limits at the public ingress or edge using the actual client address, especially for sign-in, account registration and verification, public ticket operations, and event streams. If deploying multiple API replicas, use a shared rate-limit store for application-level account limits when those limits must apply across replicas. Only add forwarded-client-IP handling if the API is reachable exclusively through a trusted proxy that strips client-supplied forwarding headers and sets its own. The repository does not currently configure a production ingress, shared limiter, or trusted-proxy policy.

## Validation

Run `make help` to see the available checks and development commands. Go tests use the standard library; frontend lint, typecheck, unit tests, formatting, and production build run from `client/`.

The race-detector check is available as `make go-test-race`; on Windows it requires CGO and a C compiler.

The credentials in `compose.yaml` and `.env.example` are for local development only; never reuse them in production.
