---
name: clause-diff-bench
description: Run clause alignment and substantive change diff benchmarks against golden pairs.
---
1. Run `go test -race -v ./internal/knowledge/...`.
2. Separate `renumbered` shifts from substantive obligation changes.
