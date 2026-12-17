package importdjango

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TableReport struct {
	Table  string
	Rows   int64
	SHA256 string
}

type Report struct {
	DryRun bool
	Tables []TableReport
}

func (r Report) String() string {
	var builder strings.Builder
	for _, table := range r.Tables {
		fmt.Fprintf(&builder, "%s: rows=%d sha256=%s\n", table.Table, table.Rows, table.SHA256)
	}
	if r.DryRun {
		builder.WriteString("import-django dry-run passed\n")
	} else {
		builder.WriteString("import-django complete\n")
	}
	return builder.String()
}

// Run 预检 bundle，并在单个 PostgreSQL 事务内完成导入、目标库复核与序列重置。
func Run(ctx context.Context, databaseURL, srcDir string, dryRun bool) (Report, error) {
	bundle, err := LoadBundle(srcDir)
	if err != nil {
		return Report{}, err
	}
	report := Report{DryRun: dryRun, Tables: make([]TableReport, 0, len(importOrder))}
	for _, table := range importOrder {
		entry := bundle.Manifest.Tables[table]
		report.Tables = append(report.Tables, TableReport{
			Table:  table,
			Rows:   entry.Rows,
			SHA256: entry.SHA256,
		})
	}
	if dryRun {
		return report, nil
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return Report{}, fmt.Errorf("创建数据库连接池失败: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return Report{}, fmt.Errorf("连接 PostgreSQL 失败: %w", err)
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Report{}, fmt.Errorf("开启导入事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, table := range importOrder {
		if err := importTable(ctx, tx, tableSchemas[table], bundle.Tables[table]); err != nil {
			return Report{}, fmt.Errorf("导入表 %s 失败: %w", table, err)
		}
	}
	for _, table := range importOrder {
		schema := tableSchemas[table]
		targetRows, err := scanTargetRows(ctx, tx, schema)
		if err != nil {
			return Report{}, fmt.Errorf("复核表 %s 失败: %w", table, err)
		}
		expected := bundle.Manifest.Tables[table]
		if int64(len(targetRows)) != expected.Rows {
			return Report{}, fmt.Errorf(
				"目标库表 %s 行数不一致: bundle=%d target=%d",
				table,
				expected.Rows,
				len(targetRows),
			)
		}
		checksum, err := ChecksumRows(schema, targetRows)
		if err != nil {
			return Report{}, fmt.Errorf("复核表 %s 校验和失败: %w", table, err)
		}
		if !strings.EqualFold(checksum, expected.SHA256) {
			return Report{}, fmt.Errorf(
				"目标库表 %s 校验和不一致: bundle=%s target=%s",
				table,
				expected.SHA256,
				checksum,
			)
		}
	}
	for _, table := range importOrder {
		schema := tableSchemas[table]
		if !schema.HasEntityID {
			continue
		}
		if err := resetIdentitySequence(ctx, tx, table); err != nil {
			return Report{}, fmt.Errorf("重置表 %s 自增序列失败: %w", table, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Report{}, fmt.Errorf("提交导入事务失败: %w", err)
	}
	return report, nil
}

func importTable(ctx context.Context, tx pgx.Tx, schema TableSchema, rows []Row) error {
	if schema.IsRelation {
		return importRelationRows(ctx, tx, schema, rows)
	}
	if schema.ParentColumn != "" {
		return importTreeRows(ctx, tx, schema, rows)
	}
	return importEntityRows(ctx, tx, schema, rows)
}

func importEntityRows(ctx context.Context, tx pgx.Tx, schema TableSchema, rows []Row) error {
	statement := buildUpsertSQL(schema)
	for _, row := range rows {
		arguments, err := buildRowArguments(schema, row, "")
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, statement, arguments...); err != nil {
			return err
		}
	}
	return nil
}

func importTreeRows(ctx context.Context, tx pgx.Tx, schema TableSchema, rows []Row) error {
	statement := buildUpsertSQL(schema)
	for _, row := range rows {
		arguments, err := buildRowArguments(schema, row, schema.ParentColumn)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, statement, arguments...); err != nil {
			return err
		}
	}
	updateSQL := fmt.Sprintf(
		"UPDATE %s SET %s = $1 WHERE \"id\" = $2",
		quoteIdentifier(schema.Name),
		quoteIdentifier(schema.ParentColumn),
	)
	for _, row := range rows {
		parentID := row[schema.ParentColumn]
		if parentID == nil {
			continue
		}
		if _, err := tx.Exec(ctx, updateSQL, parentID, row["id"]); err != nil {
			return err
		}
	}
	return nil
}

func importRelationRows(ctx context.Context, tx pgx.Tx, schema TableSchema, rows []Row) error {
	statement := buildRelationInsertSQL(schema)
	for _, row := range rows {
		arguments := make([]any, 0, len(schema.Columns))
		for _, column := range schema.Columns {
			value, err := dbValue(column, row[column.Name])
			if err != nil {
				return err
			}
			arguments = append(arguments, value)
		}
		if _, err := tx.Exec(ctx, statement, arguments...); err != nil {
			return err
		}
	}
	return nil
}

func buildUpsertSQL(schema TableSchema) string {
	columns := make([]string, 0, len(schema.Columns))
	placeholders := make([]string, 0, len(schema.Columns))
	updates := make([]string, 0, len(schema.Columns)-1)
	for index, column := range schema.Columns {
		columns = append(columns, quoteIdentifier(column.Name))
		placeholder := fmt.Sprintf("$%d", index+1)
		if column.Kind == kindJSONB {
			placeholder += "::jsonb"
		}
		placeholders = append(placeholders, placeholder)
		if column.Name == "id" {
			continue
		}
		updates = append(updates, fmt.Sprintf(
			"%s = EXCLUDED.%s",
			quoteIdentifier(column.Name),
			quoteIdentifier(column.Name),
		))
	}
	return fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (\"id\") DO UPDATE SET %s",
		quoteIdentifier(schema.Name),
		strings.Join(columns, ", "),
		strings.Join(placeholders, ", "),
		strings.Join(updates, ", "),
	)
}

func buildRelationInsertSQL(schema TableSchema) string {
	columns := make([]string, 0, len(schema.Columns))
	placeholders := make([]string, 0, len(schema.Columns))
	conflictColumns := make([]string, 0, len(schema.Columns))
	for index, column := range schema.Columns {
		quoted := quoteIdentifier(column.Name)
		columns = append(columns, quoted)
		conflictColumns = append(conflictColumns, quoted)
		placeholders = append(placeholders, fmt.Sprintf("$%d", index+1))
	}
	return fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (%s) DO NOTHING",
		quoteIdentifier(schema.Name),
		strings.Join(columns, ", "),
		strings.Join(placeholders, ", "),
		strings.Join(conflictColumns, ", "),
	)
}

func buildRowArguments(schema TableSchema, row Row, forceNullColumn string) ([]any, error) {
	arguments := make([]any, 0, len(schema.Columns))
	for _, column := range schema.Columns {
		if forceNullColumn != "" && column.Name == forceNullColumn {
			arguments = append(arguments, nil)
			continue
		}
		value, err := dbValue(column, row[column.Name])
		if err != nil {
			return nil, err
		}
		arguments = append(arguments, value)
	}
	return arguments, nil
}

func dbValue(column ColumnSchema, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	switch column.Kind {
	case kindInteger:
		parsed, ok := value.(int64)
		if !ok {
			return nil, fmt.Errorf("字段 %s 必须为 int64", column.Name)
		}
		return parsed, nil
	case kindBoolean:
		parsed, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("字段 %s 必须为布尔值", column.Name)
		}
		return parsed, nil
	case kindString:
		parsed, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("字段 %s 必须为字符串", column.Name)
		}
		return parsed, nil
	case kindTimestamp:
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("字段 %s 必须为时间戳", column.Name)
		}
		parsed, err := time.Parse(time.RFC3339Nano, text)
		if err != nil {
			return nil, fmt.Errorf("字段 %s 时间戳无效: %w", column.Name, err)
		}
		return parsed, nil
	case kindJSONB:
		canonical, err := canonicalJSON(value)
		if err != nil {
			return nil, fmt.Errorf("字段 %s JSON 无效: %w", column.Name, err)
		}
		return string(canonical), nil
	default:
		return nil, fmt.Errorf("字段 %s 类型未知", column.Name)
	}
}

