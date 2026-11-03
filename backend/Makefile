.PHONY: tidy build vet test run docker-up docker-down migrate

tidy:
	go mod tidy

build:
	go build ./...

vet:
	go vet ./...

test:
	go test -race ./...

run:
	go run ./cmd/api

docker-up:
	cd .. && docker compose up -d postgres redis

docker-down:
	cd .. && docker compose down

migrate:
	go run ./cmd/api