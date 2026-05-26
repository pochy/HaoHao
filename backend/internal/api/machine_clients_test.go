package api

import (
	"testing"

	"example.com/haohao/backend/internal/service"
)

func TestCanManageMachineClients(t *testing.T) {
	tests := []struct {
		name              string
		roles             []string
		activeTenantRoles []string
		want              bool
	}{
		{name: "machine client admin", roles: []string{"machine_client_admin"}, want: true},
		{name: "platform superadmin", roles: []string{"platform_system_superadmin"}, want: true},
		{name: "platform admin", roles: []string{"platform_system_admin"}, want: true},
		{name: "tenant admin only", activeTenantRoles: []string{"tenant_admin"}, want: false},
		{name: "no roles", roles: nil, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			authCtx := service.AuthContext{Roles: tt.roles}
			if len(tt.activeTenantRoles) > 0 {
				authCtx.ActiveTenant = &service.TenantAccess{Roles: tt.activeTenantRoles}
			}
			if got := canManageMachineClients(authCtx); got != tt.want {
				t.Fatalf("canManageMachineClients() = %v, want %v", got, tt.want)
			}
		})
	}
}
