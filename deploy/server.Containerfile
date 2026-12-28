FROM node:22-alpine AS admin-build
WORKDIR /src
RUN corepack enable
COPY pnpm-workspace.yaml package.json pnpm-lock.yaml ./
COPY apps/admin-web/package.json ./apps/admin-web/
COPY apps/web/package.json ./apps/web/
RUN pnpm install --frozen-lockfile --filter @resonare/admin-web...
COPY apps/admin-web ./apps/admin-web
RUN pnpm --dir apps/admin-web build

FROM golang:1.27-alpine AS server-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY pkg ./pkg
COPY internal ./internal
COPY cmd/resonare-server ./cmd/resonare-server
COPY --from=admin-build /src/apps/admin-web/dist ./cmd/resonare-server/admindist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/resonare-server ./cmd/resonare-server

FROM alpine:3.21
RUN adduser -D -u 10001 resonare && mkdir -p /data/media && chown -R resonare:resonare /data
COPY --from=server-build /out/resonare-server /usr/local/bin/resonare-server
USER resonare
WORKDIR /data
VOLUME ["/data"]
EXPOSE 8443
HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD wget -qO- http://127.0.0.1:8443/healthz || exit 1
ENTRYPOINT ["resonare-server", "-addr", ":8443", "-dsn", "/data/resonare-server.db", "-media-dir", "/data/media"]
