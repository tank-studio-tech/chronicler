FROM golang:1.25.3-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/github-webhook-receiver ./integrations/github/webhook-receiver

FROM alpine:3.20
RUN adduser -D -u 10001 webhook
USER webhook
WORKDIR /app
COPY --from=build /out/github-webhook-receiver /app/github-webhook-receiver
EXPOSE 8080
CMD ["/app/github-webhook-receiver"]
