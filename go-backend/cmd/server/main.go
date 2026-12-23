package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/config"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/files"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/information"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/oauth"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/system"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/media"
	"github.com/redis/go-redis/v9"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		printUsage()
		return 2
	}
	command := args[0]
	if command == "import-django" {
		return runImportDjango(args[1:])
	}
	if command == "healthcheck" {
		return runHealthcheck(args[1:])
	}
	if len(args) != 1 {
		printUsage()
		return 2
	}
	if command != "serve" && command != "migrate" && command != "seed" {
		printUsage()
		return 2
	}
	var cfg *config.Config
	var err error
	if command == "migrate" {
		cfg, err = config.LoadMigrate()
	} else {
		cfg, err = config.Load()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "配置校验失败: %v\n", err)
		return 1
	}
	ctx := context.Background()
	switch command {
	case "migrate":
		if err := db.RunMigrations(ctx, cfg.DatabaseURL); err != nil {
			fmt.Fprintf(os.Stderr, "迁移失败: %v\n", err)
			return 1
		}
		fmt.Println("migrations complete")
		return 0
	case "seed":
		if err := runSeed(ctx, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "seed 失败: %v\n", err)
			return 1
		}
		fmt.Println("seed complete")
		return 0
	case "serve":
		if err := runServe(ctx, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "服务启动或运行失败: %v\n", err)
			return 1
		}
		return 0
	default:
		printUsage()
		return 2
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "用法: server <serve|migrate|seed|healthcheck|import-django --src <bundle_dir> [--dry-run]>")
}

func runHealthcheck(args []string) int {
	if len(args) != 0 {
		printUsage()
		return 2
	}
	port := 8769
	if raw, exists := os.LookupEnv("PORT"); exists && strings.TrimSpace(raw) != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || parsed < 1 || parsed > 65535 {
			fmt.Fprintf(os.Stderr, "healthcheck 配置无效: PORT=%q\n", raw)
			return 1
		}
		port = parsed
	}
	request, err := http.NewRequest(
		http.MethodGet,
		fmt.Sprintf("http://127.0.0.1:%d/health/ready", port),
		nil,
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "健康检查失败: %v\n", err)
		return 1
	}
	if host := healthcheckAllowedHost(os.Getenv("ALLOWED_HOSTS")); host != "" {
		request.Host = host
	}
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		fmt.Fprintf(os.Stderr, "健康检查失败: %v\n", err)
		return 1
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		fmt.Fprintf(os.Stderr, "健康检查失败: HTTP %d\n", response.StatusCode)
		return 1
	}
	return 0
}

func healthcheckAllowedHost(raw string) string {
	for _, item := range strings.Split(raw, ",") {
		host := strings.Join(strings.Fields(item), "")
		if host == "" || strings.ContainsAny(host, "*/\\") || strings.Contains(host, "://") {
			continue
		}
		if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
			if inner := strings.TrimSuffix(strings.TrimPrefix(host, "["), "]"); inner != "" {
				return "[" + strings.ToLower(inner) + "]"
			}
			continue
		}
		if address := net.ParseIP(host); address != nil && address.To4() == nil {
			return "[" + strings.ToLower(host) + "]"
		}
		return strings.ToLower(host)
	}
	return ""
}

func runSeed(ctx context.Context, cfg *config.Config) error {
	if cfg.AppEnv != config.EnvDevelopment && cfg.AppEnv != config.EnvTest {
		return errors.New("seed 仅允许在 development 或 test 环境执行")
	}
	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	return db.RunSeed(ctx, pool, cfg.AppEnv)
}

