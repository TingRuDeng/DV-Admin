package oauth

import "sort"

// RouteNode 是前端无关的权限路由领域节点。
type RouteNode struct {
	ID          int32
	Name        string
	Type        string
	RouteName   *string
	RoutePath   *string
	Component   *string
	Sort        int32
	Visible     int32
	Icon        *string
	Redirect    *string
	Perm        *string
	KeepAlive   *bool
	AlwaysShow  *bool
	Params      []byte
	Description *string
	ParentID    *int32
	Children    []*RouteNode
}

// BuildRouteTree 按权限记录构建稳定排序的树，缺失父节点的节点按 FastAPI 语义跳过。
func BuildRouteTree(records []PermissionRecord) []*RouteNode {
	nodesByID := make(map[int32]*RouteNode, len(records))
	ordered := make([]*RouteNode, 0, len(records))
	for _, record := range records {
		if _, exists := nodesByID[record.ID]; exists {
			continue
		}
		node := &RouteNode{
			ID:          record.ID,
			Name:        record.Name,
			Type:        record.Type,
			RouteName:   record.RouteName,
			RoutePath:   record.RoutePath,
			Component:   record.Component,
			Sort:        record.Sort,
			Visible:     record.Visible,
			Icon:        record.Icon,
			Redirect:    record.Redirect,
			Perm:        record.Perm,
			KeepAlive:   record.KeepAlive,
			AlwaysShow:  record.AlwaysShow,
			Params:      append([]byte(nil), record.Params...),
			Description: record.Description,
			ParentID:    record.ParentID,
			Children:    make([]*RouteNode, 0),
		}
		nodesByID[record.ID] = node
		ordered = append(ordered, node)
	}
	roots := make([]*RouteNode, 0, len(records))
	for _, node := range ordered {
		if node.ParentID == nil {
			roots = append(roots, node)
			continue
		}
		parent, exists := nodesByID[*node.ParentID]
		if !exists {
			continue
		}
		parent.Children = append(parent.Children, node)
	}
	sortRouteNodes(roots)
	return roots
}

func sortRouteNodes(nodes []*RouteNode) {
	sort.SliceStable(nodes, func(left, right int) bool {
		if nodes[left].Sort != nodes[right].Sort {
			return nodes[left].Sort < nodes[right].Sort
		}
		return nodes[left].ID < nodes[right].ID
	})
	for _, node := range nodes {
		if len(node.Children) > 0 {
			sortRouteNodes(node.Children)
		}
	}
}
