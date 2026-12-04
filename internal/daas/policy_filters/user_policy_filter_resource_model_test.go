// Copyright © 2026. Citrix Systems, Inc.

package policy_filters

import (
	"context"
	"testing"

	"github.com/citrix/citrix-daas-rest-go/citrixorchestration"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newIdentityUser(samName, principalName, sid, oid string) citrixorchestration.IdentityUserResponseModel {
	user := citrixorchestration.IdentityUserResponseModel{}
	user.SetSamName(samName)
	user.SetPrincipalName(principalName)
	user.SetSid(sid)
	user.SetOid(oid)
	return user
}

func TestFindUserFilterSid(t *testing.T) {
	t.Parallel()

	const sid = "S-1-5-21-2403217366-3371035555-1309443259-1105"
	const oid = "OID:/azuread/5a4c8b6e-1f2d-4e3a-9b7c-0d1e2f3a4b5c"

	tests := []struct {
		name          string
		user          string
		identityUsers []citrixorchestration.IdentityUserResponseModel
		expected      string
		expectErr     string
	}{
		{
			name:          "SAM name resolves to SID",
			user:          `ADPROD\Citrix Admins`,
			identityUsers: []citrixorchestration.IdentityUserResponseModel{newIdentityUser(`ADPROD\Citrix Admins`, "", sid, "")},
			expected:      sid,
		},
		{
			name:          "SAM name match ignores case",
			user:          `adprod\citrix admins`,
			identityUsers: []citrixorchestration.IdentityUserResponseModel{newIdentityUser(`ADPROD\Citrix Admins`, "", sid, "")},
			expected:      sid,
		},
		{
			name:          "UPN resolves to SID",
			user:          "admin@adprod.example.com",
			identityUsers: []citrixorchestration.IdentityUserResponseModel{newIdentityUser(`ADPROD\admin`, "admin@adprod.example.com", sid, "")},
			expected:      sid,
		},
		{
			name:          "Entra ID only user resolves to OID",
			user:          "admin@example.onmicrosoft.com",
			identityUsers: []citrixorchestration.IdentityUserResponseModel{newIdentityUser("", "admin@example.onmicrosoft.com", "", oid)},
			expected:      oid,
		},
		{
			name: "SID is preferred over OID across duplicate entries",
			user: "admin@adprod.example.com",
			identityUsers: []citrixorchestration.IdentityUserResponseModel{
				newIdentityUser("", "admin@adprod.example.com", "", oid),
				newIdentityUser(`ADPROD\admin`, "admin@adprod.example.com", sid, ""),
			},
			expected: sid,
		},
		{
			name:          "other users are ignored",
			user:          `ADPROD\admin`,
			identityUsers: []citrixorchestration.IdentityUserResponseModel{newIdentityUser(`ADPROD\someone`, "", sid, "")},
			expectErr:     `user ADPROD\admin could not be found`,
		},
		{
			name:          "no identity results",
			user:          `ADPROD\admin`,
			identityUsers: nil,
			expectErr:     `user ADPROD\admin could not be found`,
		},
		{
			name:          "user without SID or OID",
			user:          `ADPROD\admin`,
			identityUsers: []citrixorchestration.IdentityUserResponseModel{newIdentityUser(`ADPROD\admin`, "", "", "")},
			expectErr:     `user ADPROD\admin has neither a SID nor an Entra ID OID`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result, err := findUserFilterSid(tc.user, tc.identityUsers)

			if tc.expectErr != "" {
				require.EqualError(t, err, tc.expectErr)
				assert.Empty(t, result)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestResolveUserSid_SkipsLookupWhenNotNeeded(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		filter UserFilterModel
	}{
		{
			name:   "sid already known",
			filter: UserFilterModel{User: types.StringValue(`ADPROD\admin`), UserSid: types.StringValue("S-1-5-21-1-2-3-1105")},
		},
		{
			name:   "sid specified without user",
			filter: UserFilterModel{User: types.StringNull(), UserSid: types.StringValue("S-1-5-21-1-2-3-1105")},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			diagnostics := diag.Diagnostics{}

			// A nil client would panic if a lookup were attempted
			result, err := tc.filter.resolveUserSid(context.Background(), nil, &diagnostics)

			require.NoError(t, err)
			assert.False(t, diagnostics.HasError())
			assert.Equal(t, tc.filter, result)
		})
	}
}

func TestUserFilterModel_GetFilterRequestUsesSid(t *testing.T) {
	t.Parallel()

	filter := UserFilterModel{
		User:    types.StringValue(`ADPROD\admin`),
		UserSid: types.StringValue("S-1-5-21-1-2-3-1105"),
		Allowed: types.BoolValue(true),
		Enabled: types.BoolValue(false),
	}
	diagnostics := diag.Diagnostics{}

	request, err := filter.GetFilterRequest(&diagnostics, "")

	require.NoError(t, err)
	assert.Equal(t, "User", request.GetFilterType())
	assert.Equal(t, "S-1-5-21-1-2-3-1105", request.GetFilterData())
	assert.True(t, request.GetIsAllowed())
	assert.False(t, request.GetIsEnabled())
}
