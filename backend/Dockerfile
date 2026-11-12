# syntax=docker/dockerfile:1.7
# API image: static Go binaries on distroless, running as a non root user.

FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG VERSION=dev
# nodynamic: the WebP library otherwise looks for a system libwebp through purego, which makes
# the binary dynamically linked even with CGO off, and distroless static has no loader for it
# ("failed to load /app/api: no such file or directory"). With the tag it uses its built in Go copy.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -tags nodynamic -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/api ./cmd/api && \
    CGO_ENABLED=0 GOOS=linux go build -tags nodynamic -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate && \
    CGO_ENABLED=0 GOOS=linux go build -tags nodynamic -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/ /app/
# Safe defaults: production mode refuses to start without a database and
# origin secret, so a missing setting fails loudly instead of opening up.
ENV APP_ENV=production LOG_FORMAT=json PORT=8080
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app/api"]
