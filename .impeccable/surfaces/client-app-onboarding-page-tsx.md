---
version: 1
slug: "client-app-onboarding-page-tsx"
primary_target: "client/app/onboarding/page.tsx"
related_targets:
  - "client/app/application/[token]/page.tsx"
  - "client/app/platform/login/page.tsx"
  - "client/app/platform/applications/page.tsx"
---

Scope: Owner account registration, email verification, restaurant application and private status, plus platform-admin sign-in and application review. Mode: Operate. Success is a verified owner submitting one complete application and being able to return to its private status link; an administrator can review and decide without seeing the owner's password.

## Direction contract

THESIS: Treat the owner submission as an application dossier and the admin view as its review list, not as a product tour.

WORLD: Inherit the established white, ink `#222222`, coral `#ff385c`, hairline, soft-corner system in `design.md`. Use modest sans typography, restrained elevation, and 48px primary controls. Do not introduce a separate palette or logo.

FIRST VIEWPORT: The account entry explains that owners must register and verify their email before the business form is available. After verification, pair the business application form with three concise review steps and show the verified account identity; the private status page reuses the same clear application identity.

VISITOR PATH: Register with name, email, and password; verify through the Resend email link; continue into the business form, select at least one queue service, and submit. The verified account supplies owner identity. Return to the private status page after submitting. Platform administrators sign in separately, review the application list, and approve or decline with a note.

STATES: Account registration, sign-in, verification acknowledgement, expired verification link, resend, loading, API failure, owner-session expiry, application submission, pending, approved, rejected, missing/invalid status link, empty review list, and in-progress review actions all have explicit UI.

SIGNATURE INTERACTION: The business URL is suggested from the business name and remains editable. An email verification link creates the owner session and continues to the gated application. The status route uses the one-time private token returned by the API and suppresses referrers.

HONEST RISK: Keep the application grouped and scannable; do not imply automatic approval, application email notifications, or a full owner dashboard that is not implemented. Resend credentials and a verified sender are required for email delivery.
