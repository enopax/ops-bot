FROM golang:1.23-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags "-s -w" -o /ops-bot ./cmd/ops-bot

FROM alpine:3.21
RUN apk add --no-cache ca-certificates git docker-cli docker-cli-compose
COPY --from=builder /ops-bot /usr/local/bin/ops-bot
ENTRYPOINT ["ops-bot"]
CMD ["run"]