func scanTargetRows(ctx context.Context, tx pgx.Tx, schema TableSchema) ([]Row, error) {
	columns := make([]string, 0, len(schema.Columns))
	for _, column := range schema.Columns {
		columns = append(columns, quoteIdentifier(column.Name))
	}
	query := fmt.Sprintf(
		"SELECT %s FROM %s",
		strings.Join(columns, ", "),
		quoteIdentifier(schema.Name),
	)
	rows, err := tx.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Row, 0)
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return nil, err
		}
		if len(values) != len(schema.Columns) {
			return nil, errors.New("目标行字段数量与 schema 不一致")
		}
		row := make(Row, len(schema.Columns))
		for index, column := range schema.Columns {
			normalized, err := normalizeDBValue(column, values[index])
			if err != nil {
				return nil, fmt.Errorf("字段 %s: %w", column.Name, err)
			}
			row[column.Name] = normalized
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func normalizeDBValue(column ColumnSchema, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	switch column.Kind {
	case kindInteger:
		switch typed := value.(type) {
		case int16:
			return int64(typed), nil
		case int32:
			return int64(typed), nil
		case int64:
			return typed, nil
		case int:
			return int64(typed), nil
		default:
			return nil, fmt.Errorf("数据库整数值类型异常 %T", value)
		}
	case kindBoolean:
		boolean, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("数据库布尔值类型异常 %T", value)
		}
		return boolean, nil
	case kindString:
		switch typed := value.(type) {
		case string:
			return typed, nil
		case []byte:
			return string(typed), nil
		default:
			return nil, fmt.Errorf("数据库字符串类型异常 %T", value)
		}
	case kindTimestamp:
		switch typed := value.(type) {
		case time.Time:
			return formatTimestamp(typed), nil
		case pgtype.Timestamptz:
			if !typed.Valid {
				return nil, nil
			}
			return formatTimestamp(typed.Time), nil
		case string:
			return normalizeTimestamp(typed)
		default:
			return nil, fmt.Errorf("数据库时间戳类型异常 %T", value)
		}
	case kindJSONB:
		switch typed := value.(type) {
		case []byte:
			decoder := json.NewDecoder(bytes.NewReader(typed))
			decoder.UseNumber()
			var decoded any
			if err := decoder.Decode(&decoded); err != nil {
				return nil, fmt.Errorf("数据库 JSONB 无法解析: %w", err)
			}
			return normalizeJSONValue(decoded)
		case string:
			decoder := json.NewDecoder(strings.NewReader(typed))
			decoder.UseNumber()
			var decoded any
			if err := decoder.Decode(&decoded); err != nil {
				return nil, fmt.Errorf("数据库 JSONB 无法解析: %w", err)
			}
			return normalizeJSONValue(decoded)
		default:
			return normalizeJSONValue(typed)
		}
	default:
		return nil, errors.New("未知字段类型")
	}
}

func resetIdentitySequence(ctx context.Context, tx pgx.Tx, table string) error {
	query := fmt.Sprintf("SELECT COALESCE(MAX(\"id\"), 0) FROM %s", quoteIdentifier(table))
	var maxID int64
	if err := tx.QueryRow(ctx, query).Scan(&maxID); err != nil {
		return err
	}
	var setValue int64
	if maxID > 0 {
		err := tx.QueryRow(
			ctx,
			"SELECT setval(pg_get_serial_sequence($1, 'id')::regclass, $2, true)",
			table,
			maxID,
		).Scan(&setValue)
		return err
	}
	err := tx.QueryRow(
		ctx,
		"SELECT setval(pg_get_serial_sequence($1, 'id')::regclass, 1, false)",
		table,
	).Scan(&setValue)
	return err
}

func quoteIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}
