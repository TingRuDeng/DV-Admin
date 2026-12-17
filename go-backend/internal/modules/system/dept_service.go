package system

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/jackc/pgx/v5"
)

type DeptCreateInput struct {
	Name     string
	Status   int32
	Sort     int32
	ParentID *int32
}

type DeptUpdateInput struct {
	Name      *string
	Status    *int32
	Sort      *int32
	ParentID  *int32
	ParentSet bool
}

func escapeLikePattern(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(value)
}

func deptOutFromRow(row sqlcgen.SystemDepartment) DeptOut {
	return DeptOut{
		ID:         row.ID,
		Name:       row.Name,
		Status:     row.Status,
		Sort:       row.Sort,
		ParentID:   row.ParentID,
		CreateTime: timestampValue(row.CreatedAt),
		UpdateTime: timestampValue(row.UpdatedAt),
	}
}

func (s *Service) ListDepartments(
	ctx context.Context,
	search string,
	status *int32,
) ([]DeptTree, error) {
	statusParam := int32(-1)
	if status != nil {
		statusParam = *status
	}
	rows, err := s.queries.ListDepartmentsFiltered(ctx, sqlcgen.ListDepartmentsFilteredParams{
		Column1: escapeLikePattern(search),
		Column2: statusParam,
	})
	if err != nil {
		return nil, err
	}
	departments := make([]DeptOut, 0, len(rows))
	for _, row := range rows {
		departments = append(departments, deptOutFromRow(row))
	}
	return buildDeptTree(departments, nil), nil
}

func buildDeptTree(departments []DeptOut, parentID *int32) []DeptTree {
	tree := make([]DeptTree, 0)
	for _, dept := range departments {
		if !sameOptionalID(dept.ParentID, parentID) {
			continue
		}
		children := buildDeptTree(departments, &dept.ID)
		tree = append(tree, DeptTree{
			DeptOut:  dept,
			Label:    dept.Name,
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

func sameOptionalID(left, right *int32) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func (s *Service) GetDepartment(ctx context.Context, id int32) (DeptOut, error) {
	row, err := s.queries.GetDepartmentByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DeptOut{}, notFoundError("部门不存在")
		}
		return DeptOut{}, err
	}
	return deptOutFromRow(row), nil
}

func (s *Service) CreateDepartment(ctx context.Context, input DeptCreateInput) (DeptOut, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return DeptOut{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	if err := queries.LockDepartmentTree(ctx); err != nil {
		return DeptOut{}, err
	}
	if input.ParentID != nil {
		exists, err := queries.DepartmentExists(ctx, *input.ParentID)
		if err != nil {
			return DeptOut{}, err
		}
		if !exists {
			return DeptOut{}, validationError("父部门不存在")
		}
	}
	row, err := queries.InsertDepartment(ctx, sqlcgen.InsertDepartmentParams{
		Name:     input.Name,
		Status:   input.Status,
		Sort:     input.Sort,
		ParentID: input.ParentID,
	})
	if err != nil {
		return DeptOut{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DeptOut{}, err
	}
	return deptOutFromRow(row), nil
}

func (s *Service) UpdateDepartment(ctx context.Context, id int32, input DeptUpdateInput) (DeptOut, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return DeptOut{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	if err := queries.LockDepartmentTree(ctx); err != nil {
		return DeptOut{}, err
	}
	current, err := queries.LockDepartmentByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DeptOut{}, notFoundError("部门不存在")
		}
		return DeptOut{}, err
	}
	finalParent := current.ParentID
	if input.ParentSet {
		if input.ParentID != nil {
			parentID := *input.ParentID
			if parentID == id {
				return DeptOut{}, validationError("不能将自己设为父部门")
			}
			visited := make(map[int32]struct{})
			cursor := &parentID
			for cursor != nil {
				if _, seen := visited[*cursor]; seen {
					return DeptOut{}, validationError("父部门层级存在循环引用")
				}
				visited[*cursor] = struct{}{}
				ancestor, err := queries.GetDepartmentByID(ctx, *cursor)
				if err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return DeptOut{}, validationError("父部门不存在")
					}
					return DeptOut{}, err
				}
				if ancestor.ID == id {
					return DeptOut{}, validationError("不能将子部门设为父部门")
				}
				cursor = ancestor.ParentID
			}
		}
		finalParent = input.ParentID
	}
	finalName := current.Name
	if input.Name != nil {
		finalName = *input.Name
	}
	finalStatus := current.Status
	if input.Status != nil {
		finalStatus = *input.Status
	}
	finalSort := current.Sort
	if input.Sort != nil {
		finalSort = *input.Sort
	}
	updated, err := queries.UpdateDepartment(ctx, sqlcgen.UpdateDepartmentParams{
		ID:       id,
		Name:     finalName,
		Status:   finalStatus,
		Sort:     finalSort,
		ParentID: finalParent,
	})
	if err != nil {
		return DeptOut{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DeptOut{}, err
	}
	return deptOutFromRow(updated), nil
}

func (s *Service) DeleteDepartment(ctx context.Context, id int32) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	if err := queries.LockDepartmentTree(ctx); err != nil {
		return err
	}
	if _, err := queries.LockDepartmentByID(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return notFoundError("部门不存在")
		}
		return err
	}
	children, err := queries.CountDepartmentChildren(ctx, &id)
	if err != nil {
		return err
	}
	if children > 0 {
		return businessError("该部门下存在子部门，无法删除")
	}
	if err := queries.DeleteDepartmentByID(ctx, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) BulkDeleteDepartments(ctx context.Context, ids []int32) error {
	if len(ids) == 0 {
		return nil
	}
	sortedIDs := uniqueSortedIDs(ids)
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	if err := queries.LockDepartmentTree(ctx); err != nil {
		return err
	}
	locked, err := queries.LockDepartmentsByIDs(ctx, sortedIDs)
	if err != nil {
		return err
	}
	if len(locked) != len(sortedIDs) {
		return notFoundError("部门不存在")
	}
	hasOutsideChildren, err := queries.HasDepartmentChildrenOutsideBatch(ctx, sortedIDs)
	if err != nil {
		return err
	}
	if hasOutsideChildren {
		return businessError("该部门下存在子部门，无法删除")
	}
	if err := queries.DetachDepartmentsParents(ctx, sortedIDs); err != nil {
		return err
	}
	if err := queries.DeleteDepartmentsByIDs(ctx, sortedIDs); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) ListDepartmentOptions(ctx context.Context) ([]DeptOption, error) {
	rows, err := s.queries.ListDepartments(ctx)
	if err != nil {
		return nil, err
	}
	departments := make([]DeptOut, 0, len(rows))
	for _, row := range rows {
		if row.Status != 1 {
			continue
		}
		departments = append(departments, deptOutFromRow(row))
	}
	sort.SliceStable(departments, func(left, right int) bool {
		if departments[left].Sort != departments[right].Sort {
			return departments[left].Sort < departments[right].Sort
		}
		return departments[left].ID < departments[right].ID
	})
	options := make([]DeptOption, 0)
	appendDeptOptions(&options, departments, nil, 0)
	return options, nil
}

func appendDeptOptions(
	options *[]DeptOption,
	departments []DeptOut,
	parentID *int32,
	level int,
) {
	for _, dept := range departments {
		if !sameOptionalID(dept.ParentID, parentID) {
			continue
		}
		*options = append(*options, DeptOption{
			Value: dept.ID,
			Label: strings.Repeat("  ", level) + dept.Name,
		})
		appendDeptOptions(options, departments, &dept.ID, level+1)
	}
}
