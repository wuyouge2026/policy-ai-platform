package knowledge

import (
    "context"
    "strings"

    "github.com/jackc/pgx/v5/pgxpool"
)

type StandardMatch struct {
    StandardID   string  `json:"standard_id"`
    StdNo        string  `json:"std_no"`
    Title        string  `json:"title"`
    StdType      string  `json:"std_type"`
    RelationType string  `json:"relation_type"`
    Score        float64 `json:"score"`
}

func inferRelationType(stdType, bodyText string) string {
    if stdType == "GB" {
        return "mandatory_basis"
    }
    if strings.Contains(bodyText, "评估") || strings.Contains(bodyText, "检测") || strings.Contains(bodyText, "测试") {
        return "test_method"
    }
    return "implementation_guide"
}

func LinkStandardsForClause(ctx context.Context, pool *pgxpool.Pool, clauseID string, topK int) ([]StandardMatch, error) {
    if topK < 1 || topK > 20 {
        topK = 5
    }
    var bodyText, domain string
    if err := pool.QueryRow(ctx, `
        SELECT c.body_text, d.domain
        FROM reg_clauses c
        JOIN reg_versions v ON v.id = c.version_id
        JOIN reg_documents d ON d.id = v.document_id
        WHERE c.id = $1::uuid
    `, clauseID).Scan(&bodyText, &domain); err != nil {
        return nil, err
    }

    rows, err := pool.Query(ctx, `
        WITH target AS (
          SELECT body_text, embedding FROM reg_clauses WHERE id = $1::uuid
        )
        SELECT
          s.id::text,
          s.std_no,
          s.title,
          s.std_type,
          LEAST(
            0.99,
            ROUND(
              (
                CASE
                  WHEN t.embedding IS NOT NULL AND s.embedding IS NOT NULL
                    THEN 0.65 * GREATEST(0, 1 - (s.embedding <=> t.embedding))
                       + 0.35 * similarity(s.title || ' ' || s.summary, t.body_text)
                  ELSE 0.70 * GREATEST(similarity(s.title || ' ' || s.summary, t.body_text), 0.35)
                     + CASE WHEN s.domain = $2 THEN 0.22 ELSE 0.08 END
                END
              )::numeric,
              2
            )
          )::float8 AS score
        FROM industry_standards s
        CROSS JOIN target t
        WHERE s.status = 'effective'
        ORDER BY score DESC
        LIMIT $3
    `, clauseID, domain, topK)
    if err != nil {
        return nil, err
    }
    defer rows.Close()

    var matches []StandardMatch
    for rows.Next() {
        var m StandardMatch
        if err := rows.Scan(&m.StandardID, &m.StdNo, &m.Title, &m.StdType, &m.Score); err != nil {
            return nil, err
        }
        m.RelationType = inferRelationType(m.StdType, bodyText)
        matches = append(matches, m)
    }
    if err := rows.Err(); err != nil {
        return nil, err
    }

    for _, m := range matches {
        if _, err := pool.Exec(ctx, `
            INSERT INTO clause_standard_links (clause_id, standard_id, relation_type, score)
            VALUES ($1::uuid, $2::uuid, $3, $4)
            ON CONFLICT (clause_id, standard_id) DO UPDATE
              SET relation_type = CASE
                    WHEN clause_standard_links.verified_by IS NULL THEN EXCLUDED.relation_type
                    ELSE clause_standard_links.relation_type
                  END,
                  score = CASE
                    WHEN clause_standard_links.verified_by IS NULL THEN EXCLUDED.score
                    ELSE clause_standard_links.score
                  END
        `, clauseID, m.StandardID, m.RelationType, m.Score); err != nil {
            return nil, err
        }
    }
    return matches, nil
}