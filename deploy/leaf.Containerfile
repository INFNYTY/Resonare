FROM node:22-alpine AS web-build
WORKDIR /src
RUN corepack enable
COPY pnpm-workspace.yaml package.json pnpm-lock.yaml ./
COPY apps/web/package.json ./apps/web/
COPY apps/admin-web/package.json ./apps/admin-web/
RUN pnpm install --frozen-lockfile --filter @resonare/web...
COPY apps/web ./apps/web
RUN pnpm --dir apps/web build

FROM golang:1.27-alpine AS leaf-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY pkg ./pkg
COPY internal ./internal
COPY cmd/resonare-leaf ./cmd/resonare-leaf
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/resonare-leaf ./cmd/resonare-leaf

FROM alpine:3.21
RUN adduser -D -u 10001 resonare && mkdir -p /data /app/webdist && chown -R resonare:resonare /data /app
COPY --from=leaf-build /out/resonare-leaf /usr/local/bin/resonare-leaf
COPY --from=web-build /src/apps/web/dist /app/webdist
USER resonare
WORKDIR /data
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD wget -qO- http://127.0.0.1:8080/api/health || exit 1
ENTRYPOINT ["resonare-leaf", "-addr", ":8080", "-data-dir", "/data", "-web-dir", "/app/webdist"]
