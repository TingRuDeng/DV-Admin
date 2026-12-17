package system

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/xuri/excelize/v2"
)

func TestNoticeTargetParsingAndOutputFiltering(t *testing.T) {
	ids, present, err := parseNoticeTargetIDs(json.RawMessage(`[1,2,2]`))
	if err != nil || !present || len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatalf("array parsing = %v %v %v", ids, present, err)
	}
	for _, invalid := range []string{`[0]`, `[-1]`, `[1,0,2]`, `0`, `-1`, `2147483648`} {
		if _, present, err := parseNoticeTargetIDs(json.RawMessage(invalid)); err == nil || !present {
			t.Fatalf("target ids %s should be rejected, present=%v err=%v", invalid, present, err)
		}
	}
	ids, present, err = parseNoticeTargetIDs(json.RawMessage(`"1, 2,1"`))
	if err != nil || !present || len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatalf("string parsing = %v %v %v", ids, present, err)
	}
	ids, present, err = parseNoticeTargetIDs(json.RawMessage(`5`))
	if err != nil || !present || len(ids) != 1 || ids[0] != 5 {
		t.Fatalf("single number parsing = %v %v %v", ids, present, err)
	}
	if _, present, err = parseNoticeTargetIDs(json.RawMessage(`null`)); err != nil || !present {
		t.Fatalf("null parsing = %v %v", present, err)
	}
	if _, _, err = parseNoticeTargetIDs(json.RawMessage(`{"bad":1}`)); err == nil {
		t.Fatal("object target ids should be rejected")
	}
	if _, _, err = parseNoticeTargetIDs(json.RawMessage(`"abc"`)); err == nil {
		t.Fatal("invalid comma ids should be rejected")
	}
	if _, err := parseCommaSeparatedIDs("1,0"); err == nil {
		t.Fatal("non-positive target id should be rejected")
	}

	row := sqlcgen.SystemNotice{
		ID:            3,
		Title:         "通知",
		Content:       "正文内容",
		Type:          1,
		Level:         "H",
		TargetType:    2,
		TargetUserIds: []byte(`[7,8]`),
		PublisherID:   &[]int32{1}[0],
		PublisherName: "管理员",
		PublishStatus: 1,
		CreatedAt:     pgtype.Timestamptz{Time: time.Now(), Valid: true},
		UpdatedAt:     pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}
	masked := noticePageOut(row, false, false)
	if masked.Content != MaskedText || len(masked.TargetUserIDs) != 0 {
		t.Fatalf("masked notice output = %#v", masked)
	}
	plain := noticePageOut(row, true, true)
	if plain.Content != "正文内容" || len(plain.TargetUserIDs) != 2 || plain.TargetUserIDs[1] != 8 {
		t.Fatalf("plain notice output = %#v", plain)
	}
	detail := noticeDetailOut(row)
	if detail.Content != "正文内容" || detail.PublishTime != nil || detail.Title != "通知" {
		t.Fatalf("notice detail = %#v", detail)
	}
}

func TestLogParsingAndMaskingHelpers(t *testing.T) {
	parsed, err := parseLogDateTime("2026-03-04")
	if err != nil || parsed == nil || parsed.Hour() != 0 || parsed.Location() == time.UTC {
		t.Fatalf("date parsing = %v, %v", parsed, err)
	}
	parsed, err = parseLogDateTime("2026-03-04T05:06:07Z")
	if err != nil || parsed == nil || parsed.UTC().Hour() != 5 {
		t.Fatalf("rfc3339 parsing = %v, %v", parsed, err)
	}
	for _, invalid := range []string{"", "not-a-date", "2026-13-40"} {
		if _, err := parseLogDateTime(invalid); err == nil {
			t.Fatalf("invalid datetime %q should fail", invalid)
		}
	}
	ids, err := parsePositiveIDList("3, 1,3,2", "bad", "empty")
	if err != nil || len(ids) != 3 || ids[0] != 3 || ids[1] != 1 || ids[2] != 2 {
		t.Fatalf("parsePositiveIDList = %v, %v", ids, err)
	}
	for _, invalid := range []string{"", " , ", "0", "-1", "abc", "1,x"} {
		if _, err := parsePositiveIDList(invalid, "bad", "empty"); err == nil {
			t.Fatalf("invalid id list %q should fail", invalid)
		}
	}
	if maskIPString("192.168.1.20") != "192.168.1.*" || maskIPString("") != "" ||
		maskPayloadString("") != "" || maskPayloadString("secret") != MaskedText {
		t.Fatal("log masking helpers mismatch")
	}
	context := MaskLogRequestContext(map[string]any{
		"body":   map[string]any{"email": "a@b.c"},
		"query":  map[string]any{"search": "x"},
		"custom": "kept",
	})
	if context["body"] != MaskedText || context["query"] != MaskedText || context["custom"] != "kept" {
		t.Fatalf("masked request context = %#v", context)
	}
	if sortedFailureCodes([]BatchDeleteFailure{{ErrorCode: "B"}, {ErrorCode: "A"}, {ErrorCode: "A"}}) == nil {
		t.Fatal("failure codes should be non-nil")
	}
}

