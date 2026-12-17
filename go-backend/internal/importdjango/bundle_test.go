package importdjango

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChecksumRowsDeterministicSortedByKey(t *testing.T) {
	schema, _ := SchemaFor("system_departments")
	rowOne := Row{
		"id": int64(1), "created_at": "2025-01-02T03:04:05.123456Z",
		"updated_at": "2025-01-02T03:04:05.123456Z", "name": "总部",
		"status": int64(1), "sort": int64(1), "parent_id": nil,
	}
	rowTwo := Row{
		"id": int64(2), "created_at": "2025-01-02T03:04:05.123456Z",
		"updated_at": "2025-01-02T03:04:05.123456Z", "name": "子部门",
		"status": int64(1), "sort": int64(2), "parent_id": int64(1),
	}
	first, err := ChecksumRows(schema, []Row{rowTwo, rowOne})
	if err != nil {
		t.Fatalf("ChecksumRows() error = %v", err)
	}
	second, err := ChecksumRows(schema, []Row{rowOne, rowTwo})
	if err != nil {
		t.Fatalf("ChecksumRows() second error = %v", err)
	}
	if first != second {
		t.Fatalf("row input order changed checksum: %s != %s", first, second)
	}
	changedRow := Row{}
	for key, value := range rowOne {
		changedRow[key] = value
	}
	changedRow["name"] = "已修改"
	changed, err := ChecksumRows(schema, []Row{rowOne, rowTwo, changedRow})
	if err != nil {
		t.Fatalf("ChecksumRows() changed error = %v", err)
	}
	if changed == first {
		t.Fatal("changed row must change checksum")
	}
	empty, err := ChecksumRows(schema, nil)
	if err != nil {
		t.Fatalf("ChecksumRows() empty error = %v", err)
	}
	sum := sha256.Sum256(nil)
	if empty != hex.EncodeToString(sum[:]) {
		t.Fatalf("empty table checksum = %s", empty)
	}
}

func TestParseAndNormalizeRowValidation(t *testing.T) {
	schema, _ := SchemaFor("system_departments")
	valid := `{"id":5,"created_at":"2025-01-02 03:04:05.123456+00:00","updated_at":"2025-01-02T03:04:05.123456Z","name":"总部","status":1,"sort":0,"parent_id":null}`
	row, err := parseAndNormalizeRow(schema, valid)
	if err != nil {
		t.Fatalf("valid row rejected: %v", err)
	}
	if row["created_at"] != "2025-01-02T03:04:05.123456Z" || row["id"] != int64(5) {
		t.Fatalf("unexpected normalized row: %#v", row)
	}
	cases := []string{
		`{"id":2147483648,"created_at":"2025-01-02T03:04:05Z","updated_at":"2025-01-02T03:04:05Z","name":"x","status":1,"sort":0}`,
		`{"id":0,"created_at":"2025-01-02T03:04:05Z","updated_at":"2025-01-02T03:04:05Z","name":"x","status":1,"sort":0}`,
		`{"id":1,"created_at":"2025-01-02T03:04:05Z","updated_at":"2025-01-02T03:04:05Z","name":"x","status":"1","sort":0}`,
		`{"id":1,"created_at":"2025-01-02T03:04:05Z","updated_at":"2025-01-02T03:04:05Z","status":1,"sort":0}`,
		`{"id":1,"created_at":"2025-01-02T03:04:05Z","updated_at":"2025-01-02T03:04:05Z","name":"x","status":1,"sort":0,"unknown":1}`,
		`{"id":1,"created_at":"2025-01-02T03:04:05Z","updated_at":"2025-01-02T03:04:05Z","name":"x","status":1,"sort":0} trailing`,
	}
	for _, payload := range cases {
		if _, err := parseAndNormalizeRow(schema, payload); err == nil {
			t.Fatalf("invalid row accepted: %s", payload)
		}
	}
}

