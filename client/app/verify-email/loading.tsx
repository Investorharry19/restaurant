import Image from "next/image";
import Link from "next/link";
import styles from "../account/owner-account.module.css";

export default function Loading() {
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
        <section
          aria-labelledby="verify-loading-title"
          className={styles.accountPanel}
        >
          <h1 id="verify-loading-title">Verify your email.</h1>
          <p className={styles.status} role="status">
            Opening your verification link…
          </p>
        </section>
      </div>
    </main>
  );
}
