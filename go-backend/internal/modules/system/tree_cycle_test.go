package system

import "testing"

func TestBuildDeptTreeAndMenuTreeAvoidCycles(t *testing.T) {
	deptA := int32(1)
	deptB := int32(2)
	depts := []DeptOut{
		{ID: deptA, Name: "部门A", ParentID: &deptB},
		{ID: deptB, Name: "部门B", ParentID: &deptA},
	}
	deptTree := buildDeptTree(depts, &deptA)
	if len(deptTree) != 1 || deptTree[0].ID != deptB || len(deptTree[0].Children) != 1 ||
		deptTree[0].Children[0].ID != deptA || len(deptTree[0].Children[0].Children) != 0 {
		t.Fatalf("unexpected dept tree: %#v", deptTree)
	}
	if len(buildDeptTree(depts, nil)) != 0 {
		t.Fatal("cycle should not be mounted as root")
	}

	menuA := int32(1)
	menuB := int32(2)
	menus := []MenuOut{
		{ID: menuA, Name: "菜单A", ParentID: &menuB},
		{ID: menuB, Name: "菜单B", ParentID: &menuA},
	}
	menuTree := buildMenuTree(menus, &menuA)
	if len(menuTree) != 1 || menuTree[0].ID != menuB || len(menuTree[0].Children) != 1 ||
		menuTree[0].Children[0].ID != menuA || len(menuTree[0].Children[0].Children) != 0 {
		t.Fatalf("unexpected menu tree: %#v", menuTree)
	}
	if len(buildMenuTree(menus, nil)) != 0 {
		t.Fatal("cycle should not be mounted as root")
	}
}