func writeEmptyBundle(t *testing.T, dir string) Manifest {
	t.Helper()
	tablesDir := filepath.Join(dir, TablesDirectoryName)
	if err := os.MkdirAll(tablesDir, 0o755); err != nil {
		t.Fatalf("mkDir tables: %v", err)
	}
	emptySum := sha256.Sum256(nil)
	manifest := Manifest{
		SchemaVersion: ManifestSchemaVersion,
		Source:        "unit-test",
		ExportedAt:    "2025-01-02T03:04:05Z",
		Tables:        map[string]ManifestTable{},
	}
	for _, table := range importOrder {
		if err := os.WriteFile(filepath.Join(tablesDir, table+".ndjson"), nil, 0o644); err != nil {
			t.Fatalf("write %s: %v", table, err)
		}
		manifest.Tables[table] = ManifestTable{
			Rows:   0,
			Bytes:  0,
			SHA256: hex.EncodeToString(emptySum[:]),
		}
	}
	encoded, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(dir, ManifestFileName), encoded, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return manifest
}

func TestLoadBundlePreflightManifestAndFileChecks(t *testing.T) {
	dir := t.TempDir()
	writeEmptyBundle(t, dir)
	bundle, err := LoadBundle(dir)
	if err != nil {
		t.Fatalf("empty valid bundle rejected: %v", err)
	}
	if len(bundle.Tables) != len(importOrder) {
		t.Fatalf("loaded table count = %d", len(bundle.Tables))
	}

	t.Run("row count mismatch", func(t *testing.T) {
		target := t.TempDir()
		manifest := writeEmptyBundle(t, target)
		entry := manifest.Tables["system_users"]
		entry.Rows = 1
		manifest.Tables["system_users"] = entry
		encoded, _ := json.Marshal(manifest)
		if err := os.WriteFile(filepath.Join(target, ManifestFileName), encoded, 0o644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
		if _, err := LoadBundle(target); err == nil || !strings.Contains(err.Error(), "行数") {
			t.Fatalf("row count mismatch error = %v", err)
		}
	})

	t.Run("missing table file", func(t *testing.T) {
		target := t.TempDir()
		writeEmptyBundle(t, target)
		if err := os.Remove(filepath.Join(target, TablesDirectoryName, "system_roles.ndjson")); err != nil {
			t.Fatalf("remove table file: %v", err)
		}
		if _, err := LoadBundle(target); err == nil {
			t.Fatal("missing table file must be rejected")
		}
	})

	t.Run("same row count but byte mismatch", func(t *testing.T) {
		target := t.TempDir()
		writeEmptyBundle(t, target)
		if err := os.WriteFile(
			filepath.Join(target, TablesDirectoryName, "system_roles.ndjson"),
			[]byte("{}\n"),
			0o644,
		); err != nil {
			t.Fatalf("write tampered table: %v", err)
		}
		if _, err := LoadBundle(target); err == nil || !strings.Contains(err.Error(), "字节数") {
			t.Fatalf("byte mismatch error = %v", err)
		}
	})

	t.Run("schema version", func(t *testing.T) {
		target := t.TempDir()
		manifest := writeEmptyBundle(t, target)
		manifest.SchemaVersion = 2
		encoded, _ := json.Marshal(manifest)
		if err := os.WriteFile(filepath.Join(target, ManifestFileName), encoded, 0o644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
		if _, err := LoadBundle(target); err == nil {
			t.Fatal("schemaVersion != 1 must be rejected")
		}
	})
}

func TestReportString(t *testing.T) {
	report := Report{
		DryRun: true,
		Tables: []TableReport{{Table: "system_users", Rows: 2, SHA256: "abc"}},
	}
	output := report.String()
	if !strings.Contains(output, "system_users: rows=2 sha256=abc") ||
		!strings.Contains(output, "import-django dry-run passed") {
		t.Fatalf("unexpected report output: %s", output)
	}
}
