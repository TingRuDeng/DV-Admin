package system

import "strings"

var protectedRoleIdentifiers = map[string]struct{}{
	"root":          {},
	"admin":         {},
	"superadmin":    {},
	"administrator": {},
	"超级管理员":         {},
	"系统管理员":         {},
}

type GrantRole struct {
	ID          int32
	Permissions map[int32]struct{}
	Scope       int32
	Departments map[int32]struct{}
	Name        string
	Code        string
	Default     bool
	Active      bool
}

type GrantSubject struct {
	ID         *int32
	Department *int32
	Roles      []GrantRole
	Superuser  bool
}

type GrantDomain struct {
	All         bool
	Departments map[int32]struct{}
	SelfOnly    bool
}

func (d GrantDomain) Contains(actor, target GrantSubject) bool {
	if d.All {
		return true
	}
	if target.Department != nil {
		if _, ok := d.Departments[*target.Department]; ok {
			return true
		}
	}
	return d.SelfOnly && actor.ID != nil && target.ID != nil && *actor.ID == *target.ID
}

type GrantDeniedError struct {
	Message string
}

func (e *GrantDeniedError) Error() string {
	return e.Message
}

func newGrantDenied(message string) error {
	return &GrantDeniedError{Message: message}
}

func grantProtected(role GrantRole) bool {
	for _, value := range []string{role.Name, role.Code} {
		if _, ok := protectedRoleIdentifiers[strings.ToLower(strings.TrimSpace(value))]; ok {
			return true
		}
	}
	return false
}

func isProtectedRoleValues(name string, code *string) bool {
	if _, ok := protectedRoleIdentifiers[strings.ToLower(strings.TrimSpace(name))]; ok {
		return true
	}
	if code != nil {
		_, ok := protectedRoleIdentifiers[strings.ToLower(strings.TrimSpace(*code))]
		return ok
	}
	return false
}

type GrantPolicy struct {
	Actor       GrantSubject
	Parents     map[int32]*int32
	Permissions map[int32]struct{}
	Domain      GrantDomain
}

func NewGrantPolicy(actor GrantSubject, parents map[int32]*int32) (*GrantPolicy, error) {
	policy := &GrantPolicy{
		Actor:   actor,
		Parents: parents,
	}
	activeRoles := make([]GrantRole, 0, len(actor.Roles))
	for _, role := range actor.Roles {
		if role.Active {
			activeRoles = append(activeRoles, role)
		}
	}
	policy.Permissions = grantPermissionUnion(activeRoles)
	domain, err := policy.DomainFor(actor, true)
	if err != nil {
		return nil, err
	}
	policy.Domain = domain
	return policy, nil
}

func grantPermissionUnion(roles []GrantRole) map[int32]struct{} {
	permissions := make(map[int32]struct{})
	for _, role := range roles {
		for id := range role.Permissions {
			permissions[id] = struct{}{}
		}
	}
	return permissions
}

func grantSubset(subset, superset map[int32]struct{}) bool {
	for id := range subset {
		if _, ok := superset[id]; !ok {
			return false
		}
	}
	return true
}

func (p *GrantPolicy) DomainFor(user GrantSubject, activeOnly bool) (GrantDomain, error) {
	departments := make(map[int32]struct{})
	includeSelf := false
	for _, role := range user.Roles {
		if activeOnly && !role.Active {
			continue
		}
		switch role.Scope {
		case 1:
			return GrantDomain{All: true}, nil
		case 2:
			includeSelf = true
		case 3:
			if user.Department != nil {
				departments[*user.Department] = struct{}{}
			}
		case 4:
			if user.Department != nil {
				descendants := map[int32]struct{}{*user.Department: {}}
				for {
					children := make(map[int32]struct{})
					for child, parent := range p.Parents {
						if parent == nil {
							continue
						}
						if _, ok := descendants[*parent]; ok {
							children[child] = struct{}{}
						}
					}
					expanded := make(map[int32]struct{}, len(descendants)+len(children))
					for id := range descendants {
						expanded[id] = struct{}{}
					}
					for id := range children {
						expanded[id] = struct{}{}
					}
					if len(expanded) == len(descendants) {
						break
					}
					descendants = expanded
				}
				for id := range descendants {
					departments[id] = struct{}{}
				}
			}
		case 5:
			for id := range role.Departments {
				departments[id] = struct{}{}
			}
		default:
			return GrantDomain{}, newGrantDenied("角色数据范围无效")
		}
	}
	return GrantDomain{Departments: departments, SelfOnly: includeSelf}, nil
}

func (p *GrantPolicy) CheckUser(target GrantSubject, creating bool) error {
	if p.Actor.Superuser {
		return nil
	}
	if target.Superuser || !p.Domain.Contains(p.Actor, target) {
		return newGrantDenied("目标用户超出可管理范围")
	}
	for _, role := range target.Roles {
		if strings.EqualFold(strings.TrimSpace(role.Code), "root") {
			return newGrantDenied("不能授予超级管理员身份标识")
		}
	}
	if !grantSubset(grantPermissionUnion(target.Roles), p.Permissions) {
		return newGrantDenied("不能管理或授予操作者未拥有的权限")
	}
	granted, err := p.DomainFor(target, false)
	if err != nil {
		return err
	}
	if p.Domain.All {
		return nil
	}
	if granted.All || !grantSubset(granted.Departments, p.Domain.Departments) {
		return newGrantDenied("角色数据范围超出操作者范围")
	}
	if granted.SelfOnly && !p.Domain.Contains(p.Actor, target) {
		return newGrantDenied("角色自身数据范围超出操作者范围")
	}
	if creating {
		if target.Department == nil {
			return newGrantDenied("目标部门超出操作者范围")
		}
		if _, ok := p.Domain.Departments[*target.Department]; !ok {
			return newGrantDenied("目标部门超出操作者范围")
		}
	}
	return nil
}

func (p *GrantPolicy) CheckRole(oldRole *GrantRole, newRole GrantRole, holders []GrantSubject) error {
	if p.Actor.Superuser {
		return nil
	}
	if newRole.Default || (oldRole != nil && oldRole.Default) {
		return newGrantDenied("全局默认角色必须由超级管理员管理")
	}
	for _, role := range []*GrantRole{oldRole, &newRole} {
		if role == nil {
			continue
		}
		if grantProtected(*role) || !grantSubset(role.Permissions, p.Permissions) {
			return newGrantDenied("角色权限超出操作者范围")
		}
	}
	if len(holders) == 0 {
		for _, role := range []*GrantRole{oldRole, &newRole} {
			if role == nil {
				continue
			}
			actor := p.Actor
			actor.Roles = []GrantRole{*role}
			if err := p.CheckUser(actor, false); err != nil {
				return err
			}
		}
	}
	for _, holder := range holders {
		if err := p.CheckUser(holder, false); err != nil {
			return err
		}
		updatedRoles := make([]GrantRole, 0, len(holder.Roles))
		for _, role := range holder.Roles {
			if role.ID == newRole.ID {
				updatedRoles = append(updatedRoles, newRole)
			} else {
				updatedRoles = append(updatedRoles, role)
			}
		}
		updated := holder
		updated.Roles = updatedRoles
		if err := p.CheckUser(updated, false); err != nil {
			return err
		}
	}
	return nil
}
