package system

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/xuri/excelize/v2"
)

const (
	xlsxContentType        = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	csvContentType         = "text/csv;charset=utf-8"
	importQueryBatchSize   = 500
	maxImportDataRows      = 500
	importTemplateFileName = "用户导入模板.xlsx"
	exportFileName         = "用户导出.csv"
)

type EncodedFile struct {
	Filename    string `json:"filename"`
	Content     string `json:"content"`
	ContentType string `json:"contentType"`
}

type UserImportResult struct {
	ValidCount   int      `json:"validCount"`
	SkippedCount int      `json:"skippedCount"`
	InvalidCount int      `json:"invalidCount"`
	MessageList  []string `json:"messageList"`
}

type importColumns struct {
	username int
	name     int
	email    int
	mobile   int
	gender   int
	dept     int
	role     int
}

type importSourceRow struct {
	rowIndex int
	cells    []string
}

type importParsedRow struct {
	rowIndex    int
	username    string
	name        string
	email       *string
	mobile      *string
	gender      int32
	deptID      *int32
	roleIDs     []int32
	effectiveID []int32
}

func encodedFile(filename string, content []byte, contentType string) EncodedFile {
	return EncodedFile{
		Filename:    filename,
		Content:     base64.StdEncoding.EncodeToString(content),
		ContentType: contentType,
	}
}

// BuildUserImportTemplate 生成用户导入 xlsx 模板并 Base64 编码。
func BuildUserImportTemplate() (EncodedFile, error) {
	workbook := excelize.NewFile()
	defer func() { _ = workbook.Close() }()
	sheet := "用户导入模板"
	if err := workbook.SetSheetName("Sheet1", sheet); err != nil {
		return EncodedFile{}, err
	}
	headers := []any{"用户名*", "姓名", "邮箱", "手机号", "性别", "部门ID", "角色ID(多个用逗号分隔)"}
	example := []any{"zhangsan", "张三", "zhangsan@example.com", "13800138000", "1", "1", "1,2"}
	if err := workbook.SetSheetRow(sheet, "A1", &headers); err != nil {
		return EncodedFile{}, err
	}
	if err := workbook.SetSheetRow(sheet, "A2", &example); err != nil {
		return EncodedFile{}, err
	}
	widths := map[string]float64{"A": 15, "B": 15, "C": 25, "D": 15, "E": 10, "F": 10, "G": 25}
	for column, width := range widths {
		if err := workbook.SetColWidth(sheet, column, column, width); err != nil {
			return EncodedFile{}, err
		}
	}
	buffer, err := workbook.WriteToBuffer()
	if err != nil {
		return EncodedFile{}, err
	}
	return encodedFile(importTemplateFileName, buffer.Bytes(), xlsxContentType), nil
}

func rowCell(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}
	return row[index]
}

