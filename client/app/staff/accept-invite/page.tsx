import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import { Suspense } from "react";
import { AcceptStaffInvite } from "./accept-staff-invite";
import styles from "../../account/owner-account.module.css";

type AcceptInvitePageProps = {
  searchParams: Promise<{ token?: string | string[] }>;
};

export const metadata: Metadata = {
  title: "Accept staff invitation",
  description: "Join a restaurant workspace.",
  referrer: "no-referrer",
  robots: { index: false, follow: false },
};

export default function AcceptInvitePage({
  searchParams,
}: AcceptInvitePageProps) {
  return (
    <Suspense fallback={<InviteLoading />}>
      <AcceptInviteContent searchParams={searchParams} />
    </Suspense>
  );
}

async function AcceptInviteContent({ searchParams }: AcceptInvitePageProps) {
  const params = await searchParams;
  const token = typeof params.token === "string" ? params.token : "";
  return <AcceptStaffInvite token={token} />;
}

function InviteLoading() {
  return (
    <main className={styles.page}>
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
        </header>
        <section className={styles.accountPanel} aria-labelledby="invite-title">
          <h1 id="invite-title">Join the restaurant team.</h1>
          <p className={styles.status} role="status">
            Checking your invitation…
          </p>
        </section>
      </div>
    </main>
  );
}
