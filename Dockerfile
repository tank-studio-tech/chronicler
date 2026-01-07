FROM golang:1.25.3-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/worker ./cmd/worker

FROM alpine:3.20
RUN adduser -D -u 10001 chronicler
USER chronicler
WORKDIR /app
COPY --from=build /out/api /app/api
COPY --from=build /out/worker /app/worker
CMD ["/app/api"]
