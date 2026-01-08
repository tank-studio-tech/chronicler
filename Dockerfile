FROM golang:1.25.3-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/chronicler ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/worker ./cmd/worker

FROM alpine:3.20
RUN adduser -D -u 10001 chronicler
USER chronicler
WORKDIR /app
COPY --from=build /out/chronicler /app/chronicler
COPY --from=build /out/chronicler /app/api
COPY --from=build /out/worker /app/worker
COPY db/schema.sql /app/db/schema.sql
COPY migrations/*.sql /app/migrations/
CMD ["/app/api"]
