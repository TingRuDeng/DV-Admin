package oauth

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestBuildRouteTreeSortsAndSkipsMissingParents(t *testing.T) {
	routeName := func(value string) *string { return &value }
	routePath := func(value string) *string { return &value }
	component := func(value string) *string { return &value }
	parentID := func(value int32) *int32 { return &value }
	records := []PermissionRecord{
		{ID: 4, Name: "角色", Type: "MENU", RouteName: routeName("Role"), RoutePath: routePath("role"), Component: component("system/role/index"), Sort: 2, Visible: 1, ParentID: parentID(1)},
		{ID: 2, Name: "用户", Type: "MENU", RouteName: routeName("User"), RoutePath: routePath("user"), Component: component("system/user/index"), Sort: 1, Visible: 1, ParentID: parentID(1)},
		{ID: 1, Name: "系统管理", Type: "CATALOG", RouteName: routeName("System"), RoutePath: routePath("/system"), Component: component("Layout"), Sort: 2, Visible: 1},
		{ID: 5, Name: "孤立节点", Type: "MENU", RouteName: routeName("Orphan"), RoutePath: routePath("orphan"), Sort: 1, Visible: 1, ParentID: parentID(999)},
		{ID: 3, Name: "平台文档", Type: "CATALOG", RouteName: routeName("Doc"), RoutePath: routePath("/doc"), Component: component("Layout"), Sort: 1, Visible: 1},
	}
	tree := BuildRouteTree(records)
	if len(tree) != 2 {
		t.Fatalf("root count = %d, want 2: %#v", len(tree), tree)
	}
	if tree[0].ID != 3 || tree[1].ID != 1 {
		t.Fatalf("roots not sorted: %#v", tree)
	}
	if len(tree[1].Children) != 2 || tree[1].Children[0].ID != 2 || tree[1].Children[1].ID != 4 {
		t.Fatalf("children not sorted: %#v", tree[1].Children)
	}
	if len(tree[0].Children) != 0 {
		t.Fatal("doc catalog should have no children")
	}
}

func TestBuildRouteTreeSkipsCyclicParentEdges(t *testing.T) {
	parentID := func(value int32) *int32 { return &value }
	records := []PermissionRecord{
		{ID: 1, Name: "节点一", Type: "MENU", Sort: 1, Visible: 1, ParentID: parentID(2)},
		{ID: 2, Name: "节点二", Type: "MENU", Sort: 2, Visible: 1, ParentID: parentID(1)},
		{ID: 3, Name: "自环节点", Type: "MENU", Sort: 3, Visible: 1, ParentID: parentID(3)},
	}
	tree := BuildRouteTree(records)
	if len(tree) != 0 {
		t.Fatalf("cyclic edges should not form roots or children: %#v", tree)
	}
}

func TestAdaptRoutesMatchesVueRouteVOContract(t *testing.T) {
	routeName := func(value string) *string { return &value }
	routePath := func(value string) *string { return &value }
	component := func(value string) *string { return &value }
	empty := ""
	icon := "settings"
	redirect := "/system/user"
	keepAlive := true
	alwaysShow := false
	parentID := func(value int32) *int32 { return &value }
	records := []PermissionRecord{
		{
			ID: 1, Name: "系统管理", Type: "CATALOG", RouteName: routeName("System"),
			RoutePath: routePath("/system"), Component: component("Layout"), Sort: 1, Visible: 1,
			Icon: &icon, Redirect: &redirect, KeepAlive: &keepAlive, AlwaysShow: &alwaysShow,
			Params: []byte(`[{"key":"value"}]`),
		},
		{
			ID: 2, Name: "用户管理", Type: "MENU", RouteName: routeName(""),
			RoutePath: routePath("user"), Component: &empty, Sort: 1, Visible: 0,
			Icon: &empty, Params: []byte("null"), ParentID: parentID(1),
		},
		{
			ID: 3, Name: "空组件", Type: "MENU", RouteName: routeName("Empty"),
			RoutePath: routePath("empty"), Component: nil, Sort: 2, Visible: 1,
			Redirect: &empty, Params: nil, ParentID: parentID(1),
		},
	}
	routes := AdaptRoutes(BuildRouteTree(records))
	payload, err := json.Marshal(routes)
	if err != nil {
		t.Fatalf("marshal routes: %v", err)
	}
	var decoded []map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("unmarshal routes: %v", err)
	}
	if len(decoded) != 1 {
		t.Fatalf("root routes = %d", len(decoded))
	}
	root := decoded[0]
	if root["component"] != "Layout" || root["path"] != "/system" || root["name"] != "System" ||
		root["redirect"] != "/system/user" {
		t.Fatalf("unexpected root route: %#v", root)
	}
	meta := root["meta"].(map[string]any)
	wantMetaKeys := map[string]struct{}{
		"title": {}, "icon": {}, "hidden": {}, "alwaysShow": {}, "params": {}, "keepAlive": {},
	}
	if len(meta) != len(wantMetaKeys) {
		t.Fatalf("meta keys = %#v", meta)
	}
	for key := range wantMetaKeys {
		if _, exists := meta[key]; !exists {
			t.Fatalf("meta missing key %s: %#v", key, meta)
		}
	}
	if meta["title"] != "系统管理" || meta["icon"] != "settings" || meta["hidden"] != false ||
		meta["alwaysShow"] != false || meta["keepAlive"] != true {
		t.Fatalf("unexpected meta: %#v", meta)
	}
	params, ok := meta["params"].([]any)
	if !ok || len(params) != 1 {
		t.Fatalf("params = %#v", meta["params"])
	}
	children := root["children"].([]any)
	if len(children) != 2 {
		t.Fatalf("children = %#v", children)
	}
	child := children[0].(map[string]any)
	if child["name"] != "user" {
		t.Fatalf("empty route name should fall back to route path: %#v", child)
	}
	if child["component"] != "Layout" {
		t.Fatalf("empty component should fall back to Layout: %#v", child)
	}
	if _, hasChildren := child["children"]; hasChildren {
		t.Fatalf("empty children must be omitted: %#v", child)
	}
	if _, hasRedirect := child["redirect"]; hasRedirect {
		t.Fatalf("empty redirect must be omitted: %#v", child)
	}
	childMeta := child["meta"].(map[string]any)
	if childMeta["hidden"] != true || childMeta["icon"] != "" {
		t.Fatalf("unexpected child meta: %#v", childMeta)
	}
	if params, ok := childMeta["params"].([]any); !ok || len(params) != 0 {
		t.Fatalf("null params should normalize to []: %#v", childMeta["params"])
	}
	second := children[1].(map[string]any)
	if second["component"] != "Layout" {
		t.Fatalf("nil component should fall back to Layout: %#v", second)
	}
	if _, hasRedirect := second["redirect"]; hasRedirect {
		t.Fatal("empty redirect should be omitted")
	}
	if empty := AdaptRoutes(nil); empty == nil || !reflect.DeepEqual(empty, []RouteVO{}) {
		t.Fatal("nil nodes should yield empty slice")
	}
}
