package system

import (
	"encoding/json"
	"time"
)

type PageResult[T any] struct {
	Total      int64 `json:"total"`
	Page       int   `json:"page"`
	PageSize   int   `json:"pageSize"`
	TotalPages int64 `json:"totalPages"`
	List       []T   `json:"list"`
}

// ContractPage 是通知与日志等新接口统一使用的 list/total 分页结构。
type ContractPage[T any] struct {
	List  []T   `json:"list"`
	Total int64 `json:"total"`
}

func newContractPage[T any](list []T, total int64) ContractPage[T] {
	if list == nil {
		list = make([]T, 0)
	}
	return ContractPage[T]{List: list, Total: total}
}

func newPageResult[T any](total int64, page, pageSize int, list []T) PageResult[T] {
	totalPages := int64(0)
	if pageSize > 0 {
		totalPages = (total + int64(pageSize) - 1) / int64(pageSize)
	}
	if list == nil {
		list = make([]T, 0)
	}
	return PageResult[T]{
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
		List:       list,
	}
}

type DeptOut struct {
	ID         int32     `json:"id"`
	Name       string    `json:"name"`
	Status     int32     `json:"status"`
	Sort       int32     `json:"sort"`
	ParentID   *int32    `json:"parentId"`
	CreateTime time.Time `json:"createTime"`
	UpdateTime time.Time `json:"updateTime"`
}

type DeptTree struct {
	DeptOut
	Label    string     `json:"label"`
	Children []DeptTree `json:"children"`
}

type DeptOption struct {
	Value int32  `json:"value"`
	Label string `json:"label"`
}

type MenuOut struct {
	ID         int32           `json:"id"`
	Name       string          `json:"name"`
	Type       string          `json:"type"`
	RouteName  *string         `json:"routeName"`
	RoutePath  *string         `json:"routePath"`
	Component  *string         `json:"component"`
	Sort       int32           `json:"sort"`
	Visible    int32           `json:"visible"`
	Icon       *string         `json:"icon"`
	Redirect   *string         `json:"redirect"`
	Perm       *string         `json:"perm"`
	KeepAlive  *bool           `json:"keepAlive"`
	AlwaysShow *bool           `json:"alwaysShow"`
	Params     json.RawMessage `json:"params"`
	Desc       *string         `json:"desc"`
	ParentID   *int32          `json:"parentId"`
	CreateTime time.Time       `json:"createTime"`
	UpdateTime time.Time       `json:"updateTime"`
}

type MenuTree struct {
	MenuOut
	Label    string     `json:"label"`
	Children []MenuTree `json:"children"`
}

type MenuOption struct {
	ID       int32        `json:"id"`
	Label    string       `json:"label"`
	Children []MenuOption `json:"children,omitempty"`
}

type RoleOut struct {
	ID          int32     `json:"id"`
	Name        string    `json:"name"`
	Code        *string   `json:"code"`
	Status      int32     `json:"status"`
	Sort        int32     `json:"sort"`
	IsDefault   int32     `json:"isDefault"`
	DataScope   int32     `json:"dataScope"`
	DeptIDs     []int32   `json:"deptIds"`
	Desc        string    `json:"desc"`
	Permissions []int32   `json:"permissions"`
	CreateTime  time.Time `json:"createTime"`
	UpdateTime  time.Time `json:"updateTime"`
}

type RoleOption struct {
	ID    int32  `json:"id"`
	Label string `json:"label"`
}

type RoleMenuItem struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

type UserOut struct {
	ID        int32     `json:"id"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	Email     *string   `json:"email"`
	Mobile    *string   `json:"mobile"`
	Avatar    string    `json:"avatar"`
	Gender    int32     `json:"gender"`
	IsActive  int32     `json:"isActive"`
	DeptID    *int32    `json:"deptId"`
	DeptName  *string   `json:"deptName"`
	Roles     []int32   `json:"roles"`
	RoleNames string    `json:"roleNames"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type UserOption struct {
	ID                 int32  `json:"id"`
	Value              int32  `json:"value"`
	Label              string `json:"label"`
	Username           string `json:"username"`
	NamePinyin         string `json:"namePinyin"`
	NamePinyinInitials string `json:"namePinyinInitials"`
}

type UserPermissionsResponse struct {
	Results []int32 `json:"results"`
}

type BatchDeleteSuccessItem struct {
	ObjectID   string `json:"objectId"`
	ObjectName string `json:"objectName"`
}

type BatchDeleteFailure struct {
	ObjectID   string `json:"objectId"`
	ObjectName string `json:"objectName"`
	ErrorCode  string `json:"errorCode"`
	Message    string `json:"message"`
	Retryable  bool   `json:"retryable"`
}

type BatchDeleteResult struct {
	Status         string                   `json:"status"`
	TotalCount     int                      `json:"totalCount"`
	SuccessCount   int                      `json:"successCount"`
	FailedCount    int                      `json:"failedCount"`
	ProcessedCount int                      `json:"processedCount"`
	SuccessItems   []BatchDeleteSuccessItem `json:"successItems"`
	Failures       []BatchDeleteFailure     `json:"failures"`
}
