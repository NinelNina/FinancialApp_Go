FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.work ./
COPY gateway/go.mod ./gateway/
COPY ledger/go.mod ledger/go.sum ./ledger/
RUN go mod download
COPY gateway/ ./gateway/
COPY ledger/ ./ledger/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./gateway

FROM alpine:3.23 AS runner
WORKDIR /app
COPY --from=builder /out/gateway ./gateway
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["./gateway"]
