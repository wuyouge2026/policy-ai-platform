package knowledge

import (
    "context"
    "encoding/json"
    "fmt"
    "strings"

    "github.com/google/uuid"
    "github.com/jackc/pgx/v5/pgxpool"
)

type ClauseRow struct {
    ID         uuid.UUID
    ClausePath string
    SortOrder  int
    BodyText   string
}

type DiffToken struct {
    Op   string `json:"op"`
    Text string `json:"text"`
}

type DiffPair struct {
    OldClauseID   *string     `json:"old_clause_id"`
    NewClauseID   *string     `json:"new_clause_id"`
    ClausePath    string      `json:"clause_path"`
    ChangeType    string      `json:"change_type"`
    DiffTokens    []DiffToken `json:"diff_tokens"`
    ImpactSummary string      `json:"impact_summary"`
    Confidence    float64     `json:"confidence"`
}

var substantiveKeywords = []string{
    "应当", "必须", "不得", "禁止", "备案", "报送", "评估", "留存", "日志", "罚", "日内", "小时内",
}

func loadVersionClauses(ctx context.Context, pool *pgxpool.Pool, versionID string) ([]ClauseRow, error) {
    rows, err := pool.Query(ctx, `
        SELECT id, clause_path, sort_order, body_text
        FROM reg_clauses
        WHERE version_id = $1::uuid
        ORDER BY sort_order ASC
    `, versionID)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    var out []ClauseRow
    for rows.Next() {
        var c ClauseRow
        if err := rows.Scan(&c.ID, &c.ClausePath, &c.SortOrder, &c.BodyText); err != nil {
            return nil, err
        }
        out = append(out, c)
    }
    return out, rows.Err()
}

func runeBigramJaccard(a, b string) float64 {
    grams := func(s string) map[string]struct{} {
        r := []rune(strings.TrimSpace(s))
        m := make(map[string]struct{})
        if len(r) == 1 {
            m[string(r)] = struct{}{}
            return m
        }
        for i := 0; i < len(r)-1; i++ {
            m[string(r[i:i+2])] = struct{}{}
        }
        return m
    }
    ga, gb := grams(a), grams(b)
    if len(ga) == 0 && len(gb) == 0 {
        return 1
    }
    inter := 0
    for k := range ga {
        if _, ok := gb[k]; ok {
            inter++
        }
    }
    union := len(ga) + len(gb) - inter
    if union == 0 {
        return 0
    }
    return float64(inter) / float64(union)
}

func diffRunes(oldText, newText string) []DiffToken {
    a, b := []rune(oldText), []rune(newText)
    m, n := len(a), len(b)
    dp := make([][]int, m+1)
    for i := range dp {
        dp[i] = make([]int, n+1)
    }
    for i := m - 1; i >= 0; i-- {
        for j := n - 1; j >= 0; j-- {
            if a[i] == b[j] {
                dp[i][j] = dp[i+1][j+1] + 1
            } else if dp[i+1][j] >= dp[i][j+1] {
                dp[i][j] = dp[i+1][j]
            } else {
                dp[i][j] = dp[i][j+1]
            }
        }
    }
    var tokens []DiffToken
    appendTok := func(op string, r rune) {
        if sz := len(tokens); sz > 0 && tokens[sz-1].Op == op {
            tokens[sz-1].Text += string(r)
            return
        }
        tokens = append(tokens, DiffToken{Op: op, Text: string(r)})
    }
    i, j := 0, 0
    for i < m && j < n {
        if a[i] == b[j] {
            appendTok("equal", a[i])
            i++
            j++
        } else if dp[i+1][j] >= dp[i][j+1] {
            appendTok("delete", a[i])
            i++
        } else {
            appendTok("insert", b[j])
            j++
        }
    }
    for ; i < m; i++ {
        appendTok("delete", a[i])
    }
    for ; j < n; j++ {
        appendTok("insert", b[j])
    }
    return tokens
}

func summarizeImpact(changeType, oldText, newText string) string {
    if changeType == "renumbered" {
        return "仅条号顺延，正文义务未发生实质变化。"
    }
    var hits []string
    for _, kw := range substantiveKeywords {
        if strings.Contains(oldText, kw) != strings.Contains(newText, kw) {
            hits = append(hits, kw)
        }
    }
    if len(hits) > 0 {
        return fmt.Sprintf("涉及强制/合规要素变动（关键词：%s），建议进入人工复核。", strings.Join(hits, "、"))
    }
    switch changeType {
    case "added":
        return "新增条款，需评估是否补充内部控制与自查项。"
    case "deleted":
        return "删除条款，需确认原有管控要求是否合并至其他条款。"
    case "modified":
        return "条款表述调整，建议核对适用范围与执行口径。"
    default:
        return "无变化。"
    }
}

