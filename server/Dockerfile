FROM golang:1.23-alpine AS build
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/accessguard ./cmd/accessguard

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget
WORKDIR /app
COPY --from=build /out/accessguard /app/accessguard
COPY migrations /app/migrations
ENV MIGRATIONS_PATH=/app/migrations
ENV LISTEN_ADDR=:8080
EXPOSE 8080
USER nobody
ENTRYPOINT ["/app/accessguard"]
