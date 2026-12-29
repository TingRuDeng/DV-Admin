package system

import "testing"

func TestSanitizeCSVCellEscapesFormulasAndKeepsNormalValues(t *testing.T) {
	cases := map[string]string{
		"=HYPERLINK(...)": "'=HYPERLINK(...)",
		"+cmd":            "'+cmd",
		"-1+1":            "'-1+1",
		"@SUM(A1)":        "'@SUM(A1)",
		" =1+1":           "' =1+1",
		"\t=1+1":          "'\t=1+1",
		"\r=1+1":          "'\r=1+1",
		"\n=1+1":          "'\n=1+1",
		"\tplain":         "'\tplain",
		"normal_user":     "normal_user",
		"普通姓名":            "普通姓名",
		"":                "",
	}
	for raw, expected := range cases {
		if got := sanitizeCSVCell(raw); got != expected {
			t.Fatalf("sanitizeCSVCell(%q) = %q, want %q", raw, got, expected)
		}
	}
}
