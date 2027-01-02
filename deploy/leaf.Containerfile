FROM golang:1.27-alpine AS leaf-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY pkg ./pkg
COPY internal ./internal
COPY cmd/resonare-leaf ./cmd/resonare-leaf
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/resonare-leaf ./cmd/resonare-leaf

FROM alpine:3.21
RUN apk add --no-cache ca-certificates && adduser -D -u 10002 resonare && mkdir -p /data && chown -R resonare:resonare /data
COPY --from=leaf-build /out/resonare-leaf /usr/local/bin/resonare-leaf
USER resonare
WORKDIR /data
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD wget -qO- "http://127.0.0.1:${RESONARE_LEAF_HEALTH_PORT:-8080}/api/health" || exit 1
ENTRYPOINT ["resonare-leaf", "-data-dir", "/data", "-addr", ":8080"]
