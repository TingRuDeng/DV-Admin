package importdjango

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	ManifestSchemaVersion = 1
	ManifestFileName      = "manifest.json"
	TablesDirectoryName   = "tables"
)

type columnKind int

const (
	kindInteger columnKind = iota
	kindBoolean
	kindString
	kindTimestamp
	kindJSONB
)

type ColumnSchema struct {
	Name      string
	Kind      columnKind
	Nullable  bool
	MaxLength int
	IsID      bool
}

type TableSchema struct {
	Name          string
	Columns       []ColumnSchema
	SortColumns   []string
	ParentColumn  string
	HasEntityID   bool
	IsRelation    bool
	UniqueColumns [][]string
	ForeignKeys   []ForeignKey
}

type ForeignKey struct {
	Column    string
	RefTable  string
	RefColumn string
	Nullable  bool
}

type Manifest struct {
	SchemaVersion int                      `json:"schemaVersion"`
	Source        string                   `json:"source"`
	ExportedAt    string                   `json:"exportedAt"`
	Tables        map[string]ManifestTable `json:"tables"`
}

type ManifestTable struct {
	Rows   int64  `json:"rows"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type Bundle struct {
	Manifest Manifest
	Tables   map[string][]Row
}

type Row map[string]any

var importOrder = []string{
	"system_departments",
	"system_permissions",
	"system_roles",
	"system_users",
	"system_notices",
	"system_notice_reads",
	"system_operation_log",
	"oauth_oidc_identities",
	"system_users_to_system_roles",
	"system_roles_to_system_permissions",
	"system_roles_to_system_departments",
}

var tableSchemas = buildTableSchemas()

func buildTableSchemas() map[string]TableSchema {
	ts := columnSchema("created_at", kindTimestamp, false, 0, false)
	updated := columnSchema("updated_at", kindTimestamp, false, 0, false)
	schemas := []TableSchema{
		{
			Name: "system_departments",
			Columns: []ColumnSchema{
				columnSchema("id", kindInteger, false, 0, true),
				ts,
				updated,
				columnSchema("name", kindString, false, 32, false),
				columnSchema("status", kindInteger, false, 0, false),
				columnSchema("sort", kindInteger, false, 0, false),
				columnSchema("parent_id", kindInteger, true, 0, true),
			},
			SortColumns:  []string{"id"},
			ParentColumn: "parent_id",
			HasEntityID:  true,
			ForeignKeys: []ForeignKey{
				{Column: "parent_id", RefTable: "system_departments", RefColumn: "id", Nullable: true},
			},
		},
		{
			Name: "system_permissions",
			Columns: []ColumnSchema{
				columnSchema("id", kindInteger, false, 0, true),
				ts,
				updated,
				columnSchema("name", kindString, false, 30, false),
				columnSchema("type", kindString, false, 8, false),
				columnSchema("route_name", kindString, true, 30, false),
				columnSchema("route_path", kindString, true, 200, false),
				columnSchema("component", kindString, true, 200, false),
				columnSchema("sort", kindInteger, false, 0, false),
				columnSchema("visible", kindInteger, false, 0, false),
				columnSchema("icon", kindString, true, 30, false),
				columnSchema("redirect", kindString, true, 200, false),
				columnSchema("perm", kindString, true, 200, false),
				columnSchema("keep_alive", kindBoolean, true, 0, false),
				columnSchema("always_show", kindBoolean, true, 0, false),
				columnSchema("params", kindJSONB, false, 0, false),
				columnSchema("desc", kindString, true, 30, false),
				columnSchema("parent_id", kindInteger, true, 0, true),
			},
			SortColumns:  []string{"id"},
			ParentColumn: "parent_id",
			HasEntityID:  true,
			ForeignKeys: []ForeignKey{
				{Column: "parent_id", RefTable: "system_permissions", RefColumn: "id", Nullable: true},
			},
		},
		{
			Name: "system_roles",
			Columns: []ColumnSchema{
				columnSchema("id", kindInteger, false, 0, true),
				ts,
				updated,
				columnSchema("name", kindString, false, 32, false),
				columnSchema("code", kindString, true, 32, false),
				columnSchema("status", kindInteger, false, 0, false),
				columnSchema("sort", kindInteger, false, 0, false),
				columnSchema("is_default", kindInteger, false, 0, false),
				columnSchema("desc", kindString, false, 50, false),
				columnSchema("data_scope", kindInteger, false, 0, false),
			},
			SortColumns:   []string{"id"},
			HasEntityID:   true,
			UniqueColumns: [][]string{{"name"}},
		},
		{
			Name: "system_users",
			Columns: []ColumnSchema{
				columnSchema("id", kindInteger, false, 0, true),
				ts,
				updated,
				columnSchema("username", kindString, false, 150, false),
				columnSchema("password", kindString, false, 128, false),
				columnSchema("name", kindString, false, 20, false),
				columnSchema("name_pinyin", kindString, false, 255, false),
				columnSchema("name_pinyin_initials", kindString, false, 128, false),
				columnSchema("email", kindString, true, 254, false),
				columnSchema("mobile", kindString, true, 11, false),
				columnSchema("avatar", kindString, false, 255, false),
				columnSchema("gender", kindInteger, false, 0, false),
				columnSchema("is_active", kindInteger, false, 0, false),
				columnSchema("is_superuser", kindBoolean, false, 0, false),
				columnSchema("is_staff", kindBoolean, false, 0, false),
				columnSchema("dept_id", kindInteger, true, 0, true),
				columnSchema("last_login", kindTimestamp, true, 0, false),
				columnSchema("first_name", kindString, false, 30, false),
				columnSchema("last_name", kindString, false, 30, false),
				columnSchema("date_joined", kindTimestamp, false, 0, false),
			},
			SortColumns: []string{"id"},
			HasEntityID: true,
			UniqueColumns: [][]string{
				{"username"},
				{"mobile"},
			},
			ForeignKeys: []ForeignKey{
				{Column: "dept_id", RefTable: "system_departments", RefColumn: "id", Nullable: true},
			},
		},
		{
			Name: "system_notices",
			Columns: []ColumnSchema{
				columnSchema("id", kindInteger, false, 0, true),
				ts,
				updated,
				columnSchema("title", kindString, false, 200, false),
				columnSchema("content", kindString, false, 0, false),
				columnSchema("type", kindInteger, false, 0, false),
				columnSchema("level", kindString, false, 10, false),
				columnSchema("target_type", kindInteger, false, 0, false),
				columnSchema("target_user_ids", kindJSONB, false, 0, false),
				columnSchema("publisher_id", kindInteger, true, 0, true),
				columnSchema("publisher_name", kindString, false, 50, false),
				columnSchema("publish_status", kindInteger, false, 0, false),
				columnSchema("publish_time", kindTimestamp, true, 0, false),
				columnSchema("revoke_time", kindTimestamp, true, 0, false),
			},
			SortColumns: []string{"id"},
			HasEntityID: true,
		},
		{
			Name: "system_notice_reads",
			Columns: []ColumnSchema{
				columnSchema("id", kindInteger, false, 0, true),
				ts,
				updated,
				columnSchema("notice_id", kindInteger, false, 0, true),
				columnSchema("user_id", kindInteger, false, 0, true),
				columnSchema("read_time", kindTimestamp, false, 0, false),
			},
			SortColumns:   []string{"id"},
			HasEntityID:   true,
			UniqueColumns: [][]string{{"notice_id", "user_id"}},
			ForeignKeys: []ForeignKey{
				{Column: "notice_id", RefTable: "system_notices", RefColumn: "id", Nullable: false},
			},
		},
		{
			Name: "system_operation_log",
			Columns: []ColumnSchema{
				columnSchema("id", kindInteger, false, 0, true),
				ts,
				updated,
				columnSchema("user_id", kindInteger, true, 0, true),
				columnSchema("username", kindString, false, 150, false),
				columnSchema("name", kindString, false, 50, false),
				columnSchema("operation", kindString, false, 100, false),
				columnSchema("method", kindString, false, 10, false),
				columnSchema("path", kindString, false, 500, false),
				columnSchema("request_id", kindString, false, 64, false),
				columnSchema("object_type", kindString, false, 100, false),
				columnSchema("object_id", kindString, false, 255, false),
				columnSchema("query_params", kindString, false, 0, false),
				columnSchema("request_context", kindJSONB, false, 0, false),
				columnSchema("request_body", kindString, false, 0, false),
				columnSchema("response_status", kindInteger, false, 0, false),
				columnSchema("response_body", kindString, false, 0, false),
				columnSchema("ip", kindString, false, 50, false),
				columnSchema("browser", kindString, false, 100, false),
				columnSchema("os", kindString, false, 100, false),
				columnSchema("execution_time", kindInteger, false, 0, false),
				columnSchema("status", kindInteger, false, 0, false),
				columnSchema("error_msg", kindString, false, 0, false),
			},
			SortColumns: []string{"id"},
			HasEntityID: true,
		},
		{
			Name: "oauth_oidc_identities",
			Columns: []ColumnSchema{
				columnSchema("id", kindInteger, false, 0, true),
				ts,
				updated,
				columnSchema("issuer", kindString, false, 255, false),
				columnSchema("subject", kindString, false, 255, false),
				columnSchema("user_id", kindInteger, false, 0, true),
				columnSchema("email", kindString, false, 254, false),
				columnSchema("last_login_at", kindTimestamp, true, 0, false),
			},
			SortColumns:   []string{"id"},
			HasEntityID:   true,
			UniqueColumns: [][]string{{"issuer", "subject"}},
			ForeignKeys: []ForeignKey{
				{Column: "user_id", RefTable: "system_users", RefColumn: "id", Nullable: false},
			},
		},
		{
			Name: "system_users_to_system_roles",
			Columns: []ColumnSchema{
				columnSchema("users_id", kindInteger, false, 0, true),
				columnSchema("roles_id", kindInteger, false, 0, true),
			},
			SortColumns:   []string{"users_id", "roles_id"},
			IsRelation:    true,
			UniqueColumns: [][]string{{"users_id", "roles_id"}},
			ForeignKeys: []ForeignKey{
				{Column: "users_id", RefTable: "system_users", RefColumn: "id"},
				{Column: "roles_id", RefTable: "system_roles", RefColumn: "id"},
			},
		},
		{
			Name: "system_roles_to_system_permissions",
			Columns: []ColumnSchema{
				columnSchema("roles_id", kindInteger, false, 0, true),
				columnSchema("permissions_id", kindInteger, false, 0, true),
			},
			SortColumns:   []string{"roles_id", "permissions_id"},
			IsRelation:    true,
			UniqueColumns: [][]string{{"roles_id", "permissions_id"}},
			ForeignKeys: []ForeignKey{
				{Column: "roles_id", RefTable: "system_roles", RefColumn: "id"},
				{Column: "permissions_id", RefTable: "system_permissions", RefColumn: "id"},
			},
		},
		{
			Name: "system_roles_to_system_departments",
			Columns: []ColumnSchema{
				columnSchema("roles_id", kindInteger, false, 0, true),
				columnSchema("departments_id", kindInteger, false, 0, true),
			},
			SortColumns:   []string{"roles_id", "departments_id"},
			IsRelation:    true,
			UniqueColumns: [][]string{{"roles_id", "departments_id"}},
			ForeignKeys: []ForeignKey{
				{Column: "roles_id", RefTable: "system_roles", RefColumn: "id"},
				{Column: "departments_id", RefTable: "system_departments", RefColumn: "id"},
			},
		},
	}
	result := make(map[string]TableSchema, len(schemas))
	for _, schema := range schemas {
		result[schema.Name] = schema
	}
	return result
}

func columnSchema(name string, kind columnKind, nullable bool, maxLength int, isID bool) ColumnSchema {
	return ColumnSchema{Name: name, Kind: kind, Nullable: nullable, MaxLength: maxLength, IsID: isID}
}

func ImportOrder() []string {
	return append([]string(nil), importOrder...)
}

// SchemaFor 返回指定表的列定义与排序键，供工具与测试按同一规范化规则生成校验和。
func SchemaFor(table string) (TableSchema, bool) {
	schema, exists := tableSchemas[table]
	return schema, exists
}

// LoadBundle 读取并完整预检 manifest 与 11 张表的 NDJSON，不触碰数据库。
func LoadBundle(srcDir string) (*Bundle, error) {
	manifestPath := filepath.Join(srcDir, ManifestFileName)
	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("读取 manifest.json 失败: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		return nil, fmt.Errorf("解析 manifest.json 失败: %w", err)
	}
	if err := validateManifestHeader(manifest); err != nil {
		return nil, err
	}
	bundle := &Bundle{
		Manifest: manifest,
		Tables:   make(map[string][]Row, len(importOrder)),
	}
	for _, table := range importOrder {
		entry, exists := manifest.Tables[table]
		if !exists {
			return nil, fmt.Errorf("manifest 缺少表 %s", table)
		}
		rows, err := loadTableRows(srcDir, tableSchemas[table], entry)
		if err != nil {
			return nil, err
		}
		bundle.Tables[table] = rows
	}
	if err := validateCrossTable(bundle); err != nil {
		return nil, err
	}
	return bundle, nil
}

func validateManifestHeader(manifest Manifest) error {
	if manifest.SchemaVersion != ManifestSchemaVersion {
		return fmt.Errorf("manifest schemaVersion 必须为 %d", ManifestSchemaVersion)
	}
	if strings.TrimSpace(manifest.Source) == "" {
		return errors.New("manifest source 不能为空")
	}
	if strings.TrimSpace(manifest.ExportedAt) == "" {
		return errors.New("manifest exportedAt 不能为空")
	}
	if len(manifest.Tables) != len(importOrder) {
		return fmt.Errorf("manifest 必须声明且仅声明 %d 张表", len(importOrder))
	}
	for table := range manifest.Tables {
		if _, known := tableSchemas[table]; !known {
			return fmt.Errorf("manifest 包含未知表 %s", table)
		}
	}
	for _, table := range importOrder {
		entry, exists := manifest.Tables[table]
		if !exists {
			return fmt.Errorf("manifest 缺少表 %s", table)
		}
		if entry.Rows < 0 || entry.Bytes < 0 {
			return fmt.Errorf("manifest 表 %s 的 rows/bytes 必须为非负整数", table)
		}
		decoded, err := hex.DecodeString(entry.SHA256)
		if err != nil || len(decoded) != sha256.Size {
			return fmt.Errorf("manifest 表 %s 的 sha256 无效", table)
		}
	}
	return nil
}

func loadTableRows(srcDir string, tableSchema TableSchema, entry ManifestTable) ([]Row, error) {
	schema := tableSchema.Name
	filePath := filepath.Join(srcDir, TablesDirectoryName, schema+".ndjson")
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("读取表 %s 数据失败: %w", schema, err)
	}
	if int64(len(raw)) != entry.Bytes {
		return nil, fmt.Errorf("表 %s 文件字节数不匹配: manifest=%d actual=%d", schema, entry.Bytes, len(raw))
	}
	rows := make([]Row, 0)
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			return nil, fmt.Errorf("表 %s 第 %d 行为空行", schema, lineNumber)
		}
		row, err := parseAndNormalizeRow(tableSchema, line)
		if err != nil {
			return nil, fmt.Errorf("表 %s 第 %d 行无效: %w", schema, lineNumber, err)
		}
		rows = append(rows, row)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取表 %s NDJSON 失败: %w", schema, err)
	}
	if int64(len(rows)) != entry.Rows {
		return nil, fmt.Errorf("表 %s 行数不匹配: manifest=%d actual=%d", schema, entry.Rows, len(rows))
	}
	checksum, err := ChecksumRows(tableSchema, rows)
	if err != nil {
		return nil, fmt.Errorf("计算表 %s 校验和失败: %w", schema, err)
	}
	if !strings.EqualFold(checksum, entry.SHA256) {
		return nil, fmt.Errorf("表 %s 校验和不匹配: manifest=%s actual=%s", schema, entry.SHA256, checksum)
	}
	return rows, nil
}

func parseAndNormalizeRow(schema TableSchema, line string) (Row, error) {
	decoder := json.NewDecoder(strings.NewReader(line))
	decoder.UseNumber()
	var raw any
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("JSON 解析失败: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, errors.New("行包含多余 JSON 内容")
	}
	object, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New("行必须为 JSON 对象")
	}
	known := make(map[string]ColumnSchema, len(schema.Columns))
	for _, column := range schema.Columns {
		known[column.Name] = column
	}
	for key := range object {
		if _, exists := known[key]; !exists {
			return nil, fmt.Errorf("包含未知字段 %s", key)
		}
	}
	row := make(Row, len(schema.Columns))
	for _, column := range schema.Columns {
		value, exists := object[column.Name]
		if !exists {
			if column.Nullable {
				row[column.Name] = nil
				continue
			}
			return nil, fmt.Errorf("缺少必填字段 %s", column.Name)
		}
		if value == nil {
			if !column.Nullable {
				return nil, fmt.Errorf("字段 %s 不能为 null", column.Name)
			}
			row[column.Name] = nil
			continue
		}
		normalized, err := normalizeColumnValue(column, value)
		if err != nil {
			return nil, fmt.Errorf("字段 %s: %w", column.Name, err)
		}
		row[column.Name] = normalized
	}
	return row, nil
}

func normalizeColumnValue(column ColumnSchema, value any) (any, error) {
	switch column.Kind {
	case kindInteger:
		number, ok := value.(json.Number)
		if !ok {
			return nil, errors.New("必须为整数")
		}
		parsed, err := number.Int64()
		if err != nil {
			return nil, errors.New("必须为整数")
		}
		if column.IsID {
			if parsed < 1 || parsed > math.MaxInt32 {
				return nil, fmt.Errorf("ID 必须落在 1..%d", math.MaxInt32)
			}
		} else if parsed < math.MinInt32 || parsed > math.MaxInt32 {
			return nil, errors.New("整数超出 int32 范围")
		}
		return parsed, nil
	case kindBoolean:
		boolean, ok := value.(bool)
		if !ok {
			return nil, errors.New("必须为布尔值")
		}
		return boolean, nil
	case kindString:
		text, ok := value.(string)
		if !ok {
			return nil, errors.New("必须为字符串")
		}
		if column.MaxLength > 0 && utf8.RuneCountInString(text) > column.MaxLength {
			return nil, fmt.Errorf("长度超过 %d", column.MaxLength)
		}
		return text, nil
	case kindTimestamp:
		text, ok := value.(string)
		if !ok {
			return nil, errors.New("时间戳必须为字符串")
		}
		return normalizeTimestamp(text)
	case kindJSONB:
		normalized, err := normalizeJSONValue(value)
		if err != nil {
			return nil, err
		}
		return normalized, nil
	default:
		return nil, errors.New("未知字段类型")
	}
}

func normalizeTimestamp(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999-0700",
		"2006-01-02 15:04:05.999999999-07",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02",
	}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, trimmed)
		if err == nil {
			return formatTimestamp(parsed), nil
		}
	}
	return "", fmt.Errorf("无法解析时间戳 %q", value)
}

func formatTimestamp(value time.Time) string {
	return value.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
}

func normalizeJSONValue(value any) (any, error) {
	switch typed := value.(type) {
	case nil, bool, string:
		return typed, nil
	case json.Number:
		if integer, err := typed.Int64(); err == nil {
			return integer, nil
		}
		number, err := typed.Float64()
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, errors.New("JSON 数字无效")
		}
		return number, nil
	case int64:
		return typed, nil
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return nil, errors.New("JSON 数字无效")
		}
		return typed, nil
	case []any:
		result := make([]any, 0, len(typed))
		for _, item := range typed {
			normalized, err := normalizeJSONValue(item)
			if err != nil {
				return nil, err
			}
			result = append(result, normalized)
		}
		return result, nil
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, item := range typed {
			normalized, err := normalizeJSONValue(item)
			if err != nil {
				return nil, err
			}
			result[key] = normalized
		}
		return result, nil
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return nil, errors.New("JSON 值无法序列化")
		}
		decoder := json.NewDecoder(bytes.NewReader(encoded))
		decoder.UseNumber()
		var decoded any
		if err := decoder.Decode(&decoded); err != nil {
			return nil, errors.New("JSON 值无法解析")
		}
		return normalizeJSONValue(decoded)
	}
}

func canonicalJSON(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), nil
}

// ChecksumRows 按表稳定排序键升序排序后计算 SHA-256。
// 规范化规则固定为：对象键按字典序、关闭 HTML 转义、时间戳统一 UTC 截断到微秒的
// RFC3339Nano、jsonb 数字统一为 int64 或 float64；每行规范化 JSON 后附加换行符写入哈希。
func ChecksumRows(schema TableSchema, rows []Row) (string, error) {
	sorted := append([]Row(nil), rows...)
	sort.SliceStable(sorted, func(left, right int) bool {
		for _, key := range schema.SortColumns {
			comparison := compareRowValue(sorted[left][key], sorted[right][key])
			if comparison != 0 {
				return comparison < 0
			}
		}
		return false
	})
	hash := sha256.New()
	for _, row := range sorted {
		canonical, err := canonicalJSON(map[string]any(row))
		if err != nil {
			return "", err
		}
		_, _ = hash.Write(canonical)
		_, _ = hash.Write([]byte("\n"))
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func compareRowValue(left, right any) int {
	switch leftTyped := left.(type) {
	case int64:
		rightTyped, _ := right.(int64)
		if leftTyped < rightTyped {
			return -1
		}
		if leftTyped > rightTyped {
			return 1
		}
		return 0
	case string:
		rightTyped, _ := right.(string)
		return strings.Compare(leftTyped, rightTyped)
	default:
		leftText := fmt.Sprint(left)
		rightText := fmt.Sprint(right)
		return strings.Compare(leftText, rightText)
	}
}

func validateCrossTable(bundle *Bundle) error {
	ids := make(map[string]map[int64]struct{}, len(importOrder))
	for _, table := range importOrder {
		schema := tableSchemas[table]
		rows := bundle.Tables[table]
		if schema.HasEntityID {
			ids[table] = make(map[int64]struct{}, len(rows))
			for index, row := range rows {
				id, _ := row["id"].(int64)
				if _, duplicate := ids[table][id]; duplicate {
					return fmt.Errorf("表 %s 第 %d 行主键重复: %d", table, index+1, id)
				}
				ids[table][id] = struct{}{}
			}
		}
		for _, uniqueColumns := range schema.UniqueColumns {
			seen := make(map[string]struct{}, len(rows))
			for index, row := range rows {
				key, skip := uniqueKey(row, uniqueColumns)
				if skip {
					continue
				}
				if _, duplicate := seen[key]; duplicate {
					return fmt.Errorf("表 %s 第 %d 行唯一约束冲突: %v", table, index+1, uniqueColumns)
				}
				seen[key] = struct{}{}
			}
		}
	}
	for _, table := range importOrder {
		schema := tableSchemas[table]
		for index, row := range bundle.Tables[table] {
			for _, foreignKey := range schema.ForeignKeys {
				value := row[foreignKey.Column]
				if value == nil {
					if !foreignKey.Nullable {
						return fmt.Errorf("表 %s 第 %d 行缺少外键 %s", table, index+1, foreignKey.Column)
					}
					continue
				}
				id, _ := value.(int64)
				referenced := ids[foreignKey.RefTable]
				if _, exists := referenced[id]; !exists {
					return fmt.Errorf(
						"表 %s 第 %d 行外键 %s=%d 在表 %s 中不存在",
						table,
						index+1,
						foreignKey.Column,
						id,
						foreignKey.RefTable,
					)
				}
			}
		}
	}
	return nil
}

func uniqueKey(row Row, columns []string) (string, bool) {
	parts := make([]string, 0, len(columns))
	for _, column := range columns {
		value := row[column]
		if value == nil {
			return "", true
		}
		parts = append(parts, fmt.Sprintf("%T:%v", value, value))
	}
	return strings.Join(parts, "|"), false
}
