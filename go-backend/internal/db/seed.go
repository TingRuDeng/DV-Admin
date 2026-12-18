package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type seedRole struct {
	name      string
	code      string
	sort      int32
	isDefault int32
	desc      string
}

type seedPermission struct {
	key        string
	parentKey  string
	name       string
	typ        string
	routeName  *string
	routePath  *string
	component  *string
	sort       int32
	visible    int32
	icon       *string
	redirect   *string
	perm       *string
	keepAlive  *bool
	alwaysShow *bool
}

type seedUser struct {
	username       string
	password       string
	name           string
	pinyin         string
	pinyinInitials string
	mobile         *string
	isSuperuser    bool
	isStaff        bool
	roleName       string
}

// RunSeed 仅允许在 development/test 环境执行，事务内幂等写入开发种子数据。
func RunSeed(ctx context.Context, pool *pgxpool.Pool, appEnv string) error {
	if appEnv != "development" && appEnv != "test" {
		return errors.New("seed 仅允许在 development 或 test 环境执行")
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("开启 seed 事务失败: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if err := seedWithinTransaction(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("提交 seed 事务失败: %w", err)
	}
	return nil
}

func seedWithinTransaction(ctx context.Context, tx pgx.Tx) error {
	rootDeptID, err := ensureRootDepartment(ctx, tx)
	if err != nil {
		return err
	}
	adminRoleID, err := ensureRole(ctx, tx, seedRole{
		name: "管理员", code: "ADMIN", sort: 1, isDefault: 0, desc: "系统管理员",
	})
	if err != nil {
		return err
	}
	visitorRoleID, err := ensureRole(ctx, tx, seedRole{
		name: "访客", code: "VISITOR", sort: 2, isDefault: 1, desc: "访客角色",
	})
	if err != nil {
		return err
	}

	permissionIDs := make(map[string]int32)
	for _, spec := range seedPermissions() {
		var parentID *int32
		if spec.parentKey != "" {
			value, ok := permissionIDs[spec.parentKey]
			if !ok {
				return fmt.Errorf("seed 权限父节点不存在: %s", spec.parentKey)
			}
			parentID = &value
		}
		id, err := ensurePermission(ctx, tx, spec, parentID)
		if err != nil {
			return err
		}
		permissionIDs[spec.key] = id
	}

	adminPermissions := []string{"system", "user", "role", "menu", "dept", "notice", "log", "doc", "doc-internal"}
	visitorPermissions := []string{"doc", "doc-internal"}
	for _, key := range adminPermissions {
		if err := ensureRolePermission(ctx, tx, adminRoleID, permissionIDs[key]); err != nil {
			return err
		}
	}
	for _, key := range visitorPermissions {
		if err := ensureRolePermission(ctx, tx, visitorRoleID, permissionIDs[key]); err != nil {
			return err
		}
	}

	adminMobile := "18688888888"
	users := []seedUser{
		{
			username:       "admin",
			password:       "123456",
			name:           "超级管理员",
			pinyin:         "chaojiguanliyuan",
			pinyinInitials: "cjgly",
			mobile:         &adminMobile,
			isSuperuser:    true,
			isStaff:        true,
			roleName:       "管理员",
		},
		{
			username:       "visitor",
			password:       "123456",
			name:           "测试用户",
			pinyin:         "ceshiyonghu",
			pinyinInitials: "csyh",
			roleName:       "访客",
		},
	}
	roleIDs := map[string]int32{"管理员": adminRoleID, "访客": visitorRoleID}
	for _, user := range users {
		userID, err := ensureUser(ctx, tx, user, rootDeptID)
		if err != nil {
			return err
		}
		if err := ensureUserRole(ctx, tx, userID, roleIDs[user.roleName]); err != nil {
			return err
		}
	}
	return nil
}

func ensureRootDepartment(ctx context.Context, tx pgx.Tx) (int32, error) {
	var id int32
	err := tx.QueryRow(ctx, `
		SELECT id
		FROM system_departments
		WHERE parent_id IS NULL
		ORDER BY id
		LIMIT 1
	`).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("查询根部门失败: %w", err)
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO system_departments (name, status, sort)
		VALUES ('总部', 1, 1)
		RETURNING id
	`).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("写入根部门失败: %w", err)
	}
	return id, nil
}

func ensureRole(ctx context.Context, tx pgx.Tx, role seedRole) (int32, error) {
	var id int32
	err := tx.QueryRow(ctx, `
		SELECT id
		FROM system_roles
		WHERE name = $1 OR code = $2
		ORDER BY CASE WHEN code = $2 THEN 0 ELSE 1 END, id
		LIMIT 1
	`, role.name, role.code).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("查询角色失败: %w", err)
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO system_roles (name, code, status, sort, is_default, "desc", data_scope)
		VALUES ($1, $2, 1, $3, $4, $5, 1)
		RETURNING id
	`, role.name, role.code, role.sort, role.isDefault, role.desc).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("写入角色失败: %w", err)
	}
	return id, nil
}

