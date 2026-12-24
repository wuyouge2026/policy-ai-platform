package agents

import (
    "testing"

    "github.com/google/uuid"
)

func TestLowConfidenceForcesHumanReview(t *testing.T) {
    env := Envelope{
        AgentID:    "A04_change_analyzer",
        TraceID:    "tr_0001",
        Citations:  []Citation{{ClauseID: uuid.New(), ClausePath: "第一条", Quote: "原文"}},
        Confidence: 0.80,
        Payload:    map[string]any{"change_type": "modified"},
    }
    if err := env.EnforceReviewGate(); err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if !env.NeedsHumanReview {
        t.Fatal("expected NeedsHumanReview=true when confidence < 0.85")
    }
}

func TestMissingCitationForcesReviewOnWriterAgents(t *testing.T) {
    env := Envelope{
        AgentID:    "A08_checklist_writer",
        TraceID:    "tr_0002",
        Confidence: 0.96,
        Payload:    map[string]any{"items": []any{}},
    }
    if err := env.EnforceReviewGate(); err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if !env.NeedsHumanReview {
        t.Fatal("expected NeedsHumanReview=true when writer agent lacks citations")
    }
}
