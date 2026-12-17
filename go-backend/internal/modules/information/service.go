package information

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/system"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/media"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ServiceConfig struct {
	PasswordMinLength int
	PasswordMaxLength int
	RefreshTokenTTL   time.Duration
	MediaRoot         string
}

type Service struct {
	pool       *pgxpool.Pool
	queries    *sqlcgen.Queries
	stateStore auth.StateStore
	config     ServiceConfig
}

func NewService(pool *pgxpool.Pool, stateStore auth.StateStore, config ServiceConfig) *Service {
	if config.PasswordMinLength == 0 {
		config.PasswordMinLength = auth.MinPasswordLength
	}
	if config.PasswordMaxLength == 0 {
		config.PasswordMaxLength = auth.MaxPasswordLength
	}
	if config.RefreshTokenTTL <= 0 {
		config.RefreshTokenTTL = 7 * 24 * time.Hour
	}
	if strings.TrimSpace(config.MediaRoot) == "" {
		config.MediaRoot = "./media"
	}
	return &Service{
		pool:       pool,
		queries:    sqlcgen.New(pool),
		stateStore: stateStore,
		config:     config,
	}
}

type PasswordPolicyOut struct {
	MinLength int `json:"minLength"`
	MaxLength int `json:"maxLength"`
}

type RoleDetailOut struct {
	ID   int32   `json:"id"`
	Name string  `json:"name"`
	Code *string `json:"code"`
}