func runServe(ctx context.Context, cfg *config.Config) error {
	logger := newLogger(cfg.LogLevel)
	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	redisOptions, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("解析 REDIS_URL 失败: %w", err)
	}
	if cfg.RedisPassword != "" {
		redisOptions.Password = cfg.RedisPassword
	}
	redisOptions.DialTimeout = 2 * time.Second
	redisOptions.ReadTimeout = 2 * time.Second
	redisOptions.WriteTimeout = 2 * time.Second
	redisClient := redis.NewClient(redisOptions)
	defer func() {
		_ = redisClient.Close()
	}()

	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	pingErr := redisClient.Ping(pingCtx).Err()
	cancel()
	if pingErr != nil {
		if cfg.IsProduction() {
			return fmt.Errorf("生产环境 Redis 探活失败: %w", pingErr)
		}
		logger.Warn("Redis 探活失败，开发环境继续启动，认证依赖将按 fail-closed 返回 503", "error", pingErr)
	}
	if err := media.EnsureDefaultAvatar(cfg.MediaRoot); err != nil {
		return fmt.Errorf("初始化默认头像失败: %w", err)
	}

	tokens := auth.NewTokenManager(
		cfg.SecretKey,
		cfg.JWTIssuer,
		time.Duration(cfg.AccessTokenExpireMinutes)*time.Minute,
		time.Duration(cfg.RefreshTokenExpireDays)*24*time.Hour,
	)
	store := auth.NewRedisStore(redisClient)
	limiter := auth.NewLoginThrottle(redisClient)
	accessCache := auth.NewAccessCache(redisClient)
	repository := oauth.NewSQLRepository(pool)
	service := oauth.NewService(repository, tokens, store, limiter, oauth.Options{
		TrustedProxyIPs: cfg.TrustedProxyIPs,
		AccessCache:     accessCache,
		CaptchaEnabled:  cfg.CaptchaEnabled,
		CaptchaStore:    oauth.NewRedisCaptchaStore(redisClient),
	})
	oidcConfig := oauth.OIDCConfig{
		Enabled:              cfg.OIDCEnabled,
		Production:           cfg.IsProduction(),
		Issuer:               cfg.OIDCIssuer,
		ClientID:             cfg.OIDCClientID,
		ClientSecret:         cfg.OIDCClientSecret,
		RedirectURI:          cfg.OIDCRedirectURI,
		Scopes:               cfg.OIDCScopes,
		AutoProvision:        cfg.OIDCAutoProvision,
		MatchExistingByEmail: cfg.OIDCMatchExistingByEmail,
		AllowedEmailDomains:  cfg.OIDCAllowedEmailDomains,
	}
	oidcProvider := oauth.NewOIDCProvider(oidcConfig, oauth.OIDCProviderOptions{
		Logger: logger,
	})
	oidcService := oauth.NewOIDCService(oauth.OIDCServiceOptions{
		Config:          oidcConfig,
		Provider:        oidcProvider,
		StateStore:      oauth.NewRedisOIDCStateStore(redisClient),
		Accounts:        repository,
		Tokens:          tokens,
		AuthStore:       store,
		Limiter:         limiter,
		TrustedProxyIPs: cfg.TrustedProxyIPs,
		Now:             time.Now,
		Logger:          logger,
	})
	authenticator := oauth.NewAuthenticator(service)
	systemService := system.NewService(pool, store, accessCache, system.ServiceConfig{
		DefaultPassword:   cfg.DefaultPassword,
		PasswordMinLength: cfg.PasswordMinLength,
		PasswordMaxLength: cfg.PasswordMaxLength,
		RefreshTokenTTL:   time.Duration(cfg.RefreshTokenExpireDays) * 24 * time.Hour,
		MaxUploadSize:     cfg.MaxUploadSize,
	})
	noticeStreamHub := system.NewNoticeStreamHub()
	noticeEventSink := system.NewNoticeEventSink(noticeStreamHub, redisClient, systemService, logger)
	systemService.SetNoticeEventSink(noticeEventSink)
	noticeSubscriptionCtx, cancelNoticeSubscription := context.WithCancel(context.Background())
	var noticeSubscriptionWG sync.WaitGroup
	noticeSubscriptionWG.Add(1)
	go func() {
		defer noticeSubscriptionWG.Done()
		noticeEventSink.Subscribe(noticeSubscriptionCtx)
	}()
	var shutdownNoticeStreamOnce sync.Once
	shutdownNoticeStream := func() {
		shutdownNoticeStreamOnce.Do(func() {
			cancelNoticeSubscription()
			noticeStreamHub.Close()
			noticeSubscriptionWG.Wait()
		})
	}
	defer shutdownNoticeStream()
	auditSink := system.NewOperationLogSink(pool)
	auditMiddleware := audit.Middleware(auditSink, audit.Options{
		Logger:          logger,
		TrustedProxyIPs: cfg.TrustedProxyIPs,
	})
	informationService := information.NewService(pool, store, information.ServiceConfig{
		PasswordMinLength: cfg.PasswordMinLength,
		PasswordMaxLength: cfg.PasswordMaxLength,
		RefreshTokenTTL:   time.Duration(cfg.RefreshTokenExpireDays) * 24 * time.Hour,
		MediaRoot:         cfg.MediaRoot,
	})
	filesService := files.NewService(files.ServiceConfig{
		MediaRoot:     cfg.MediaRoot,
		MaxUploadSize: cfg.MaxUploadSize,
	})
	health := httpapi.NewHealthHandler(pool, redisPinger{client: redisClient})
	app := NewAppRouter(AppRouterDependencies{
		Logger:             logger,
		AllowedHosts:       cfg.AllowedHosts,
		CORSAllowedOrigins: cfg.CORSAllowedOrigins,
		TrustedProxyIPs:    cfg.TrustedProxyIPs,
		Health:             health,
		MediaRoot:          cfg.MediaRoot,
		OAuth: oauth.NewHandler(service, authenticator).
			WithAudit(auditMiddleware).
			WithOIDC(oidcService),
		System: system.NewHandler(systemService, authenticator).
			WithAudit(auditMiddleware).
			WithClientError(system.NewRedisClientErrorLimiter(redisClient), logger).
			WithNoticeStream(noticeStreamHub, 0),
		Information: information.NewHandler(informationService, authenticator).WithAudit(auditMiddleware),
		Files:       files.NewHandler(filesService, authenticator).WithAudit(auditMiddleware),
	})

	address := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	server := &http.Server{
		Addr:              address,
		Handler:           app.Router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	server.RegisterOnShutdown(shutdownNoticeStream)
	signalCtx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		logger.Info("HTTP 服务启动", "address", address, "environment", cfg.AppEnv)
		errCh <- server.ListenAndServe()
	}()
	select {
	case listenErr := <-errCh:
		if errors.Is(listenErr, http.ErrServerClosed) {
			return nil
		}
		return listenErr
	case <-signalCtx.Done():
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("关闭 HTTP 服务失败: %w", err)
		}
		if listenErr := <-errCh; listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
			return listenErr
		}
		return nil
	}
}

type redisPinger struct {
	client *redis.Client
}

func (p redisPinger) Ping(ctx context.Context) error {
	if p.client == nil {
		return errors.New("redis client not configured")
	}
	return p.client.Ping(ctx).Err()
}

func newLogger(level string) *slog.Logger {
	var parsed slog.Level
	switch strings.ToUpper(level) {
	case "DEBUG":
		parsed = slog.LevelDebug
	case "WARN", "WARNING":
		parsed = slog.LevelWarn
	case "ERROR":
		parsed = slog.LevelError
	default:
		parsed = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: parsed}))
}