func rowIsEmpty(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func sanitizeCSVCell(value string) string {
	if value == "" {
		return value
	}
	stripped := strings.TrimLeft(value, " \t\r\n")
	if strings.ContainsRune("=+-@\t\r", rune(value[0])) ||
		(stripped != "" && strings.ContainsRune("=+-@", rune(stripped[0]))) {
		return "'" + value
	}
	return value
}

func parseImportColumns(headers []string) (importColumns, error) {
	if len(headers) == 0 || strings.TrimSpace(headers[0]) == "" {
		return importColumns{}, validationError("Excel 文件格式错误，缺少表头")
	}
	indexByHeader := make(map[string]int, len(headers))
	for index, header := range headers {
		indexByHeader[strings.TrimSpace(header)] = index
	}
	usernameIndex, ok := indexByHeader["用户名*"]
	if !ok {
		return importColumns{}, validationError("Excel 文件缺少必要字段: 用户名*")
	}
	find := func(name string) int {
		if index, exists := indexByHeader[name]; exists {
			return index
		}
		return -1
	}
	return importColumns{
		username: usernameIndex,
		name:     find("姓名"),
		email:    find("邮箱"),
		mobile:   find("手机号"),
		gender:   find("性别"),
		dept:     find("部门ID"),
		role:     find("角色ID(多个用逗号分隔)"),
	}, nil
}

func parseImportWorkbook(content []byte) (importColumns, []importSourceRow, error) {
	workbook, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		return importColumns{}, nil, validationError("Excel 文件解析失败: " + err.Error())
	}
	defer func() { _ = workbook.Close() }()
	sheets := workbook.GetSheetList()
	if len(sheets) == 0 {
		return importColumns{}, nil, validationError("Excel 文件格式错误，缺少表头")
	}
	rows, err := workbook.GetRows(sheets[0])
	if err != nil {
		return importColumns{}, nil, validationError("Excel 文件解析失败: " + err.Error())
	}
	if len(rows) == 0 {
		return importColumns{}, nil, validationError("Excel 文件格式错误，缺少表头")
	}
	columns, err := parseImportColumns(rows[0])
	if err != nil {
		return importColumns{}, nil, err
	}
	dataRows := make([]importSourceRow, 0)
	for index, row := range rows[1:] {
		if rowIsEmpty(row) {
			continue
		}
		dataRows = append(dataRows, importSourceRow{rowIndex: index + 2, cells: row})
		if len(dataRows) > maxImportDataRows {
			return importColumns{}, nil, validationError("导入数据行数不能超过 500 行")
		}
	}
	return columns, dataRows, nil
}

func sortedStringKeys(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for key := range values {
		result = append(result, key)
	}
	sort.Strings(result)
	return result
}

func sortedInt32Keys(values map[int32]struct{}) []int32 {
	result := make([]int32, 0, len(values))
	for key := range values {
		result = append(result, key)
	}
	sort.Slice(result, func(left, right int) bool { return result[left] < result[right] })
	return result
}

func stringBatches(values []string) [][]string {
	batches := make([][]string, 0)
	for start := 0; start < len(values); start += importQueryBatchSize {
		end := start + importQueryBatchSize
		if end > len(values) {
			end = len(values)
		}
		batches = append(batches, values[start:end])
	}
	return batches
}

func int32Batches(values []int32) [][]int32 {
	batches := make([][]int32, 0)
	for start := 0; start < len(values); start += importQueryBatchSize {
		end := start + importQueryBatchSize
		if end > len(values) {
			end = len(values)
		}
		batches = append(batches, values[start:end])
	}
	return batches
}

func collectImportKeys(
	rows []importSourceRow,
	columns importColumns,
	defaultDeptID *int32,
) (usernames map[string]struct{}, mobiles map[string]struct{}, departments map[int32]struct{}, roles map[int32]struct{}) {
	usernames = make(map[string]struct{})
	mobiles = make(map[string]struct{})
	departments = make(map[int32]struct{})
	roles = make(map[int32]struct{})
	if defaultDeptID != nil {
		departments[*defaultDeptID] = struct{}{}
	}
	for _, row := range rows {
		if username := strings.TrimSpace(rowCell(row.cells, columns.username)); username != "" {
			usernames[username] = struct{}{}
		}
		if mobile := strings.TrimSpace(rowCell(row.cells, columns.mobile)); mobile != "" {
			mobiles[mobile] = struct{}{}
		}
		if columns.dept >= 0 {
			raw := strings.TrimSpace(rowCell(row.cells, columns.dept))
			if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil &&
				parsed >= math.MinInt32 && parsed <= math.MaxInt32 {
				departments[int32(parsed)] = struct{}{}
			}
		}
		if columns.role >= 0 {
			raw := strings.TrimSpace(rowCell(row.cells, columns.role))
			for _, part := range strings.Split(raw, ",") {
				trimmed := strings.TrimSpace(part)
				if trimmed == "" {
					continue
				}
				if parsed, err := strconv.ParseInt(trimmed, 10, 64); err == nil &&
					parsed >= math.MinInt32 && parsed <= math.MaxInt32 {
					roles[int32(parsed)] = struct{}{}
				}
			}
		}
	}
	return usernames, mobiles, departments, roles
}

