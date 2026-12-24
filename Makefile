DATABASE_URL ?= postgres://app:change_me_in_production@localhost:5432/policy_ai?sslmode=disable
PORT ?= 8000
NEXT_PUBLIC_API_BASE ?= http://localhost:$(PORT)

.PHONY: help tidy migrate seed vet test build api web
help:
    @echo "Targets: tidy | migrate | seed | vet | test | build | api | web"
tidy:
    go mod tidy
migrate:
    psql "$(DATABASE_URL)" -v ON_ERROR_STOP=1 -f packages/db/migrations/001_init.sql
seed:
    DATABASE_URL="$(DATABASE_URL)" go run ./cmd/seed
vet:
    go vet ./...
test:
    go test -v ./...
build:
    go build -o bin/api ./cmd/api
    go build -o bin/seed ./cmd/seed
api:
    DATABASE_URL="$(DATABASE_URL)" PORT="$(PORT)" go run ./cmd/api
web:
    cd apps/web && NEXT_PUBLIC_API_BASE="$(NEXT_PUBLIC_API_BASE)" npm run dev
