package agents

import (
    "errors"

    "github.com/google/uuid"
)

type Citation struct {
    ClauseID   uuid.UUID `json:"clause_id"`
    ClausePath string    `json:"clause_path"`
    Quote      string    `json:"quote"`
}

type Envelope struct {
    AgentID          string         `json:"agent_id"`
    SchemaVersion    string         `json:"schema_version"`
    TraceID          string         `json:"trace_id"`
    Citations        []Citation     `json:"citations"`
    Confidence       float64        `json:"confidence"`
    NeedsHumanReview bool           `json:"needs_human_review"`
    Payload          map[string]any `json:"payload"`
}

var citationRequiredAgents = map[string]bool{
    "A04_change_analyzer":       true,
    "A06_interpretation_writer": true,
    "A07_guide_writer":          true,
    "A08_checklist_writer":      true,
}

func (e *Envelope) EnforceReviewGate() error {
    if e.Confidence < 0 || e.Confidence > 1 {
        return errors.New("confidence must be within [0, 1]")
    }
    if e.SchemaVersion == "" {
        e.SchemaVersion = "1.0"
    }
    if e.Confidence < 0.85 {
        e.NeedsHumanReview = true
    }
    if citationRequiredAgents[e.AgentID] && len(e.Citations) == 0 {
        e.NeedsHumanReview = true
    }
    return nil
}