func parseImportGender(raw string) int32 {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0
	}
	parsed, err := strconv.Atoi(trimmed)
	if err != nil || (parsed != 0 && parsed != 1 && parsed != 2) {
		return 0
	}
	return int32(parsed)
}

func parseImportRoleIDs(
	rowIndex int,
	row []string,
	column int,
	activeRoles map[int32]struct{},
	messages *[]string,
) ([]int32, bool) {
	if column < 0 {
		return []int32{}, true
	}
	raw := strings.TrimSpace(rowCell(row, column))
	if raw == "" {
		return []int32{}, true
	}
	result := make([]int32, 0)
	seen := make(map[int32]struct{})
	for _, part := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		parsed, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil || parsed < math.MinInt32 || parsed > math.MaxInt32 {
			*messages = append(*messages, fmt.Sprintf("第%d行: 角色ID格式错误", rowIndex))
			return nil, false
		}
		id := int32(parsed)
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	invalid := make([]int32, 0)
	for _, id := range result {
		if _, exists := activeRoles[id]; !exists {
			invalid = append(invalid, id)
		}
	}
	if len(invalid) > 0 {
		*messages = append(*messages, fmt.Sprintf("第%d行: 角色ID %v 不存在或已禁用", rowIndex, invalid))
		return nil, false
	}
	return result, true
}

