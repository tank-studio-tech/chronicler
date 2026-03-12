FROM golang:1.25.3-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/github-webhook-emitter .

FROM alpine:3.20
RUN adduser -D -u 10001 emitter
USER emitter
WORKDIR /app
COPY --from=build /out/github-webhook-emitter /app/github-webhook-emitter
CMD ["/app/github-webhook-emitter"]
