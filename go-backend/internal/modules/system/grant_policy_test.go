package system

import "testing"

func int32Pointer(value int32) *int32 { return &value }

func grantRoleSet(ids ...int32) map[int32]struct{} {
	set := make(map[int32]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set
}

func TestGrantPolicyCannotInferAllFromCurrentDepartmentIDs(t *testing.T) {
	role := GrantRole{ID: 1, Permissions: grantRoleSet(1), Scope: 5, Departments: grantRoleSet(10, 20), Active: true}
	actor := GrantSubject{ID: int32Pointer(1), Department: int32Pointer(10), Roles: []GrantRole{role}}
	grant := GrantRole{ID: 2, Permissions: grantRoleSet(1), Scope: 1, Active: true}
	policy, err := NewGrantPolicy(actor, map[int32]*int32{10: nil, 20: nil})
	if err != nil {
		t.Fatalf("NewGrantPolicy() error = %v", err)
	}
	if err := policy.CheckUser(GrantSubject{ID: int32Pointer(2), Department: int32Pointer(20), Roles: []GrantRole{grant}}, false); err == nil {
		t.Fatal("expected GrantDenied for ALL scope outside custom departments")
	}
}

func TestGrantPolicySelfDomainIsBoundToIdentity(t *testing.T) {
	role := GrantRole{ID: 1, Permissions: grantRoleSet(1), Scope: 2, Active: true}
	actor := GrantSubject{ID: int32Pointer(1), Department: int32Pointer(10), Roles: []GrantRole{role}}
	policy, err := NewGrantPolicy(actor, map[int32]*int32{10: nil})
	if err != nil {
		t.Fatalf("NewGrantPolicy() error = %v", err)
	}
	if err := policy.CheckUser(actor, false); err != nil {
		t.Fatalf("self subject should be manageable: %v", err)
	}
	other := GrantSubject{ID: int32Pointer(2), Department: int32Pointer(10), Roles: []GrantRole{role}}
	if err := policy.CheckUser(other, false); err == nil {
		t.Fatal("SELF domain must not include other user in same department")
	}
	if err := policy.CheckUser(GrantSubject{ID: nil, Department: int32Pointer(10)}, true); err == nil {
		t.Fatal("SELF domain must not allow creating a user")
	}
}

func TestGrantPolicyDisabledRolesCannotSupplyAuthority(t *testing.T) {
	role := GrantRole{ID: 1, Permissions: grantRoleSet(1), Scope: 1, Active: false}
	actor := GrantSubject{ID: int32Pointer(1), Department: int32Pointer(10), Roles: []GrantRole{role}}
	policy, err := NewGrantPolicy(actor, map[int32]*int32{10: nil})
	if err != nil {
		t.Fatalf("NewGrantPolicy() error = %v", err)
	}
	if len(policy.Permissions) != 0 {
		t.Fatalf("disabled role permissions = %#v", policy.Permissions)
	}
	if err := policy.CheckUser(actor, false); err == nil {
		t.Fatal("disabled role must not supply authority")
	}
}

func TestGrantPolicyReservedRootIdentityCannotBeDelegated(t *testing.T) {
	actor := GrantSubject{
		ID:         int32Pointer(1),
		Department: int32Pointer(10),
		Roles:      []GrantRole{{ID: 1, Permissions: grantRoleSet(), Scope: 1, Active: true}},
	}
	targetRole := GrantRole{ID: 2, Permissions: grantRoleSet(), Scope: 2, Code: "ROOT", Active: true}
	target := GrantSubject{ID: int32Pointer(2), Department: int32Pointer(10), Roles: []GrantRole{targetRole}}
	policy, err := NewGrantPolicy(actor, map[int32]*int32{10: nil})
	if err != nil {
		t.Fatalf("NewGrantPolicy() error = %v", err)
	}
	if err := policy.CheckUser(target, false); err == nil {
		t.Fatal("ROOT role code must be rejected")
	}
}

func TestGrantPolicyProtectedAndDefaultRoles(t *testing.T) {
	actor := GrantSubject{
		ID:         int32Pointer(1),
		Department: int32Pointer(10),
		Roles:      []GrantRole{{ID: 1, Permissions: grantRoleSet(1), Scope: 1, Active: true}},
	}
	policy, err := NewGrantPolicy(actor, map[int32]*int32{10: nil})
	if err != nil {
		t.Fatalf("NewGrantPolicy() error = %v", err)
	}
	protectedRole := GrantRole{ID: 2, Permissions: grantRoleSet(1), Scope: 1, Name: "Admin", Active: true}
	if err := policy.CheckRole(nil, protectedRole, nil); err == nil {
		t.Fatal("protected role must be rejected")
	}
	defaultRole := GrantRole{ID: 3, Permissions: grantRoleSet(1), Scope: 1, Default: true, Active: true}
	if err := policy.CheckRole(nil, defaultRole, nil); err == nil {
		t.Fatal("default role must be rejected")
	}
}