func parseImportDeptID(
	rowIndex int,
	column int,
	row []string,
	defaultDeptID *int32,
	departments map[int32]struct{},
	messages *[]string,
) *int32 {
	if column < 0 {
		return defaultDeptID
	}
	raw := strings.TrimSpace(rowCell(row, column))
	if raw == "" {
		return defaultDeptID
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || parsed < math.MinInt32 || parsed > math.MaxInt32 {
		*messages = append(*messages, fmt.Sprintf("第%d行: 部门ID格式错误，使用默认部门", rowIndex))
		return defaultDeptID
	}
	deptID := int32(parsed)
	if _, exists := departments[deptID]; !exists {
		*messages = append(*messages, fmt.Sprintf("第%d行: 部门ID '%d' 不存在，使用默认部门", rowIndex, deptID))
		return defaultDeptID
	}
	return &deptID
}

func optionalTrimmed(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func isUserUniqueViolation(err error) (string, bool) {
	var pgError *pgconn.PgError
	if !errors.As(err, &pgError) || pgError.Code != "23505" {
		return "", false
	}
	switch pgError.ConstraintName {
	case "system_users_username_key":
		return "username", true
	case "system_users_mobile_key":
		return "mobile", true
	}
	detail := strings.ToLower(pgError.Detail)
	if strings.Contains(detail, "(username)") {
		return "username", true
	}
	if strings.Contains(detail, "(mobile)") {
		return "mobile", true
	}
	return "", false
}

func (s *Service) ImportUsers(
	ctx context.Context,
	actor *auth.Principal,
	content []byte,
	defaultDeptID *int32,
) (UserImportResult, error) {
	columns, sourceRows, err := parseImportWorkbook(content)
	if err != nil {
		return UserImportResult{}, err
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return UserImportResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	boundary, err := s.loadBoundary(ctx, tx, actor, "system:users:import")
	if err != nil {
		return UserImportResult{}, err
	}
	effective := effectiveActor(actor, boundary)
	queries := sqlcgen.New(tx)
	var defaultRoleID *int32
	defaultRole, defaultRoleErr := queries.GetDefaultActiveRoleForUpdate(ctx)
	if defaultRoleErr == nil {
		id := defaultRole.ID
		defaultRoleID = &id
	} else if !errors.Is(defaultRoleErr, pgx.ErrNoRows) {
		return UserImportResult{}, defaultRoleErr
	}
	keyUsernames, keyMobiles, keyDepartments, keyRoles := collectImportKeys(sourceRows, columns, defaultDeptID)
	existingUsernames := make(map[string]struct{})
	for _, batch := range stringBatches(sortedStringKeys(keyUsernames)) {
		values, queryErr := queries.ListExistingUsernames(ctx, batch)
		if queryErr != nil {
			return UserImportResult{}, queryErr
		}
		for _, value := range values {
			existingUsernames[value] = struct{}{}
		}
	}
	existingMobiles := make(map[string]struct{})
	for _, batch := range stringBatches(sortedStringKeys(keyMobiles)) {
		values, queryErr := queries.ListExistingMobiles(ctx, batch)
		if queryErr != nil {
			return UserImportResult{}, queryErr
		}
		for _, value := range values {
			existingMobiles[value] = struct{}{}
		}
	}
	existingDepartments := make(map[int32]struct{})
	for _, batch := range int32Batches(sortedInt32Keys(keyDepartments)) {
		values, queryErr := queries.ListExistingDepartmentIDs(ctx, batch)
		if queryErr != nil {
			return UserImportResult{}, queryErr
		}
		for _, value := range values {
			existingDepartments[value] = struct{}{}
		}
	}
	activeRoles := make(map[int32]struct{})
	for _, batch := range int32Batches(sortedInt32Keys(keyRoles)) {
		values, queryErr := queries.ListActiveRoleIDsByIDs(ctx, batch)
		if queryErr != nil {
			return UserImportResult{}, queryErr
		}
		for _, value := range values {
			activeRoles[value] = struct{}{}
		}
	}
	canWriteSensitive, err := s.canWriteSensitiveFields(ctx, tx, effective)
	if err != nil {
		return UserImportResult{}, err
	}
	visibleDepartments, unrestricted, err := s.scopes.WithDBTX(tx).VisibleDepartmentIDs(
		ctx,
		actorID(effective),
		effective != nil && effective.IsSuperuser,
	)
	if err != nil {
		return UserImportResult{}, err
	}
	messages := make([]string, 0)
	rowsToCreate := make([]importParsedRow, 0)
	skippedCount := 0
	invalidCount := 0
	for _, source := range sourceRows {
		username := strings.TrimSpace(rowCell(source.cells, columns.username))
		mobileText := strings.TrimSpace(rowCell(source.cells, columns.mobile))
		duplicateBeforeParse := false
		if username != "" {
			_, usernameExists := existingUsernames[username]
			_, mobileExists := existingMobiles[mobileText]
			duplicateBeforeParse = usernameExists || (mobileText != "" && mobileExists)
		}
		parsed, ok := s.parseImportSourceRow(
			source,
			columns,
			defaultDeptID,
			existingUsernames,
			existingMobiles,
			existingDepartments,
			activeRoles,
			defaultRoleID,
			canWriteSensitive,
			visibleDepartments,
			unrestricted,
			&messages,
		)
		if ok && boundary != nil {
			if boundaryErr := boundary.CheckUserCreate(ctx, parsed.deptID, parsed.effectiveID); boundaryErr != nil {
				var apiError *httpapi.APIError
				if errors.As(boundaryErr, &apiError) {
					messages = append(messages, fmt.Sprintf("第%d行: %s", source.rowIndex, apiError.Message))
					ok = false
					parsed = importParsedRow{}
				} else {
					return UserImportResult{}, boundaryErr
				}
			}
		}
		if !ok {
			if duplicateBeforeParse {
				skippedCount++
			} else {
				invalidCount++
			}
			continue
		}
		existingUsernames[parsed.username] = struct{}{}
		if parsed.mobile != nil && *parsed.mobile != "" {
			existingMobiles[*parsed.mobile] = struct{}{}
		}
		rowsToCreate = append(rowsToCreate, parsed)
	}
	validCount := 0
	if len(rowsToCreate) > 0 {
		defaultPassword := s.config.DefaultPassword
		if err := auth.ValidateNewPassword(
			defaultPassword,
			s.config.PasswordMinLength,
			s.config.PasswordMaxLength,
		); err != nil {
			return UserImportResult{}, validationError(err.Error())
		}
		passwordHash, err := auth.HashPassword(defaultPassword)
		if err != nil {
			return UserImportResult{}, err
		}
		for _, row := range rowsToCreate {
			savepoint, beginErr := tx.Begin(ctx)
			if beginErr != nil {
				return UserImportResult{}, beginErr
			}
			rowQueries := sqlcgen.New(savepoint)
			pinyin, initials := BuildUserPinyin(row.name)
			inserted, insertErr := rowQueries.InsertSystemUser(ctx, sqlcgen.InsertSystemUserParams{
				Username:           row.username,
				Password:           passwordHash,
				Name:               row.name,
				NamePinyin:         pinyin,
				NamePinyinInitials: initials,
				Email:              row.email,
				Mobile:             row.mobile,
				Avatar:             "avatar/default.png",
				Gender:             row.gender,
				IsActive:           1,
				DeptID:             row.deptID,
			})
			if insertErr != nil {
				_ = savepoint.Rollback(ctx)
				if field, unique := isUserUniqueViolation(insertErr); unique {
					value := row.username
					if field == "mobile" && row.mobile != nil {
						value = *row.mobile
					}
					label := "用户名"
					if field == "mobile" {
						label = "手机号"
					}
					messages = append(
						messages,
						fmt.Sprintf("第%d行: %s '%s' 已存在，已跳过", row.rowIndex, label, value),
					)
					skippedCount++
					continue
				}
				return UserImportResult{}, insertErr
			}
			if len(row.effectiveID) > 0 {
				if roleErr := rowQueries.InsertUserRoles(ctx, sqlcgen.InsertUserRolesParams{
					UsersID: inserted.ID,
					Column2: row.effectiveID,
				}); roleErr != nil {
					_ = savepoint.Rollback(ctx)
					return UserImportResult{}, roleErr
				}
			}
			if commitErr := savepoint.Commit(ctx); commitErr != nil {
				return UserImportResult{}, commitErr
			}
			validCount++
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return UserImportResult{}, err
	}
	return UserImportResult{
		ValidCount:   validCount,
		SkippedCount: skippedCount,
		InvalidCount: invalidCount,
		MessageList:  messages,
	}, nil
}

func actorID(actor *auth.Principal) int32 {
	if actor == nil {
		return 0
	}
	return actor.ID
}

func (s *Service) parseImportSourceRow(
	source importSourceRow,
	columns importColumns,
	defaultDeptID *int32,
	existingUsernames map[string]struct{},
	existingMobiles map[string]struct{},
	existingDepartments map[int32]struct{},
	activeRoles map[int32]struct{},
	defaultRoleID *int32,
	canWriteSensitive bool,
	visibleDepartments map[int32]struct{},
	unrestricted bool,
	messages *[]string,
) (importParsedRow, bool) {
	username := strings.TrimSpace(rowCell(source.cells, columns.username))
	if username == "" {
		*messages = append(*messages, fmt.Sprintf("第%d行: 用户名不能为空", source.rowIndex))
		return importParsedRow{}, false
	}
	if _, exists := existingUsernames[username]; exists {
		*messages = append(*messages, fmt.Sprintf("第%d行: 用户名 '%s' 已存在，已跳过", source.rowIndex, username))
		return importParsedRow{}, false
	}
	mobileText := strings.TrimSpace(rowCell(source.cells, columns.mobile))
	if mobileText != "" {
		if _, exists := existingMobiles[mobileText]; exists {
			*messages = append(*messages, fmt.Sprintf("第%d行: 手机号 '%s' 已存在，已跳过", source.rowIndex, mobileText))
			return importParsedRow{}, false
		}
	}
	emailText := strings.TrimSpace(rowCell(source.cells, columns.email))
	if !canWriteSensitive && (emailText != "" || mobileText != "") {
		*messages = append(*messages, fmt.Sprintf("第%d行: 缺少字段写入权限，不能写入手机号或邮箱", source.rowIndex))
		return importParsedRow{}, false
	}
	roleIDs, ok := parseImportRoleIDs(source.rowIndex, source.cells, columns.role, activeRoles, messages)
	if !ok {
		return importParsedRow{}, false
	}
	resolvedDeptID := parseImportDeptID(
		source.rowIndex,
		columns.dept,
		source.cells,
		defaultDeptID,
		existingDepartments,
		messages,
	)
	if !unrestricted {
		if resolvedDeptID == nil {
			*messages = append(*messages, fmt.Sprintf("第%d行: 目标部门超出当前用户数据范围", source.rowIndex))
			return importParsedRow{}, false
		}
		if _, visible := visibleDepartments[*resolvedDeptID]; !visible {
			*messages = append(*messages, fmt.Sprintf("第%d行: 目标部门超出当前用户数据范围", source.rowIndex))
			return importParsedRow{}, false
		}
	}
	name := strings.TrimSpace(rowCell(source.cells, columns.name))
	if name == "" {
		name = username
	}
	effectiveRoleIDs := append([]int32{}, roleIDs...)
	if len(effectiveRoleIDs) == 0 && defaultRoleID != nil {
		effectiveRoleIDs = []int32{*defaultRoleID}
	}
	return importParsedRow{
		rowIndex:    source.rowIndex,
		username:    username,
		name:        name,
		email:       optionalTrimmed(emailText),
		mobile:      optionalTrimmed(mobileText),
		gender:      parseImportGender(rowCell(source.cells, columns.gender)),
		deptID:      resolvedDeptID,
		roleIDs:     roleIDs,
		effectiveID: effectiveRoleIDs,
	}, true
}

// ExportUsers 按数据范围与筛选条件导出带 UTF-8 BOM 的 CSV。
func (s *Service) ExportUsers(
	ctx context.Context,
	actor *auth.Principal,
	params UserPageParams,
) (EncodedFile, error) {
	params.Actor = actor
	params.Page = 1
	params.PageSize = math.MaxInt32
	if params.Ordering == "" {
		params.Ordering = "id"
	}
	_, users, err := s.queryUserPage(ctx, s.pool, params)
	if err != nil {
		return EncodedFile{}, err
	}
	canViewPlain, err := s.canViewPlainUserFields(ctx, s.pool, actor)
	if err != nil {
		return EncodedFile{}, err
	}
	var buffer bytes.Buffer
	buffer.Write([]byte{0xEF, 0xBB, 0xBF})
	writer := csv.NewWriter(&buffer)
	writer.UseCRLF = true
	if err := writer.Write([]string{"用户名", "姓名", "邮箱", "手机号", "状态", "创建时间"}); err != nil {
		return EncodedFile{}, err
	}
	for _, user := range users {
		email, mobile := visibleContactFields(user.Email, user.Mobile, canViewPlain)
		status := "禁用"
		if user.IsActive != 0 {
			status = "启用"
		}
		createdAt := timestampValue(user.CreatedAt)
		if createdAt.IsZero() {
			createdAt = timestampValue(user.DateJoined)
		}
		row := []string{
			sanitizeCSVCell(user.Username),
			sanitizeCSVCell(user.Name),
			sanitizeCSVCell(derefString(email)),
			sanitizeCSVCell(derefString(mobile)),
			sanitizeCSVCell(status),
			sanitizeCSVCell(createdAt.In(shanghaiLocation).Format("2006-01-02 15:04:05")),
		}
		if err := writer.Write(row); err != nil {
			return EncodedFile{}, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return EncodedFile{}, err
	}
	return encodedFile(exportFileName, buffer.Bytes(), csvContentType), nil
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
