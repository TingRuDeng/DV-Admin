package system

import (
	"strings"
	"testing"
)

func TestBuildLogListFilterClausesUsernameMatchesNameAndUsername(t *testing.T) {
	args := []any{[]int32{7}}
	clauses := []string{"l.user_id = ANY($1::integer[])"}

	clauses = append(
		clauses,
		buildLogListFilterClauses(LogPageParams{Username: "  张三  "}, &args)...,
	)

	if len(args) != 2 || args[1] != "%张三%" {
		t.Fatalf("args = %#v, want trimmed username pattern", args)
	}
	whereSQL := " WHERE " + strings.Join(clauses, " AND ")
	wantSQL := " WHERE l.user_id = ANY($1::integer[]) AND (l.username ILIKE $2 OR l.name ILIKE $2)"
	if whereSQL != wantSQL {
		t.Fatalf("where SQL = %q, want %q", whereSQL, wantSQL)
	}
}

func TestBuildLogListFilterClausesSkipsBlankUsername(t *testing.T) {
	args := []any{"existing"}
	clauses := buildLogListFilterClauses(LogPageParams{Username: "   "}, &args)

	if len(clauses) != 0 || len(args) != 1 {
		t.Fatalf("clauses = %#v, args = %#v, want no username filter", clauses, args)
	}
}
