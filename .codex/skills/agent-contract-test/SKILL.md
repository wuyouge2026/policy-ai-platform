---
name: agent-contract-test
description: Validate A01-A11 Agent outputs against Go Envelope structs, confidence gates, and clause citations.
---
1. Run `go test -race -v ./internal/agents/...`.
2. Confirm A04/A06/A07/A08 include at least one valid `clause_id` citation.
3. Confirm `(*Envelope).EnforceReviewGate()` sets `NeedsHumanReview = true` when `Confidence < 0.85`.
