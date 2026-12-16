.PHONY: sqlc lint test test-integration migrate seed serve

sqlc:
	sqlc generate

lint:
	go vet ./...
	golangci-lint run

test:
	go test -race ./...

test-integration:
	go test -tags=integration -race -v ./internal/integration/...

migrate:
	go run ./cmd/server migrate

seed:
	go run ./cmd/server seed

serve:
	go run ./cmd/server serve