func ensurePermission(ctx context.Context, tx pgx.Tx, permission seedPermission, parentID *int32) (int32, error) {
	var id int32
	var err error
	if permission.routeName != nil && *permission.routeName != "" {
		err = tx.QueryRow(ctx, `
			SELECT id
			FROM system_permissions
			WHERE type = $1 AND route_name = $2
			ORDER BY id
			LIMIT 1
		`, permission.typ, *permission.routeName).Scan(&id)
	} else if permission.perm != nil && *permission.perm != "" {
		err = tx.QueryRow(ctx, `
			SELECT id
			FROM system_permissions
			WHERE type = $1 AND perm = $2
			ORDER BY id
			LIMIT 1
		`, permission.typ, *permission.perm).Scan(&id)
	} else {
		err = tx.QueryRow(ctx, `
			SELECT id
			FROM system_permissions
			WHERE type = $1
			  AND name = $2
			  AND parent_id IS NOT DISTINCT FROM $3
			ORDER BY id
			LIMIT 1
		`, permission.typ, permission.name, parentID).Scan(&id)
	}
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("查询权限失败: %w", err)
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO system_permissions (
			name, type, route_name, route_path, component, sort, visible, icon,
			redirect, perm, keep_alive, always_show, params, "desc", parent_id
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, '[]'::jsonb, NULL, $13)
		RETURNING id
	`,
		permission.name,
		permission.typ,
		permission.routeName,
		permission.routePath,
		permission.component,
		permission.sort,
		permission.visible,
		permission.icon,
		permission.redirect,
		permission.perm,
		permission.keepAlive,
		permission.alwaysShow,
		parentID,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("写入权限失败: %w", err)
	}
	return id, nil
}

func ensureUser(ctx context.Context, tx pgx.Tx, user seedUser, deptID int32) (int32, error) {
	var id int32
	err := tx.QueryRow(ctx, `SELECT id FROM system_users WHERE username = $1 LIMIT 1`, user.username).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("查询用户失败: %w", err)
	}
	hashedPassword, err := auth.HashPassword(user.password)
	if err != nil {
		return 0, fmt.Errorf("生成种子用户密码失败: %w", err)
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO system_users (
			username, password, name, name_pinyin, name_pinyin_initials, email, mobile,
			avatar, gender, is_active, is_superuser, is_staff, dept_id, first_name, last_name
		)
		VALUES ($1, $2, $3, $4, $5, NULL, $6, 'avatar/default.png', 0, 1, $7, $8, $9, '', '')
		RETURNING id
	`,
		user.username,
		hashedPassword,
		user.name,
		user.pinyin,
		user.pinyinInitials,
		user.mobile,
		user.isSuperuser,
		user.isStaff,
		deptID,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("写入用户失败: %w", err)
	}
	return id, nil
}

