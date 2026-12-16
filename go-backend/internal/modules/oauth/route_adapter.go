package oauth

import (
	"bytes"
	"encoding/json"
)

type RouteMeta struct {
	Title      string          `json:"title"`
	Icon       string          `json:"icon"`
	Hidden     bool            `json:"hidden"`
	AlwaysShow bool            `json:"alwaysShow"`
	Params     json.RawMessage `json:"params"`
	KeepAlive  bool            `json:"keepAlive"`
}

type RouteVO struct {
	Path      *string   `json:"path"`
	Component string    `json:"component"`
	Name      *string   `json:"name"`
	Redirect  *string   `json:"redirect,omitempty"`
	Meta      RouteMeta `json:"meta"`
	Children  []RouteVO `json:"children,omitempty"`
}

// AdaptRoutes 将领域路由树转换为 FastAPI/Vue 约定的 RouteVO 结构。
func AdaptRoutes(nodes []*RouteNode) []RouteVO {
	result := make([]RouteVO, 0, len(nodes))
	for _, node := range nodes {
		result = append(result, adaptRoute(node))
	}
	return result
}

func adaptRoute(node *RouteNode) RouteVO {
	if node == nil {
		return RouteVO{}
	}
	component := "Layout"
	if node.Component != nil && *node.Component != "" {
		component = *node.Component
	}
	var name *string
	if node.RouteName != nil && *node.RouteName != "" {
		name = node.RouteName
	} else {
		name = node.RoutePath
	}
	icon := ""
	if node.Icon != nil && *node.Icon != "" {
		icon = *node.Icon
	}
	alwaysShow := false
	if node.AlwaysShow != nil {
		alwaysShow = *node.AlwaysShow
	}
	keepAlive := false
	if node.KeepAlive != nil {
		keepAlive = *node.KeepAlive
	}
	vo := RouteVO{
		Path:      node.RoutePath,
		Component: component,
		Name:      name,
		Meta: RouteMeta{
			Title:      node.Name,
			Icon:       icon,
			Hidden:     node.Visible == 0,
			AlwaysShow: alwaysShow,
			Params:     normalizeRouteParams(node.Params),
			KeepAlive:  keepAlive,
		},
	}
	if node.Redirect != nil && *node.Redirect != "" {
		vo.Redirect = node.Redirect
	}
	if len(node.Children) > 0 {
		children := make([]RouteVO, 0, len(node.Children))
		for _, child := range node.Children {
			children = append(children, adaptRoute(child))
		}
		vo.Children = children
	}
	return vo
}

func normalizeRouteParams(raw []byte) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || !json.Valid(trimmed) {
		return json.RawMessage("[]")
	}
	return json.RawMessage(append([]byte(nil), trimmed...))
}
