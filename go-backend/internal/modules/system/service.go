package system

import (
	"context"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ServiceConfig struct {
	DefaultPassword   string
	PasswordMinLength int
	PasswordMaxLength int
	RefreshTokenTTL   time.Duration
	MaxUploadSize     int
}

type Service struct {
	pool             *pgxpool.Pool
	queries          *sqlcgen.Queries
	stateStore       auth.StateStore
	accessCache      *auth.AccessCache
	fieldPermissions *FieldPermissionChecker
	scopes           *ScopeResolver
	config           ServiceConfig
	noticeEventSink  NoticeEventPublisher
	beginNoticeTxFn  func(context.Context) (pgx.Tx, error)
}

type NoticeEventPublisher interface {
	PublishNoticePublished(ctx context.Context, notice sqlcgen.SystemNotice)
	PublishNoticeRevoked(ctx context.Context, notice sqlcgen.SystemNotice)
}

func NewService(
	pool *pgxpool.Pool,
	stateStore auth.StateStore,
	accessCache *auth.AccessCache,
	config ServiceConfig,
) *Service {
	if config.PasswordMinLength == 0 {
		config.PasswordMinLength = auth.MinPasswordLength
	}
	if config.PasswordMaxLength == 0 {
		config.PasswordMaxLength = auth.MaxPasswordLength
	}
	if config.RefreshTokenTTL <= 0 {
		config.RefreshTokenTTL = 7 * 24 * time.Hour
	}
	if config.MaxUploadSize <= 0 {
		config.MaxUploadSize = 10 * 1024 * 1024
	}
	service := &Service{
		pool:             pool,
		queries:          sqlcgen.New(pool),
		stateStore:       stateStore,
		accessCache:      accessCache,
		fieldPermissions: NewFieldPermissionChecker(pool),
		scopes:           NewScopeResolver(pool),
		config:           config,
	}
	service.beginNoticeTxFn = func(ctx context.Context) (pgx.Tx, error) {
		return pool.BeginTx(ctx, pgx.TxOptions{})
	}
	return service
}

func (s *Service) SetNoticeEventSink(sink NoticeEventPublisher) {
	s.noticeEventSink = sink
}

func (s *Service) WithNoticeEventSink(sink NoticeEventPublisher) *Service {
	s.SetNoticeEventSink(sink)
	return s
}

func (s *Service) GetNoticeByID(ctx context.Context, noticeID int32) (sqlcgen.SystemNotice, error) {
	return s.queries.GetNoticeByID(ctx, noticeID)
}

// HasPermission 实现平台 PermissionEvaluator，并通过版本化缓存读取权限。
func (s *Service) HasPermission(
	ctx context.Context,
	principal auth.Principal,
	permission string,
) (bool, error) {
	if principal.IsSuperuser {
		return true, nil
	}
	if principal.IsActive == 0 {
		return false, nil
	}
	loader := func(ctx context.Context) ([]string, error) {
		rows, err := s.queries.ListAccessPermissionCodes(ctx, principal.ID)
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
	var permissions []string
	var err error
	if s.accessCache != nil {
		permissions, err = s.accessCache.CachedPermissions(ctx, principal.ID, loader)
	} else {
		permissions, err = loader(ctx)
	}
	if err != nil {
		return false, err
	}
	for _, code := range permissions {
		if code == permission {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) loadBoundary(
	ctx context.Context,
	tx pgx.Tx,
	actor *auth.Principal,
	permission string,
) (*GrantBoundary, error) {
	boundary, err := LoadGrantBoundary(ctx, tx, actor, permission)
	if err != nil {
		return nil, err
	}
	if boundary == nil {
		boundary = &GrantBoundary{queries: sqlcgen.New(tx)}
	}
	return boundary, nil
}

func (s *Service) bumpUserVersions(ctx context.Context, userIDs []int32) {
	if s.accessCache == nil || len(userIDs) == 0 {
		return
	}
	// 事务已提交后缓存失效只是后处理；故障时下一次读取回查 PostgreSQL。
	_ = s.accessCache.BumpUserVersions(ctx, userIDs)
}

func (s *Service) bumpGlobalVersion(ctx context.Context) {
	if s.accessCache == nil {
		return
	}
	_ = s.accessCache.BumpGlobalVersion(ctx)
}
