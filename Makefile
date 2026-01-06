.PHONY: up migrate test lint

up:
	docker-compose up --build

migrate:
	docker-compose run --rm migrate

test:
	go test ./...

lint:
	go vet ./...
