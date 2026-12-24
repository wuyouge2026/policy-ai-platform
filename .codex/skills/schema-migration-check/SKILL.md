---
name: schema-migration-check
description: Verify alignment across SQL migrations, Go structs, and net/http API routes.
---
1. Apply `packages/db/migrations/001_init.sql` to PostgreSQL 16 + `pgvector`.
2. Compare SQL CHECK constraints against Go structs in `cmd/api/main.go` and `internal/`.
3. Run `go vet ./... && go test -race ./...`.
