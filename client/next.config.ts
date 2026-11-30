import type { NextConfig } from "next";

const apiInternalURL = new URL(
  process.env.API_INTERNAL_URL ?? "http://localhost:8080",
);

if (
  !["http:", "https:"].includes(apiInternalURL.protocol) ||
  apiInternalURL.username !== "" ||
  apiInternalURL.password !== "" ||
  apiInternalURL.pathname !== "/" ||
  apiInternalURL.search !== "" ||
  apiInternalURL.hash !== ""
) {
  throw new Error(
    "API_INTERNAL_URL must be an HTTP(S) origin without credentials or a path.",
  );
}

const nextConfig: NextConfig = {
  /* config options here */
  cacheComponents: true,
  partialPrefetching: true,
  async rewrites() {
    return [
      {
        source: "/api/:path*",
        destination: `${apiInternalURL.origin}/api/:path*`,
      },
    ];
  },
  async headers() {
    const headers = [
      { key: "Content-Security-Policy", value: "frame-ancestors 'none'" },
      {
        key: "Permissions-Policy",
        value: "camera=(), geolocation=(), microphone=()",
      },
      { key: "Referrer-Policy", value: "no-referrer" },
      { key: "X-Content-Type-Options", value: "nosniff" },
      { key: "X-Frame-Options", value: "DENY" },
    ];
    if (process.env.NODE_ENV === "production") {
      headers.push({
        key: "Strict-Transport-Security",
        value: "max-age=31536000",
      });
    }
    return [{ source: "/:path*", headers }];
  },
  turbopack: {
    rules: {
      "globals.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
