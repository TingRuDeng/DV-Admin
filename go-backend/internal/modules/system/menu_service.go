package system

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sort"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/jackc/pgx/v5"
)

type MenuCreateInput struct {
	Name       string
	Type       string
	RouteName  *string
	RoutePath  *string
	Component  *string
	Sort       int32
	Visible    int32
	Icon       *string
	Redirect   *string
	Perm       *string
	KeepAlive  *bool
	AlwaysShow *bool
	Params     json.RawMessage
	Desc       *string
	ParentID   *int32
}

type MenuUpdateInput struct {
	Name         *string
	Type         *string
	RouteName    *string
	RouteNameSet bool
	RoutePath    *string
	RoutePathSet bool
	Component    *string
	ComponentSet bool
	Sort         *int32
	Visible      *int32
	Icon         *string
	IconSet      bool
	Redirect     *string
	RedirectSet  bool
	Perm         *string
	PermSet      bool
	KeepAlive    *bool
	AlwaysShow   *bool
	Params       json.RawMessage
	Desc         *string
	DescSet      bool
	ParentID     *int32
	ParentSet    bool
}

func normalizeMenuParams(raw []byte) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || !json.Valid(trimmed) {
		return json.RawMessage("[]")
	}
	return json.RawMessage(append([]byte(nil), trimmed...))
}

func menuOutFromRow(row sqlcgen.SystemPermission) MenuOut {
	return MenuOut{
		ID:         row.ID,
		Name:       row.Name,
		Type:       row.Type,
		RouteName:  row.RouteName,
		RoutePath:  row.RoutePath,
		Component:  row.Component,
		Sort:       row.Sort,
		Visible:    row.Visible,
		Icon:       row.Icon,
		Redirect:   row.Redirect,
		Perm:       row.Perm,
		KeepAlive:  row.KeepAlive,
		AlwaysShow: row.AlwaysShow,
		Params:     normalizeMenuParams(row.Params),
		Desc:       row.Desc,
		ParentID:   row.ParentID,
		CreateTime: timestampValue(row.CreatedAt),
		UpdateTime: timestampValue(row.UpdatedAt),
	}
}

func (s *Service) ListMenus(ctx context.Context) ([]MenuTree, error) {
	rows, err := s.queries.ListMenus(ctx)
	if err != nil {
		return nil, err
	}
	menus := make([]MenuOut, 0, len(rows))
	for _, row := range rows {
		menus = append(menus, menuOutFromRow(row))
	}
	return buildMenuTree(menus, nil), nil
}

func buildMenuTree(menus []MenuOut, parentID *int32) []MenuTree {
	return buildMenuTreeWithAncestors(menus, parentID, make(map[int32]struct{}))
}

func buildMenuTreeWithAncestors(
	menus []MenuOut,
	parentID *int32,
	ancestors map[int32]struct{},
) []MenuTree {
	tree := make([]MenuTree, 0)
	for _, menu := range menus {
		if !sameOptionalID(menu.ParentID, parentID) {
			continue
		}
		if _, seen := ancestors[menu.ID]; seen {
			continue
		}
		ancestors[menu.ID] = struct{}{}
		children := buildMenuTreeWithAncestors(menus, &menu.ID, ancestors)
		delete(ancestors, menu.ID)
		tree = append(tree, MenuTree{
			MenuOut:  menu,
			Label:    menu.Name,
			Children: children,
		})
	}
	sort.SliceStable(tree, func(left, right int) bool {
		if tree[left].Sort != tree[right].Sort {
			return tree[left].Sort < tree[right].Sort
		}
		return tree[left].ID < tree[right].ID
	})
	return tree
}

func (s *Service) GetMenu(ctx context.Context, id int32) (MenuOut, error) {
	row, err := s.queries.GetMenuByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MenuOut{}, notFoundError("菜单不存在")
		}
		return MenuOut{}, err
	}
	return menuOutFromRow(row), nil
}

