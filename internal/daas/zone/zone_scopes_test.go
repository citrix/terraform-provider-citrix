// Copyright © 2026. Citrix Systems, Inc.

package zone

import (
	"context"
	"fmt"
	"testing"

	"github.com/citrix/citrix-daas-rest-go/citrixorchestration"
	citrixdaasclient "github.com/citrix/citrix-daas-rest-go/client"
	"github.com/citrix/citrix-daas-rest-go/test"
	"github.com/citrix/terraform-provider-citrix/internal/util"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const customerScopeId = "0d2c0a81-b7ff-4bbb-a53a-6b8d0b1b6d16"

var supportedProductVersion = fmt.Sprintf("%d.%d", util.ScopableZonesProductMajorVersion, util.ScopableZonesProductMinorVersion)
var unsupportedProductVersion = fmt.Sprintf("%d.%d", util.ScopableZonesProductMajorVersion, util.ScopableZonesProductMinorVersion-1)

func TestCheckZoneScopesSupport(t *testing.T) {
	testCases := []struct {
		name             string
		client           *citrixdaasclient.CitrixDaasClient
		expectedSupport  bool
		expectedErrorSub string
	}{
		{
			name:            "unconfigured provider has nothing to validate",
			client:          &citrixdaasclient.CitrixDaasClient{},
			expectedSupport: true,
		},
		{
			name:            "cloud is not version checked",
			client:          newZoneScopesTestClient(false, util.ScopableZonesOnPremOrchestrationApiVersion-1, ""),
			expectedSupport: true,
		},
		{
			name:             "on-premises orchestration version below the minimum is unsupported",
			client:           newZoneScopesTestClient(true, util.ScopableZonesOnPremOrchestrationApiVersion-1, supportedProductVersion),
			expectedSupport:  false,
			expectedErrorSub: "upgrade your DDC Orchestration Service version",
		},
		{
			name:             "on-premises product version below the minimum is unsupported",
			client:           newZoneScopesTestClient(true, util.ScopableZonesOnPremOrchestrationApiVersion, unsupportedProductVersion),
			expectedSupport:  false,
			expectedErrorSub: "upgrade your DDC product version",
		},
		{
			name:            "supported on-premises version",
			client:          newZoneScopesTestClient(true, util.ScopableZonesOnPremOrchestrationApiVersion, supportedProductVersion),
			expectedSupport: true,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var diagnostics diag.Diagnostics

			supported := checkZoneScopesSupport(testCase.client, &diagnostics, "Error managing Zone")

			assert.Equal(t, testCase.expectedSupport, supported)
			if testCase.expectedErrorSub == "" {
				assert.False(t, diagnostics.HasError())
				return
			}

			assert.True(t, diagnostics.HasError())
			assert.Contains(t, diagnostics.Errors()[0].Detail(), testCase.expectedErrorSub)
		})
	}
}

func TestApplyZoneScopes(t *testing.T) {
	ctx := context.Background()
	supportedClient := newZoneScopesTestClient(true, util.ScopableZonesOnPremOrchestrationApiVersion, supportedProductVersion)
	unsupportedClient := newZoneScopesTestClient(true, util.ScopableZonesOnPremOrchestrationApiVersion-1, supportedProductVersion)

	testCases := []struct {
		name           string
		client         *citrixdaasclient.CitrixDaasClient
		planned        types.Set
		expectedScopes []string
		expectedSent   bool
	}{
		{
			name:           "configured scopes are sent",
			client:         supportedClient,
			planned:        newScopeSet(t, ctx, customerScopeId),
			expectedScopes: []string{customerScopeId},
			expectedSent:   true,
		},
		{
			// No scopes has to reach the service as an empty list rather than an absent
			// field, otherwise removing the last scope leaves it assigned to the zone.
			name:           "no scopes is sent as an empty list",
			client:         supportedClient,
			planned:        types.SetNull(types.StringType),
			expectedScopes: []string{},
			expectedSent:   true,
		},
		{
			name:         "scopes are not sent to an on-premises site that predates them",
			client:       unsupportedClient,
			planned:      types.SetNull(types.StringType),
			expectedSent: false,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var body citrixorchestration.EditZoneRequestModel
			var diagnostics diag.Diagnostics

			applyZoneScopes(ctx, testCase.client, &diagnostics, testCase.planned, body.SetScopes)

			assert.False(t, diagnostics.HasError())
			serialized, err := body.ToMap()
			require.NoError(t, err)

			scopes, sent := serialized["Scopes"]
			assert.Equal(t, testCase.expectedSent, sent)
			if testCase.expectedSent {
				assert.Equal(t, testCase.expectedScopes, scopes)
			}
		})
	}
}

func TestRefreshZoneScopes(t *testing.T) {
	testCases := []struct {
		name           string
		remote         []citrixorchestration.ScopeResponseModel
		configured     []string
		expectedScopes []string
	}{
		{
			name:           "site without zone scopes refreshes to null",
			remote:         nil,
			expectedScopes: nil,
		},
		{
			name:           "unconfigured built-in scope is dropped",
			remote:         []citrixorchestration.ScopeResponseModel{newScope(util.AllScopeId, true)},
			expectedScopes: nil,
		},
		{
			name:           "customer scope is kept alongside a dropped built-in scope",
			remote:         []citrixorchestration.ScopeResponseModel{newScope(util.AllScopeId, true), newScope(customerScopeId, false)},
			expectedScopes: []string{customerScopeId},
		},
		{
			name:           "explicitly configured built-in scope is kept",
			remote:         []citrixorchestration.ScopeResponseModel{newScope(util.AnyScopeId, true)},
			configured:     []string{util.AnyScopeId},
			expectedScopes: []string{util.AnyScopeId},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			ctx := context.Background()
			var diagnostics diag.Diagnostics

			zone := newZone("zone-456", "Scoped Zone", "", nil)
			if testCase.remote != nil {
				zone.SetScopes(testCase.remote)
			}

			model := ZoneResourceModel{
				Metadata: util.TypedArrayToObjectList[util.NameValueStringPairModel](ctx, &diagnostics, nil),
				Scopes:   types.SetNull(types.StringType),
			}
			if testCase.configured != nil {
				model.Scopes = newScopeSet(t, ctx, testCase.configured...)
			}

			model = model.RefreshPropertyValues(ctx, &diagnostics, zone, true)

			assert.False(t, diagnostics.HasError())
			assert.Equal(t, testCase.expectedScopes, util.StringSetToStringArray(ctx, &diagnostics, model.Scopes))
		})
	}
}

func newZoneScopesTestClient(onPremises bool, orchestrationApiVersion int32, productVersion string) *citrixdaasclient.CitrixDaasClient {
	client, _ := test.NewTestDaaSClient()
	client.AuthConfig = &citrixdaasclient.AuthenticationConfiguration{OnPremises: onPremises}
	client.ClientConfig.OrchestrationApiVersion = orchestrationApiVersion
	client.ClientConfig.ProductVersion = productVersion
	return client
}

func newScopeSet(t *testing.T, ctx context.Context, scopeIds ...string) types.Set {
	var diagnostics diag.Diagnostics
	scopes := util.StringArrayToStringSet(ctx, &diagnostics, scopeIds)
	require.False(t, diagnostics.HasError())
	return scopes
}

func newScope(scopeId string, isBuiltIn bool) citrixorchestration.ScopeResponseModel {
	scope := citrixorchestration.ScopeResponseModel{}
	scope.SetId(scopeId)
	scope.SetIsBuiltIn(isBuiltIn)
	return scope
}
