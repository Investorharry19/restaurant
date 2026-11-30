"use client";

import Image from "next/image";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { ApiError, apiRequest } from "../../../lib/api/client";
import { decodeStaffSession } from "../../../lib/api/workspace";
import styles from "../../account/owner-account.module.css";

function getWorkspacePath(restaurantSlug: string): string {
  return `/workspace/${encodeURIComponent(restaurantSlug)}`;
}

export function StaffLogin() {
  const router = useRouter();
  const [isCheckingSession, setIsCheckingSession] = useState(true);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    let active = true;

    void apiRequest("/api/auth/me", decodeStaffSession, {
      signal: controller.signal,
    })
      .then((session) => {
        if (active) {
          router.replace(getWorkspacePath(session.restaurantSlug));
        }
      })
      .catch((error: unknown) => {
        if (
          active &&
          (!(error instanceof ApiError) || error.code !== "AUTH_REQUIRED")
        ) {
          setErrorMessage(
            "We couldn't check your staff session. You can still try signing in.",
          );
        }
      })
      .finally(() => {
        if (active) {
          setIsCheckingSession(false);
        }
      });

    return () => {
      active = false;
      controller.abort();
    };
  }, [router]);

  async function submitLogin(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (isSubmitting) {
      return;
    }

    const formData = new FormData(event.currentTarget);
    setErrorMessage(null);
    setIsSubmitting(true);

    try {
      const session = await apiRequest("/api/auth/login", decodeStaffSession, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          email: String(formData.get("email") ?? "")
            .trim()
            .toLowerCase(),
          password: String(formData.get("password") ?? ""),
        }),
      });
      router.replace(getWorkspacePath(session.restaurantSlug));
    } catch (error: unknown) {
      if (error instanceof ApiError && error.code === "AUTH_RATE_LIMITED") {
        setErrorMessage("Too many sign-in attempts. Try again later.");
      } else if (
        error instanceof ApiError &&
        error.code === "AUTH_INVALID_CREDENTIALS"
      ) {
        setErrorMessage(
          "That email and password combination isn't recognized.",
        );
      } else {
        setErrorMessage(
          "We couldn't sign you in. Check your connection and try again.",
        );
      }
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <main className={styles.page}>
      <a className={styles.skipLink} href="#staff-login-title">
        Skip to sign-in form
      </a>
      <div className={styles.shell}>
        <header className={styles.header}>
          <Link
            aria-label="Osteria Queue home"
            className={styles.wordmark}
            href="/"
          >
            <Image
              src="/osteria_queue_brand_logo.svg"
              alt=""
              width={40}
              height={40}
            />
            <span>Osteria Queue</span>
          </Link>
          <Link className={styles.headerLink} href="/account">
            Owner sign in
          </Link>
        </header>

        <section
          aria-labelledby="staff-login-title"
          className={styles.accountPanel}
        >
          <h1 id="staff-login-title">Sign in to your workspace.</h1>
          <p className={styles.intro}>
            Use the email and password connected to your restaurant team
            account.
          </p>

          {isCheckingSession ? (
            <p className={styles.status} role="status">
              Checking your staff session…
            </p>
          ) : (
            <form className={styles.form} onSubmit={submitLogin}>
              <label className={styles.field}>
                <span>Email</span>
                <input
                  autoComplete="email"
                  maxLength={320}
                  name="email"
                  required
                  type="email"
                />
              </label>
              <label className={styles.field}>
                <span>Password</span>
                <input
                  autoComplete="current-password"
                  maxLength={1024}
                  name="password"
                  required
                  type="password"
                />
              </label>
              {errorMessage && (
                <p className={styles.errorMessage} role="alert">
                  {errorMessage}
                </p>
              )}
              <button
                className={styles.primaryButton}
                disabled={isSubmitting}
                type="submit"
              >
                {isSubmitting ? "Signing in…" : "Sign in to workspace"}
              </button>
            </form>
          )}

          <div className={styles.alternateLogin}>
            <span>Need staff access?</span>
            <span>Ask your restaurant manager for an invitation.</span>
          </div>
        </section>

        <footer className={styles.footer}>
          <p>Restaurant owners can manage their account separately.</p>
          <Link href="/account">Go to owner account</Link>
        </footer>
      </div>
    </main>
  );
}
