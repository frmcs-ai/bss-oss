# syntax=docker/dockerfile:1.7

# ---------- deps ----------
FROM node:22-alpine AS deps
RUN apk add --no-cache libc6-compat
WORKDIR /app
COPY package.json pnpm-lock.yaml* package-lock.json* yarn.lock* ./
RUN corepack enable && \
    if [ -f pnpm-lock.yaml ]; then pnpm install --frozen-lockfile; \
    elif [ -f package-lock.json ]; then npm ci; \
    elif [ -f yarn.lock ]; then yarn install --frozen-lockfile; \
    else pnpm install --no-frozen-lockfile; fi

# ---------- build ----------
FROM node:22-alpine AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
# `next build` collects page data by loading the server modules, which
# evaluates src/lib/env.ts under NODE_ENV=production; the schema has no
# default for the SwLCM keys, so an image build without them dies with
# "Invalid server environment". These are build-stage placeholders only
# (the runner stage does not inherit them); the Helm ConfigMap/Secret
# supply the real values at runtime.
ENV SWLCM_URL=http://swlcm.bss-oss.svc.cluster.local:8080 \
    SWLCM_API_TOKEN_FILE=/var/run/secrets/swlcm/api-token
COPY --from=deps /app/node_modules ./node_modules
COPY . .
RUN corepack enable && pnpm build

# ---------- runtime ----------
FROM node:22-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    PORT=3000 \
    HOSTNAME=0.0.0.0
RUN addgroup --system --gid 65532 nextjs && \
    adduser  --system --uid 65532 --ingroup nextjs nextjs

# Next.js standalone output. .next/static and public copied
# separately because they live outside the standalone bundle.
COPY --from=build --chown=nextjs:nextjs /app/.next/standalone ./
COPY --from=build --chown=nextjs:nextjs /app/.next/static ./.next/static
COPY --from=build --chown=nextjs:nextjs /app/public ./public

USER 65532:65532
EXPOSE 3000
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:3000/api/health || exit 1

CMD ["node", "server.js"]
