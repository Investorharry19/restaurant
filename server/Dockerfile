FROM golang:1.26-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/bootstrap ./cmd/bootstrap \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/bootstrap-platform-admin ./cmd/bootstrap-platform-admin

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=build /out/api /app/api
COPY --from=build /out/migrate /app/migrate
COPY --from=build /out/bootstrap /app/bootstrap
COPY --from=build /out/bootstrap-platform-admin /app/bootstrap-platform-admin
COPY --from=build /src/migrations /app/migrations
COPY --from=build /src/openapi.yaml /app/openapi.yaml

ENV HTTP_ADDR=0.0.0.0:8080
ENV MIGRATIONS_DIR=/app/migrations

USER app
EXPOSE 8080

CMD ["/bin/sh", "-c", "export HTTP_ADDR=0.0.0.0:${PORT:-8080}; exec /app/api"]
