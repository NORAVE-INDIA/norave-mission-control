# Base images come from Google's Docker Hub mirror and the builder's built in Dockerfile syntax, so a release never waits on Docker Hub (its sign in timed out a staging deploy on 12 Dec 2026).
# Website image: Next.js standalone server on distroless Node, non root.

FROM mirror.gcr.io/library/node:24-bookworm-slim AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund

FROM mirror.gcr.io/library/node:24-bookworm-slim AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
COPY --from=deps /app/node_modules ./node_modules
COPY . .
# Browser visible settings are baked in at build time, one image per environment.
ARG NEXT_PUBLIC_SITE_URL
ARG NEXT_PUBLIC_API_URL
ARG NEXT_PUBLIC_STORE_URL
# public/ may be empty (and so absent in git); the store keeps no brand assets in it.
RUN mkdir -p public && npm run build

FROM gcr.io/distroless/nodejs24-debian12:nonroot
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 HOSTNAME=0.0.0.0 PORT=8080 APP_ENV=production
COPY --from=build --chown=nonroot:nonroot /app/.next/standalone ./
COPY --from=build --chown=nonroot:nonroot /app/.next/static ./.next/static
COPY --from=build --chown=nonroot:nonroot /app/public ./public
USER nonroot
EXPOSE 8080
CMD ["server.js"]
