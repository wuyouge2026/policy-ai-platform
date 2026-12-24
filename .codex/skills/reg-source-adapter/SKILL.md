---
name: reg-source-adapter
description: Generate a Go regulatory source parser and *_test.go unit test from sample HTML.
---
1. Extract only official body text, doc_no, authority, effective_date, and attached notes.
2. Add parser and `*_test.go` under `internal/ingest/` and run `go test -race -v ./internal/ingest/...`.