type UserProfileOut struct {
	ID          int32           `json:"id"`
	Username    string          `json:"username"`
	Name        string          `json:"name"`
	Email       *string         `json:"email"`
	Mobile      *string         `json:"mobile"`
	Avatar      string          `json:"avatar"`
	Gender      int32           `json:"gender"`
	IsActive    int32           `json:"isActive"`
	DeptID      *int32          `json:"deptId"`
	DeptName    string          `json:"deptName"`
	RoleNames   string          `json:"roleNames"`
	Roles       []RoleDetailOut `json:"roles"`
	Permissions []string        `json:"permissions"`
	Perms       []string        `json:"perms"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

type UserInfoOut struct {
	ID        int32     `json:"id"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Mobile    string    `json:"mobile"`
	Avatar    string    `json:"avatar"`
	Gender    int32     `json:"gender"`
	IsActive  int32     `json:"isActive"`
	DeptID    *int32    `json:"deptId"`
	DeptName  string    `json:"deptName"`
	RoleNames string    `json:"roleNames"`
	Roles     []string  `json:"roles"`
	Perms     []string  `json:"perms"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type AvatarInfoOut struct {
	Avatar string `json:"avatar"`
	URL    string `json:"url"`
}

type UpdateProfileInput struct {
	Name   *string
	Email  *string
	Mobile *string
	Gender *int32
}

func informationTimestamp(value pgtype.Timestamptz) time.Time {
	if !value.Valid {
		return time.Time{}
	}
	return value.Time.UTC()
}

func (s *Service) PasswordPolicy() PasswordPolicyOut {
	return PasswordPolicyOut{
		MinLength: s.config.PasswordMinLength,
		MaxLength: s.config.PasswordMaxLength,
	}
}

func normalizeAvatar(avatar string) string {
	if avatar == "" || strings.HasPrefix(avatar, "http") || strings.HasPrefix(avatar, "/media") {
		return avatar
	}
	if !strings.Contains(avatar, "/") {
		return "/media/avatar/" + avatar
	}
	return "/media/" + avatar
}

func (s *Service) loadDepartmentName(ctx context.Context, deptID *int32) string {
	if deptID == nil {
		return ""
	}
	name, err := s.queries.GetDepartmentName(ctx, *deptID)
	if err != nil {
		return ""
	}
	return name
}

func (s *Service) loadUserPermissions(ctx context.Context, user sqlcgen.SystemUser) ([]string, error) {
	if user.IsSuperuser {
		return []string{}, nil
	}
	rows, err := s.queries.ListUserPermissionCodes(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	permissions := make([]string, 0, len(rows))
	for _, row := range rows {
		if row != nil && *row != "" {
			permissions = append(permissions, *row)
		}
	}
	return permissions, nil
}

func collectActiveRoleCodes(roles []sqlcgen.ListUserRolesWithCodeByUserIDRow, isSuperuser bool) []string {
	codes := make([]string, 0)
	for _, role := range roles {
		if role.Status != 1 {
			continue
		}
		code := ""
		if role.Code != nil {
			code = strings.TrimSpace(*role.Code)
		}
		if code == "" {
			code = strings.TrimSpace(role.Name)
		}
		if code == "" || strings.EqualFold(code, "ROOT") {
			continue
		}
		duplicate := false
		for _, existing := range codes {
			if existing == code {
				duplicate = true
				break
			}
		}
		if !duplicate {
			codes = append(codes, code)
		}
	}
	if isSuperuser {
		hasRoot := false
		for _, code := range codes {
			if code == "ROOT" {
				hasRoot = true
				break
			}
		}
		if !hasRoot {
			codes = append(codes, "ROOT")
		}
	}
	return codes
}

func (s *Service) GetProfile(ctx context.Context, userID int32) (UserProfileOut, error) {
	user, err := s.queries.GetSystemUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserProfileOut{}, notFoundError("用户不存在")
		}
		return UserProfileOut{}, err
	}
	roles, err := s.queries.ListUserRolesWithCodeByUserID(ctx, userID)
	if err != nil {
		return UserProfileOut{}, err
	}
	roleNames := make([]string, 0, len(roles))
	roleDetails := make([]RoleDetailOut, 0, len(roles))
	for _, role := range roles {
		roleNames = append(roleNames, role.Name)
		roleDetails = append(roleDetails, RoleDetailOut{
			ID:   role.ID,
			Name: role.Name,
			Code: role.Code,
		})
	}
	permissions, err := s.loadUserPermissions(ctx, user)
	if err != nil {
		return UserProfileOut{}, err
	}
	return UserProfileOut{
		ID:          user.ID,
		Username:    user.Username,
		Name:        user.Name,
		Email:       user.Email,
		Mobile:      user.Mobile,
		Avatar:      normalizeAvatar(user.Avatar),
		Gender:      user.Gender,
		IsActive:    user.IsActive,
		DeptID:      user.DeptID,
		DeptName:    s.loadDepartmentName(ctx, user.DeptID),
		RoleNames:   strings.Join(roleNames, ","),
		Roles:       roleDetails,
		Permissions: permissions,
		Perms:       []string{},
		CreatedAt:   informationTimestamp(user.CreatedAt),
		UpdatedAt:   informationTimestamp(user.UpdatedAt),
	}, nil
}

func (s *Service) userInfoOut(ctx context.Context, user sqlcgen.SystemUser) (UserInfoOut, error) {
	roles, err := s.queries.ListUserRolesWithCodeByUserID(ctx, user.ID)
	if err != nil {
		return UserInfoOut{}, err
	}
	activeNames := make([]string, 0)
	for _, role := range roles {
		if role.Status == 1 {
			activeNames = append(activeNames, role.Name)
		}
	}
	permissions, err := s.loadUserPermissions(ctx, user)
	if err != nil {
		return UserInfoOut{}, err
	}
	email := ""
	if user.Email != nil {
		email = *user.Email
	}
	mobile := ""
	if user.Mobile != nil {
		mobile = *user.Mobile
	}
	return UserInfoOut{
		ID:        user.ID,
		Username:  user.Username,
		Name:      user.Name,
		Email:     email,
		Mobile:    mobile,
		Avatar:    normalizeAvatar(user.Avatar),
		Gender:    user.Gender,
		IsActive:  user.IsActive,
		DeptID:    user.DeptID,
		DeptName:  s.loadDepartmentName(ctx, user.DeptID),
		RoleNames: strings.Join(activeNames, "、"),
		Roles:     collectActiveRoleCodes(roles, user.IsSuperuser),
		Perms:     permissions,
		CreatedAt: informationTimestamp(user.CreatedAt),
		UpdatedAt: informationTimestamp(user.UpdatedAt),
	}, nil
}

func (s *Service) UpdateProfile(
	ctx context.Context,
	userID int32,
	input UpdateProfileInput,
) (UserInfoOut, error) {
	if input.Gender != nil && (*input.Gender < 0 || *input.Gender > 2) {
		return UserInfoOut{}, validationError("性别取值无效")
	}
	user, err := s.queries.GetSystemUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserInfoOut{}, notFoundError("用户不存在")
		}
		return UserInfoOut{}, err
	}
	name := user.Name
	pinyin := user.NamePinyin
	initials := user.NamePinyinInitials
	if input.Name != nil {
		name = *input.Name
		pinyin, initials = system.BuildUserPinyin(name)
	}
	email := user.Email
	if input.Email != nil {
		value := *input.Email
		email = &value
	}
	mobile := user.Mobile
	if input.Mobile != nil {
		trimmed := strings.TrimSpace(*input.Mobile)
		if trimmed == "" {
			mobile = nil
		} else {
			current := ""
			if user.Mobile != nil {
				current = *user.Mobile
			}
			if trimmed != current {
				used, checkErr := s.queries.UserMobileUsedByOther(ctx, sqlcgen.UserMobileUsedByOtherParams{
					Mobile: &trimmed,
					ID:     userID,
				})
				if checkErr != nil {
					return UserInfoOut{}, checkErr
				}
				if used {
					return UserInfoOut{}, validationError("手机号已存在")
				}
			}
			value := trimmed
			mobile = &value
		}
	}
	gender := user.Gender
	if input.Gender != nil {
		gender = *input.Gender
	}
	updated, err := s.queries.UpdateUserProfile(ctx, sqlcgen.UpdateUserProfileParams{
		ID:                 userID,
		Name:               name,
		NamePinyin:         pinyin,
		NamePinyinInitials: initials,
		Email:              email,
		Mobile:             mobile,
		Gender:             gender,
	})
	if err != nil {
		var pgError *pgconn.PgError
		if errors.As(err, &pgError) && pgError.Code == "23505" {
			return UserInfoOut{}, validationError("手机号已存在")
		}
		return UserInfoOut{}, err
	}
	updatedRow := sqlcgen.SystemUser{
		ID:                 updated.ID,
		CreatedAt:          updated.CreatedAt,
		UpdatedAt:          updated.UpdatedAt,
		Username:           updated.Username,
		Password:           updated.Password,
		Name:               updated.Name,
		NamePinyin:         updated.NamePinyin,
		NamePinyinInitials: updated.NamePinyinInitials,
		Email:              updated.Email,
		Mobile:             updated.Mobile,
		Avatar:             updated.Avatar,
		Gender:             updated.Gender,
		IsActive:           updated.IsActive,
		IsSuperuser:        updated.IsSuperuser,
		IsStaff:            updated.IsStaff,
		DeptID:             updated.DeptID,
		LastLogin:          updated.LastLogin,
		FirstName:          updated.FirstName,
		LastName:           updated.LastName,
		DateJoined:         updated.DateJoined,
	}
	return s.userInfoOut(ctx, updatedRow)
}

func (s *Service) ValidateNewPassword(password string) error {
	return auth.ValidateNewPassword(password, s.config.PasswordMinLength, s.config.PasswordMaxLength)
}

func (s *Service) ChangePassword(
	ctx context.Context,
	userID int32,
	oldPassword string,
	newPassword string,
) error {
	user, err := s.queries.GetSystemUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return notFoundError("用户不存在")
		}
		return err
	}
	if !auth.VerifyPassword(oldPassword, user.Password) {
		return validationError("旧密码错误")
	}
	if err := s.ValidateNewPassword(newPassword); err != nil {
		return unprocessableError()
	}
	if s.stateStore == nil {
		return serviceUnavailableError("旧令牌撤销失败，密码未更新")
	}
	if err := s.stateStore.RevokeAllUserTokens(
		ctx,
		userID,
		time.Now().UTC(),
		s.config.RefreshTokenTTL,
	); err != nil {
		return serviceUnavailableError("旧令牌撤销失败，密码未更新")
	}
	hashed, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.queries.UpdateUserPassword(ctx, sqlcgen.UpdateUserPasswordParams{
		ID:       userID,
		Password: hashed,
	})
}

func randomHex(byteCount int) (string, error) {
	buffer := make([]byte, byteCount)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func (s *Service) ChangeAvatar(
	ctx context.Context,
	userID int32,
	filename string,
	contentType string,
	content []byte,
) (AvatarInfoOut, error) {
	if strings.TrimSpace(filename) == "" {
		return AvatarInfoOut{}, validationError("文件名不能为空")
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "image/") {
		return AvatarInfoOut{}, validationError("只能上传图片文件")
	}
	if !media.AvatarExtensionAllowed(filename) {
		return AvatarInfoOut{}, validationError("不支持的图片格式")
	}
	if err := media.ValidateAvatarContent(content, filename); err != nil {
		return AvatarInfoOut{}, validationError(err.Error())
	}
	user, err := s.queries.GetSystemUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AvatarInfoOut{}, notFoundError("用户不存在")
		}
		return AvatarInfoOut{}, err
	}
	extension := strings.ToLower(filepath.Ext(filename))
	randomPart, err := randomHex(4)
	if err != nil {
		return AvatarInfoOut{}, err
	}
	newFilename := fmt.Sprintf(
		"avatar_%d_%s_%s%s",
		userID,
		time.Now().Format("20060102150405"),
		randomPart,
		extension,
	)
	relativePath, err := media.SaveNamedUpload(
		s.config.MediaRoot,
		bytes.NewReader(content),
		"avatar",
		newFilename,
		media.MaxAvatarBytes,
	)
	if err != nil {
		var tooLarge *media.FileTooLargeError
		if errors.As(err, &tooLarge) {
			return AvatarInfoOut{}, validationError("Avatar size must be between 1 byte and 2 MiB")
		}
		return AvatarInfoOut{}, err
	}
	newPath, resolveErr := media.ResolvePath(s.config.MediaRoot, relativePath)
	if resolveErr != nil {
		return AvatarInfoOut{}, resolveErr
	}
	oldAvatar := user.Avatar
	if err := s.queries.UpdateUserAvatar(ctx, sqlcgen.UpdateUserAvatarParams{
		ID:     userID,
		Avatar: newFilename,
	}); err != nil {
		_ = removeFile(newPath)
		return AvatarInfoOut{}, err
	}
	prefix := fmt.Sprintf("avatar_%d_", userID)
	oldBase := path.Base(oldAvatar)
	if oldBase != newFilename && strings.HasPrefix(oldBase, prefix) {
		if oldPath, oldErr := media.ResolvePath(s.config.MediaRoot, "avatar/"+oldBase); oldErr == nil {
			_ = removeFile(oldPath)
		}
	}
	return AvatarInfoOut{
		Avatar: newFilename,
		URL:    "/media/avatar/" + newFilename,
	}, nil
}

func removeFile(path string) error {
	return os.Remove(path)
}