func TestImportTemplateAndWorkbookParsing(t *testing.T) {
	file, err := BuildUserImportTemplate()
	if err != nil {
		t.Fatalf("BuildUserImportTemplate() error = %v", err)
	}
	if file.Filename != "用户导入模板.xlsx" || file.ContentType != xlsxContentType {
		t.Fatalf("unexpected template metadata: %#v", file)
	}
	content, err := base64.StdEncoding.DecodeString(file.Content)
	if err != nil {
		t.Fatalf("decode template base64: %v", err)
	}
	workbook, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("open template: %v", err)
	}
	rows, err := workbook.GetRows(workbook.GetSheetList()[0])
	_ = workbook.Close()
	if err != nil || len(rows) != 2 {
		t.Fatalf("template rows = %#v, %v", rows, err)
	}
	if rows[0][0] != "用户名*" || rows[1][0] != "zhangsan" {
		t.Fatalf("unexpected template content: %#v", rows)
	}

	createWorkbook := func(headers []string, rows [][]string) []byte {
		workbook := excelize.NewFile()
		defer func() { _ = workbook.Close() }()
		for index, header := range headers {
			cell, _ := excelize.CoordinatesToCellName(index+1, 1)
			_ = workbook.SetCellValue("Sheet1", cell, header)
		}
		for rowIndex, row := range rows {
			for index, value := range row {
				cell, _ := excelize.CoordinatesToCellName(index+1, rowIndex+2)
				_ = workbook.SetCellValue("Sheet1", cell, value)
			}
		}
		buffer, _ := workbook.WriteToBuffer()
		return buffer.Bytes()
	}
	headers := []string{"用户名*", "姓名", "邮箱", "手机号", "性别", "部门ID", "角色ID(多个用逗号分隔)"}
	columns, parsedRows, err := parseImportWorkbook(createWorkbook(headers, [][]string{
		{"u1", "张三", "u1@example.com", "13800000001", "1", "1", "1,2"},
		{"u2", "李四", "", "", "2", "", ""},
	}))
	if err != nil || columns.username != 0 || columns.role != 6 || len(parsedRows) != 2 || parsedRows[1].rowIndex != 3 {
		t.Fatalf("parseImportWorkbook = %#v %#v %v", columns, parsedRows, err)
	}
	if _, _, err := parseImportWorkbook(createWorkbook([]string{"姓名"}, [][]string{{"张三"}})); err == nil {
		t.Fatal("missing username header should be rejected")
	}
	if _, _, err := parseImportWorkbook(createWorkbook([]string{""}, nil)); err == nil {
		t.Fatal("empty header should be rejected")
	}
	dataRows := make([][]string, 0, maxImportDataRows+1)
	for index := 0; index < maxImportDataRows+1; index++ {
		dataRows = append(dataRows, []string{"user" + strings.Repeat("x", index%5)})
	}
	if _, _, err := parseImportWorkbook(createWorkbook([]string{"用户名*"}, dataRows)); err == nil {
		t.Fatal("more than 500 data rows should be rejected")
	}
	if _, err := excelize.OpenReader(bytes.NewReader([]byte("not xlsx"))); err == nil {
		t.Fatal("invalid xlsx should fail to open")
	}
}

func TestNoticePermissionHelpers(t *testing.T) {
	if filterNoticeContent("", false) != "" || filterNoticeContent("abc", false) != MaskedText ||
		filterNoticeContent("abc", true) != "abc" {
		t.Fatal("filterNoticeContent mismatch")
	}
	if len(filterNoticeTargetIDs([]int32{1, 2}, false)) != 0 || len(filterNoticeTargetIDs([]int32{1, 2}, true)) != 2 {
		t.Fatal("filterNoticeTargetIDs mismatch")
	}
}