func ensureUserRole(ctx context.Context, tx pgx.Tx, userID, roleID int32) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO system_users_to_system_roles (users_id, roles_id)
		VALUES ($1, $2)
		ON CONFLICT (users_id, roles_id) DO NOTHING
	`, userID, roleID)
	if err != nil {
		return fmt.Errorf("写入用户角色关联失败: %w", err)
	}
	return nil
}

func ensureRolePermission(ctx context.Context, tx pgx.Tx, roleID, permissionID int32) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO system_roles_to_system_permissions (roles_id, permissions_id)
		VALUES ($1, $2)
		ON CONFLICT (roles_id, permissions_id) DO NOTHING
	`, roleID, permissionID)
	if err != nil {
		return fmt.Errorf("写入角色权限关联失败: %w", err)
	}
	return nil
}

func seedPermissions() []seedPermission {
	routeName := func(value string) *string { return &value }
	routePath := func(value string) *string { return &value }
	component := func(value string) *string { return &value }
	icon := func(value string) *string { return &value }
	redirect := func(value string) *string { return &value }
	keepAlive := func(value bool) *bool { return &value }
	alwaysShow := func(value bool) *bool { return &value }
	return []seedPermission{
		{
			key: "system", name: "系统管理", typ: "CATALOG",
			routeName: routeName("System"), routePath: routePath("/system"),
			component: component("Layout"), sort: 1, visible: 1,
			icon: icon("settings"), redirect: redirect("/system/user"),
			alwaysShow: alwaysShow(true),
		},
		{
			key: "user", parentKey: "system", name: "用户管理", typ: "MENU",
			routeName: routeName("User"), routePath: routePath("user"),
			component: component("system/user/index"), sort: 1, visible: 1,
			icon: icon("user"), keepAlive: keepAlive(true),
		},
		{
			key: "role", parentKey: "system", name: "角色管理", typ: "MENU",
			routeName: routeName("Role"), routePath: routePath("role"),
			component: component("system/role/index"), sort: 2, visible: 1,
			icon: icon("role"), keepAlive: keepAlive(true),
		},
		{
			key: "menu", parentKey: "system", name: "菜单管理", typ: "MENU",
			routeName: routeName("Menu"), routePath: routePath("menu"),
			component: component("system/menu/index"), sort: 3, visible: 1,
			icon: icon("menu"), keepAlive: keepAlive(true),
		},
		{
			key: "dept", parentKey: "system", name: "部门管理", typ: "MENU",
			routeName: routeName("Dept"), routePath: routePath("dept"),
			component: component("system/dept/index"), sort: 4, visible: 1,
			icon: icon("tree"), keepAlive: keepAlive(true),
		},
		{
			key: "notice", parentKey: "system", name: "通知公告", typ: "MENU",
			routeName: routeName("Notice"), routePath: routePath("notice"),
			component: component("system/notice/index"), sort: 5, visible: 1,
			icon: icon("notification"), keepAlive: keepAlive(true),
		},
		{
			key: "log", parentKey: "system", name: "日志管理", typ: "MENU",
			routeName: routeName("Log"), routePath: routePath("log"),
			component: component("system/log/index"), sort: 6, visible: 1,
			icon: icon("scroll-text"), keepAlive: keepAlive(true),
		},
		{
			key: "doc", name: "平台文档", typ: "CATALOG",
			routeName: routeName("Doc"), routePath: routePath("/doc"),
			component: component("Layout"), sort: 90, visible: 1,
			icon: icon("file-text"), redirect: redirect("/doc/internal-doc"),
			alwaysShow: alwaysShow(true),
		},
		{
			key: "doc-internal", parentKey: "doc", name: "平台文档(内嵌)", typ: "MENU",
			routeName: routeName("DocInternal"), routePath: routePath("internal-doc"),
			component: component("doc/internal-doc"), sort: 1, visible: 1,
			icon: icon("file-text"), keepAlive: keepAlive(true),
		},
	}
}
