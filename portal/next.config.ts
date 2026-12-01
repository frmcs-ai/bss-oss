import type { NextConfig } from "next";
import createNextIntlPlugin from "next-intl/plugin";

const withNextIntl = createNextIntlPlugin("./src/lib/i18n.ts");

const nextConfig: NextConfig = {
  output: "standalone",
  reactStrictMode: true,
  poweredByHeader: false,
  experimental: {
    // Disabled: many components pass href as plain string from props
    // / mock data. Flip back on once we add explicit Route typing.
    typedRoutes: false,
  },
  // Allow Grafana iframes from the operator's Grafana host. Override
  // the host via NEXT_PUBLIC_GRAFANA_ORIGIN.
  async headers() {
    const grafana = process.env.NEXT_PUBLIC_GRAFANA_ORIGIN ?? "'self'";
    // Next.js dev mode (React Refresh / HMR) evaluates code via eval(),
    // so 'unsafe-eval' is REQUIRED for the app to hydrate in dev — without
    // it the main bundle throws a CSP EvalError and React never mounts
    // (every button/input dead). Production builds don't use eval, so the
    // stricter policy stands there.
    const isDev = process.env.NODE_ENV === "development";
    const scriptSrc = `script-src 'self' 'unsafe-inline'${isDev ? " 'unsafe-eval'" : ""}`;
    return [
      {
        source: "/(.*)",
        headers: [
          { key: "X-Frame-Options", value: "SAMEORIGIN" },
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          {
            key: "Content-Security-Policy",
            value: [
              "default-src 'self'",
              scriptSrc,
              "style-src 'self' 'unsafe-inline'",
              "img-src 'self' data: blob:",
              `frame-src 'self' ${grafana}`,
              `connect-src 'self' ${grafana}`,
              "font-src 'self' data:",
              "frame-ancestors 'none'",
            ].join("; "),
          },
        ],
      },
    ];
  },
};

export default withNextIntl(nextConfig);
