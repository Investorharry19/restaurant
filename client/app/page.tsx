import Image from "next/image";
import Link from "next/link";
import type { Metadata } from "next";
import { DM_Sans, Instrument_Serif } from "next/font/google";
import { QueuePreview } from "./queue-preview";
import styles from "./homepage.module.css";

const dmSans = DM_Sans({
  subsets: ["latin"],
  variable: "--font-dm-sans",
});

const instrumentSerif = Instrument_Serif({
  subsets: ["latin"],
  weight: "400",
  style: ["normal", "italic"],
  variable: "--font-instrument-serif",
});

export const metadata: Metadata = {
  title: "Osteria Queue — Waitlist and pickup, made simple",
  description:
    "Scan a restaurant's QR code to join a table waitlist or follow a pickup order. Keep your ticket close and your next step clear.",
};

const queuePaths = [
  {
    title: "Table waitlist",
    description:
      "Join the line from the restaurant's guest page, then check your place and ticket status while you wait.",
  },
  {
    title: "Pickup order",
    description:
      "Follow a private pickup ticket and see when your order is ready to collect.",
  },
];

const journeySteps = [
  {
    title: "Scan at the entrance",
    description:
      "Open the restaurant's guest page from its QR code and choose the service you need.",
  },
  {
    title: "Step away, stay informed",
    description:
      "Keep your private ticket handy to check queue progress or pickup status.",
  },
  {
    title: "Know when it's your turn",
    description:
      "Follow the live status and return when the restaurant is ready for you.",
  },
];

export default function Home() {
  return (
    <div
      className={`${styles.page} ${dmSans.variable} ${instrumentSerif.variable}`}
      id="top"
    >
      <a className={styles.skipLink} href="#main-content">
        Skip to content
      </a>

      <header className={`${styles.header} ${styles.shell}`}>
        <Link className={styles.brand} href="/" aria-label="Osteria Queue home">
          <Image
            src="/osteria_queue_brand_logo.svg"
            alt=""
            width={44}
            height={44}
            priority
          />
          <span>Osteria Queue</span>
        </Link>
        <nav aria-label="Main navigation">
          <a className={styles.navLink} href="#how-it-works">
            How it works
          </a>
          <a className={styles.navLink} href="#guest-options">
            For guests
          </a>
          <Link className={styles.navAction} href="/account">
            For restaurants
          </Link>
        </nav>
      </header>

      <main id="main-content">
        <section
          aria-labelledby="hero-title"
          className={`${styles.hero} ${styles.shell}`}
        >
          <div className={styles.heroCopy}>
            <h1 id="hero-title">
              Every guest
              <span> accounted for.</span>
            </h1>
            <p className={styles.heroDescription}>
              Scan a restaurant&apos;s QR code to join a table waitlist or
              follow a pickup order. Keep your ticket close and know what
              happens next.
            </p>
            <div className={styles.heroActions}>
              <a className={styles.primaryLink} href="#how-it-works">
                See how it works
                <ArrowIcon />
              </a>
              <Link className={styles.secondaryLink} href="/account">
                For restaurant teams
              </Link>
            </div>
            <ul className={styles.proofList} aria-label="Guest benefits">
              <li>No app install</li>
              <li>Live ticket updates</li>
              <li>One scan to start</li>
            </ul>
          </div>

          <QueuePreview />
        </section>

        <section
          aria-labelledby="paths-title"
          className={`${styles.pathsSection} ${styles.shell}`}
          id="guest-options"
        >
          <div className={styles.sectionIntro}>
            <h2 id="paths-title">One entry. Two ways to wait.</h2>
            <p>
              Each restaurant&apos;s guest page shows the options available
              there, with your ticket ready to check on your phone.
            </p>
          </div>
          <div className={styles.pathList}>
            {queuePaths.map((path, index) => (
              <article className={styles.pathItem} key={path.title}>
                <span className={styles.pathIndex} aria-hidden="true">
                  {index === 0 ? "A" : "B"}
                </span>
                <div>
                  <h3>{path.title}</h3>
                  <p>{path.description}</p>
                </div>
              </article>
            ))}
          </div>
        </section>

        <section
          aria-labelledby="how-title"
          className={styles.howSection}
          id="how-it-works"
        >
          <div className={styles.shell}>
            <div className={styles.howIntro}>
              <h2 id="how-title">From the door to your next step.</h2>
              <p>
                No extra account to create. Just a clear path from scan to
                service.
              </p>
            </div>
            <ol className={styles.steps}>
              {journeySteps.map((step, index) => (
                <li className={styles.step} key={step.title}>
                  <span className={styles.stepIndex} aria-hidden="true">
                    {["One", "Two", "Three"][index]}
                  </span>
                  <h3>{step.title}</h3>
                  <p>{step.description}</p>
                </li>
              ))}
            </ol>
          </div>
        </section>

        <section className={styles.restaurantCta}>
          <div className={`${styles.restaurantCtaInner} ${styles.shell}`}>
            <div>
              <h2>Make the next arrival easier.</h2>
              <p>
                Give guests a simple way to wait, and give your team a live view
                of the handoff.
              </p>
            </div>
            <Link className={styles.ctaLink} href="/account">
              Explore Osteria Queue
              <ArrowIcon />
            </Link>
          </div>
        </section>
      </main>

      <footer className={`${styles.footer} ${styles.shell}`}>
        <Link className={styles.footerBrand} href="/">
          <Image
            src="/osteria_queue_brand_logo.svg"
            alt=""
            width={32}
            height={32}
          />
          <span>Osteria Queue</span>
        </Link>
        <p>Queue options and availability vary by restaurant.</p>
        <a href="#top">
          Back to top
          <ArrowIcon />
        </a>
      </footer>
    </div>
  );
}

function ArrowIcon() {
  return (
    <svg
      aria-hidden="true"
      className={styles.arrowIcon}
      fill="none"
      viewBox="0 0 20 20"
    >
      <path d="M3.5 10h12m-5-5 5 5-5 5" />
    </svg>
  );
}