func CompareAndPersistVersions(
    ctx context.Context,
    pool *pgxpool.Pool,
    oldVersionID, newVersionID string,
    onlySubstantive bool,
) ([]DiffPair, map[string]int, error) {
    oldClauses, err := loadVersionClauses(ctx, pool, oldVersionID)
    if err != nil {
        return nil, nil, err
    }
    newClauses, err := loadVersionClauses(ctx, pool, newVersionID)
    if err != nil {
        return nil, nil, err
    }
    oldByPath := make(map[string]int, len(oldClauses))
    for i, c := range oldClauses {
        oldByPath[c.ClausePath] = i
    }
    usedOld := make([]bool, len(oldClauses))
    usedNew := make([]bool, len(newClauses))
    var pairs []DiffPair

    for j, nc := range newClauses {
        i, ok := oldByPath[nc.ClausePath]
        if !ok {
            continue
        }
        usedOld[i] = true
        usedNew[j] = true
        oc := oldClauses[i]
        oldID, newID := oc.ID.String(), nc.ID.String()
        changeType := "unchanged"
        conf := 0.98
        if oc.BodyText != nc.BodyText {
            changeType = "modified"
            conf = 0.92
        }
        pairs = append(pairs, DiffPair{
            OldClauseID:   &oldID,
            NewClauseID:   &newID,
            ClausePath:    nc.ClausePath,
            ChangeType:    changeType,
            DiffTokens:    diffRunes(oc.BodyText, nc.BodyText),
            ImpactSummary: summarizeImpact(changeType, oc.BodyText, nc.BodyText),
            Confidence:    conf,
        })
    }

    for j, nc := range newClauses {
        if usedNew[j] {
            continue
        }
        bestIdx, bestScore := -1, 0.0
        for i, oc := range oldClauses {
            if usedOld[i] {
                continue
            }
            if s := runeBigramJaccard(oc.BodyText, nc.BodyText); s > bestScore {
                bestScore = s
                bestIdx = i
            }
        }
        newID := nc.ID.String()
        if bestIdx >= 0 && bestScore >= 0.55 {
            usedOld[bestIdx] = true
            usedNew[j] = true
            oc := oldClauses[bestIdx]
            oldID := oc.ID.String()
            changeType := "modified"
            if oc.BodyText == nc.BodyText {
                changeType = "renumbered"
            }
            pairs = append(pairs, DiffPair{
                OldClauseID:   &oldID,
                NewClauseID:   &newID,
                ClausePath:    nc.ClausePath,
                ChangeType:    changeType,
                DiffTokens:    diffRunes(oc.BodyText, nc.BodyText),
                ImpactSummary: summarizeImpact(changeType, oc.BodyText, nc.BodyText),
                Confidence:    0.86,
            })
            continue
        }
        pairs = append(pairs, DiffPair{
            NewClauseID:   &newID,
            ClausePath:    nc.ClausePath,
            ChangeType:    "added",
            DiffTokens:    []DiffToken{{Op: "insert", Text: nc.BodyText}},
            ImpactSummary: summarizeImpact("added", "", nc.BodyText),
            Confidence:    0.90,
        })
    }

    for i, oc := range oldClauses {
        if usedOld[i] {
            continue
        }
        oldID := oc.ID.String()
        pairs = append(pairs, DiffPair{
            OldClauseID:   &oldID,
            ClausePath:    oc.ClausePath,
            ChangeType:    "deleted",
            DiffTokens:    []DiffToken{{Op: "delete", Text: oc.BodyText}},
            ImpactSummary: summarizeImpact("deleted", oc.BodyText, ""),
            Confidence:    0.90,
        })
    }

    tx, err := pool.Begin(ctx)
    if err != nil {
        return nil, nil, err
    }
    defer tx.Rollback(ctx)

    if _, err := tx.Exec(ctx, `
        DELETE FROM clause_diffs
        WHERE old_version_id = $1::uuid AND new_version_id = $2::uuid
    `, oldVersionID, newVersionID); err != nil {
        return nil, nil, err
    }

    counts := map[string]int{"added": 0, "modified": 0, "deleted": 0, "renumbered": 0, "unchanged": 0}
    filtered := make([]DiffPair, 0, len(pairs))
    for _, p := range pairs {
        counts[p.ChangeType]++
        tokJSON, _ := json.Marshal(p.DiffTokens)
        if _, err := tx.Exec(ctx, `
            INSERT INTO clause_diffs (
              old_version_id, new_version_id, old_clause_id, new_clause_id,
              change_type, diff_tokens, impact_summary, confidence
            )
            VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6::jsonb, $7, $8)
        `, oldVersionID, newVersionID, p.OldClauseID, p.NewClauseID, p.ChangeType, string(tokJSON), p.ImpactSummary, p.Confidence); err != nil {
            return nil, nil, err
        }
        if onlySubstantive && (p.ChangeType == "unchanged" || p.ChangeType == "renumbered") {
            continue
        }
        filtered = append(filtered, p)
    }
    if err := tx.Commit(ctx); err != nil {
        return nil, nil, err
    }
    return filtered, counts, nil
}