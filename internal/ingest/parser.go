package ingest

import (
    "context"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "errors"
    "fmt"
    "regexp"
    "strings"

    "github.com/google/uuid"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgxpool"
)

var (
    sectionRe = regexp.MustCompile(`^(第[一二三四五六七八九十百千零〇]+(?:编|章|节))\s*(.*)$`)
    articleRe = regexp.MustCompile(`^(第[一二三四五六七八九十百千零〇]+条)\s*(.*)$`)
    spaceRe   = regexp.MustCompile(`\s+`)
    cnNums    = []string{"一", "二", "三", "四", "五", "六", "七", "八", "九", "十"}
)

type ParsedClause struct {
    ClausePath string
    SortOrder  int
    BodyText   string
    ParentPath string
}

type RegulationInput struct {
    DocNo          string  `json:"doc_no"`
    Title          string  `json:"title"`
    Domain         string  `json:"domain"`
    Authority      string  `json:"authority"`
    HierarchyLevel int     `json:"hierarchy_level"`
    Status         string  `json:"status"`
    VersionTag     string  `json:"version_tag"`
    EffectiveDate  *string `json:"effective_date"`
    RawObjectKey   string  `json:"raw_object_key"`
    RawText        string  `json:"raw_text"`
}

type IngestResult struct {
    DocumentID   string `json:"document_id"`
    VersionID    string `json:"version_id"`
    Deduplicated bool   `json:"deduplicated"`
    ClauseCount  int    `json:"clause_count"`
}

func ContentHash(raw string) string {
    sum := sha256.Sum256([]byte(spaceRe.ReplaceAllString(raw, "")))
    return hex.EncodeToString(sum[:])
}

func SplitClauses(raw string) []ParsedClause {
    var (
        clauses      []ParsedClause
        section      string
        articleTitle string
        articleLines []string
        order        int
    )
    flush := func() {
        if articleTitle == "" {
            return
        }
        var paras []string
        for _, l := range articleLines {
            if t := strings.TrimSpace(l); t != "" {
                paras = append(paras, t)
            }
        }
        if len(paras) == 1 {
            order++
            clauses = append(clauses, ParsedClause{ClausePath: articleTitle, SortOrder: order, BodyText: paras[0], ParentPath: section})
        } else if len(paras) > 1 {
            for i, p := range paras {
                suffix := fmt.Sprintf("第%d款", i+1)
                if i < len(cnNums) {
                    suffix = "第" + cnNums[i] + "款"
                }
                order++
                clauses = append(clauses, ParsedClause{ClausePath: articleTitle + suffix, SortOrder: order, BodyText: p, ParentPath: section})
            }
        }
        articleTitle, articleLines = "", nil
    }
    for _, rawLine := range strings.Split(raw, "\n") {
        line := strings.TrimSpace(rawLine)
        if line == "" {
            continue
        }
        if m := sectionRe.FindStringSubmatch(line); m != nil {
            flush()
            section = m[1]
            continue
        }
        if m := articleRe.FindStringSubmatch(line); m != nil {
            flush()
            articleTitle = m[1]
            if strings.TrimSpace(m[2]) != "" {
                articleLines = append(articleLines, m[2])
            }
            continue
        }
        if articleTitle != "" {
            articleLines = append(articleLines, line)
        }
    }
    flush()
    return clauses
}

func IngestRegulation(ctx context.Context, pool *pgxpool.Pool, in RegulationInput) (IngestResult, error) {
    if in.Status == "" {
        in.Status = "effective"
    }
    if in.VersionTag == "" {
        in.VersionTag = "v1.0"
    }
    if in.RawObjectKey == "" {
        in.RawObjectKey = "manual/upload.txt"
    }
    hash := ContentHash(in.RawText)
    tx, err := pool.Begin(ctx)
    if err != nil {
        return IngestResult{}, err
    }
    defer tx.Rollback(ctx)

    var docID uuid.UUID
    err = tx.QueryRow(ctx, `INSERT INTO reg_documents (doc_no, title, domain, authority, hierarchy_level, status) VALUES (,,,,,) ON CONFLICT (doc_no, authority) DO UPDATE SET title=EXCLUDED.title, status=EXCLUDED.status RETURNING id`,
        in.DocNo, in.Title, in.Domain, in.Authority, in.HierarchyLevel, in.Status).Scan(&docID)
    if err != nil {
        return IngestResult{}, err
    }

    var existingVer uuid.UUID
    err = tx.QueryRow(ctx, `SELECT id FROM reg_versions WHERE document_id= AND content_hash=`, docID, hash).Scan(&existingVer)
    if err == nil {
        if err := tx.Commit(ctx); err != nil {
            return IngestResult{}, err
        }
        return IngestResult{DocumentID: docID.String(), VersionID: existingVer.String(), Deduplicated: true}, nil
    }
    if !errors.Is(err, pgx.ErrNoRows) {
        return IngestResult{}, err
    }

    if _, err := tx.Exec(ctx, `UPDATE reg_versions SET is_current=FALSE WHERE document_id=`, docID); err != nil {
        return IngestResult{}, err
    }
    eff := ""
    if in.EffectiveDate != nil {
        eff = *in.EffectiveDate
    }
    var versionID uuid.UUID
    err = tx.QueryRow(ctx, `INSERT INTO reg_versions (document_id, version_tag, effective_date, raw_object_key, content_hash, is_current) VALUES (,,NULLIF(,'')::date,,,TRUE) RETURNING id`,
        docID, in.VersionTag, eff, in.RawObjectKey, hash).Scan(&versionID)
    if err != nil {
        return IngestResult{}, err
    }

    parsed := SplitClauses(in.RawText)
    for _, c := range parsed {
        elem, _ := json.Marshal(map[string]any{"section": c.ParentPath, "confidence": 0.92, "entity_confidence": 0.97})
        if _, err := tx.Exec(ctx, `INSERT INTO reg_clauses (version_id, clause_path, sort_order, body_text, elements_json) VALUES (,,,,::jsonb)`,
            versionID, c.ClausePath, c.SortOrder, c.BodyText, string(elem)); err != nil {
            return IngestResult{}, err
        }
    }
    if err := tx.Commit(ctx); err != nil {
        return IngestResult{}, err
    }
    return IngestResult{DocumentID: docID.String(), VersionID: versionID.String(), ClauseCount: len(parsed)}, nil
}
