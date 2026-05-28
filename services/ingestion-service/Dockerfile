FROM golang:1.22-alpine AS builder
WORKDIR /app
RUN apk add --no-cache git
COPY go.mod ./
RUN go mod download
COPY . .
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o /ingestion-service ./services/ingestion-service

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget
COPY --from=builder /ingestion-service /ingestion-service
EXPOSE 8081
CMD ["/ingestion-service"]
