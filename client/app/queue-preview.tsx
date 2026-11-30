"use client";

import { useState } from "react";
import styles from "./homepage.module.css";

const initialGuests = [
  { ticket: "T18", name: "Elena · 4 guests", detail: "Patio · waited 14 min" },
  { ticket: "T19", name: "Marco · 2 guests", detail: "Window · waiting 8 min" },
  {
    ticket: "T20",
    name: "Nora · 6 guests",
    detail: "Dining room · waiting 5 min",
  },
];

export function QueuePreview() {
  const [called, setCalled] = useState(false);

  return (
    <figure
      aria-label="Illustration of a restaurant queue and guest ticket update"
      className={styles.queueFigure}
    >
      <div className={styles.queueGrid} aria-hidden="true" />
      <figcaption className={styles.queueHeading}>
        <span className={styles.liveIndicator} />
        <span>Live queue preview</span>
        <span className={styles.queueTime}>Tonight</span>
      </figcaption>
      <ol className={styles.ticketList} aria-live="polite">
        {initialGuests.map((guest, index) => {
          const isActive = index === 0 && !called;

          return (
            <li
              className={`${styles.ticket} ${isActive ? styles.ticketActive : ""}`}
              key={guest.ticket}
            >
              <span className={styles.ticketNumber}>{guest.ticket}</span>
              <span className={styles.ticketDetails}>
                <strong>{guest.name}</strong>
                <span>{guest.detail}</span>
              </span>
              <span
                className={`${styles.ticketStatus} ${isActive ? styles.statusActive : ""}`}
              >
                {index === 0 ? (called ? "Called" : "Next") : "Waiting"}
              </span>
            </li>
          );
        })}
      </ol>
      <div className={styles.queueAction}>
        <p aria-live="polite">
          {called
            ? "Elena's ticket has been called."
            : "A quick look at the live host-to-guest handoff."}
        </p>
        <button
          aria-pressed={called}
          className={styles.previewButton}
          onClick={() => setCalled((current) => !current)}
          type="button"
        >
          {called ? "Reset preview" : "Preview a call"}
        </button>
      </div>
    </figure>
  );
}
