package ingest

import "testing"

func TestContentHashAndSplitClauses(t *testing.T) {
    if ContentHash("第二十一条 应当留存日志。") != ContentHash("第二十一条\n  应当留存日志。") {
        t.Fatal("expected whitespace-insensitive hash")
    }
    raw := "第三章 重要数据保护\n第二十一条 数据处理者应当留存完整处理日志。\n涉及跨部门共享的，应当记录接收方权限（不少于3年）。\n"
    clauses := SplitClauses(raw)
    if len(clauses) != 2 || clauses[0].ClausePath != "第二十一条第一款" || clauses[1].ClausePath != "第二十一条第二款" {
        t.Fatalf("unexpected clauses: %+v", clauses)
    }
}
