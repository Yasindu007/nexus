MODULE := github.com/nexus-cloud-platform/nexus
DSN ?= postgres://nexus:nexus@localhost:55432/nexus?sslmode=disable
MIGRATIONS := db/migrations

.PHONY: build
build:
	go build ./...

.PHONY: vet
vet:
	go vet ./...

.PHONY: lint
lint:
	golangci-lint run ./...

.PHONY: test
test:
	go test ./...

.PHONY: test-integration
test-integration:
	go test -tags=integration ./...

.PHONY: migrate-up
migrate-up:
	migrate -path $(MIGRATIONS) -database "$(DSN)" up

.PHONY: migrate-down
migrate-down:
	migrate -path $(MIGRATIONS) -database "$(DSN)" down

.PHONY: postgres-up
postgres-up:
	docker compose up -d postgres

.PHONY: postgres-down
postgres-down:
	docker compose down
