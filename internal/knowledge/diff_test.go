package knowledge

import (
    "strings"
    "testing"
)

func TestDiffRunesAndSubstantiveImpact(t *testing.T) {
    oldText := "数据处理者应当定期抽查访问记录。"
    newText := "数据处理者应当留存完整处理日志，并在3日内完成报送。"
    tokens := diffRunes(oldText, newText)
    var rebuiltOld, rebuiltNew strings.Builder
    for _, tok := range tokens {
        switch tok.Op {
        case "equal":
            rebuiltOld.WriteString(tok.Text)
            rebuiltNew.WriteString(tok.Text)
        case "delete":
            rebuiltOld.WriteString(tok.Text)
        case "insert":
            rebuiltNew.WriteString(tok.Text)
        }
    }
    if rebuiltOld.String() != oldText || rebuiltNew.String() != newText {
        t.Fatalf("diff tokens failed round-trip")
    }
    summary := summarizeImpact("modified", oldText, newText)
    if !strings.Contains(summary, "留存") || !strings.Contains(summary, "报送") {
        t.Fatalf("expected substantive keywords in summary, got %q", summary)
    }
}