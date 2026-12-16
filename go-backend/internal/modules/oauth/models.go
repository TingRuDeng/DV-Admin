package oauth

import "time"

type User struct {
	ID          int32
	Username    string
	Password    string
	Name        string
	Email       *string
	Mobile      *string
	Avatar      string
	Gender      int32
	IsActive    int32
	IsSuperuser bool
	IsStaff     bool
	DeptID      *int32
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Role struct {
	ID     int32
	Name   string
	Code   *string
	Status int32
	Sort   int32
}

type PermissionRecord struct {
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
}

type LoginResult struct {
	AccessToken      string `json:"accessToken"`
	RefreshToken     string `json:"refreshToken"`
	TokenType        string `json:"tokenType"`
	ExpiresIn        int64  `json:"expiresIn"`
	RefreshExpiresIn int64  `json:"refreshExpiresIn"`
}

type UserInfo struct {
	ID        int32     `json:"id"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Mobile    string    `json:"mobile"`
	Avatar    string    `json:"avatar"`
	Gender    int32     `json:"gender"`
	IsActive  int32     `json:"isActive"`
	DeptID    *int32    `json:"deptId"`
	DeptName  string    `json:"deptName"`
	RoleNames string    `json:"roleNames"`
	Roles     []string  `json:"roles"`
	Perms     []string  `json:"perms"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