func (s *Service) CreateMenu(ctx context.Context, input MenuCreateInput) (MenuOut, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return MenuOut{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	if err := queries.LockMenuTree(ctx); err != nil {
		return MenuOut{}, err
	}
	if input.ParentID != nil {
		exists, err := queries.MenuExists(ctx, *input.ParentID)
		if err != nil {
			return MenuOut{}, err
		}
		if !exists {
			return MenuOut{}, validationError("父菜单不存在")
		}
	}
	row, err := queries.InsertMenu(ctx, sqlcgen.InsertMenuParams{
		Name:       input.Name,
		Type:       input.Type,
		RouteName:  input.RouteName,
		RoutePath:  input.RoutePath,
		Component:  input.Component,
		Sort:       input.Sort,
		Visible:    input.Visible,
		Icon:       input.Icon,
		Redirect:   input.Redirect,
		Perm:       input.Perm,
		KeepAlive:  input.KeepAlive,
		AlwaysShow: input.AlwaysShow,
		Params:     normalizeMenuParams(input.Params),
		Desc:       input.Desc,
		ParentID:   input.ParentID,
	})
	if err != nil {
		return MenuOut{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MenuOut{}, err
	}
	s.bumpGlobalVersion(ctx)
	return menuOutFromRow(row), nil
}

func (s *Service) UpdateMenu(ctx context.Context, id int32, input MenuUpdateInput) (MenuOut, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return MenuOut{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	if err := queries.LockMenuTree(ctx); err != nil {
		return MenuOut{}, err
	}
	current, err := queries.LockMenuByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MenuOut{}, notFoundError("菜单不存在")
		}
		return MenuOut{}, err
	}
	finalParent := current.ParentID
	if input.ParentSet {
		if input.ParentID != nil {
			parentID := *input.ParentID
			if parentID == id {
				return MenuOut{}, validationError("不能将自己设为父菜单")
			}
			visited := make(map[int32]struct{})
			cursor := &parentID
			for cursor != nil {
				if _, seen := visited[*cursor]; seen {
					return MenuOut{}, validationError("父菜单层级存在循环引用")
				}
				visited[*cursor] = struct{}{}
				ancestor, err := queries.GetMenuByID(ctx, *cursor)
				if err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return MenuOut{}, validationError("父菜单不存在")
					}
					return MenuOut{}, err
				}
				if ancestor.ID == id {
					return MenuOut{}, validationError("不能将子菜单设为父菜单")
				}
				cursor = ancestor.ParentID
			}
		}
		finalParent = input.ParentID
	}
	params := normalizeMenuParams(current.Params)
	if len(input.Params) > 0 {
		params = normalizeMenuParams(input.Params)
	}
	update := sqlcgen.UpdateMenuParams{
		ID:         id,
		Name:       current.Name,
		Type:       current.Type,
		RouteName:  current.RouteName,
		RoutePath:  current.RoutePath,
		Component:  current.Component,
		Sort:       current.Sort,
		Visible:    current.Visible,
		Icon:       current.Icon,
		Redirect:   current.Redirect,
		Perm:       current.Perm,
		KeepAlive:  current.KeepAlive,
		AlwaysShow: current.AlwaysShow,
		Params:     params,
		Desc:       current.Desc,
		ParentID:   finalParent,
	}
	if input.Name != nil {
		update.Name = *input.Name
	}
	if input.Type != nil {
		update.Type = *input.Type
	}
	if input.RouteNameSet {
		update.RouteName = input.RouteName
	}
	if input.RoutePathSet {
		update.RoutePath = input.RoutePath
	}
	if input.ComponentSet {
		update.Component = input.Component
	}
	if input.Sort != nil {
		update.Sort = *input.Sort
	}
	if input.Visible != nil {
		update.Visible = *input.Visible
	}
	if input.IconSet {
		update.Icon = input.Icon
	}
	if input.RedirectSet {
		update.Redirect = input.Redirect
	}
	if input.PermSet {
		update.Perm = input.Perm
	}
	if input.KeepAlive != nil {
		update.KeepAlive = input.KeepAlive
	}
	if input.AlwaysShow != nil {
		update.AlwaysShow = input.AlwaysShow
	}
	if input.DescSet {
		update.Desc = input.Desc
	}
	row, err := queries.UpdateMenu(ctx, update)
	if err != nil {
		return MenuOut{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MenuOut{}, err
	}
	s.bumpGlobalVersion(ctx)
	return menuOutFromRow(row), nil
}

func (s *Service) DeleteMenu(ctx context.Context, id int32) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	if err := queries.LockMenuTree(ctx); err != nil {
		return err
	}
	if _, err := queries.LockMenuByID(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return notFoundError("菜单不存在")
		}
		return err
	}
	children, err := queries.CountMenuChildren(ctx, &id)
	if err != nil {
		return err
	}
	if children > 0 {
		return businessError("该菜单下存在子菜单，无法删除")
	}
	if err := queries.DeleteMenuByID(ctx, id); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.bumpGlobalVersion(ctx)
	return nil
}

func (s *Service) ListMenuOptions(ctx context.Context) ([]MenuOption, error) {
	rows, err := s.queries.ListMenus(ctx)
	if err != nil {
		return nil, err
	}
	menus := make([]MenuOut, 0, len(rows))
	for _, row := range rows {
		menus = append(menus, menuOutFromRow(row))
	}
	return buildMenuOptions(menus, nil), nil
}

func buildMenuOptions(menus []MenuOut, parentID *int32) []MenuOption {
	sortedMenus := append([]MenuOut(nil), menus...)
	sort.SliceStable(sortedMenus, func(left, right int) bool {
		if sortedMenus[left].Sort != sortedMenus[right].Sort {
			return sortedMenus[left].Sort < sortedMenus[right].Sort
		}
		return sortedMenus[left].ID < sortedMenus[right].ID
	})
	options := make([]MenuOption, 0)
	for _, menu := range sortedMenus {
		if !sameOptionalID(menu.ParentID, parentID) {
			continue
		}
		option := MenuOption{ID: menu.ID, Label: menu.Name}
		children := buildMenuOptions(sortedMenus, &menu.ID)
		if len(children) > 0 {
			option.Children = children
		}
		options = append(options, option)
	}
	return options
}
