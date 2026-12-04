// Copyright © 2026. Citrix Systems, Inc.

package cma_catalog

import (
	"context"
	"testing"

	"github.com/citrix/citrix-daas-rest-go/citrixquickdeploy"
	"github.com/citrix/terraform-provider-citrix/internal/util"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// catalogStateWithOnPremConnectivity builds a catalog state whose on_prem_connectivity holds the given domain identity, or a null one when nil.
func catalogStateWithOnPremConnectivity(ctx context.Context, t *testing.T, domainIdentity *util.MachineDomainIdentityModel) CitrixManagedCatalogResourceModel {
	t.Helper()
	var diags diag.Diagnostics

	domainIdentityAttributes, err := util.ResourceAttributeMapFromObject(util.MachineDomainIdentityModel{})
	require.NoError(t, err)
	identity := types.ObjectNull(domainIdentityAttributes)
	if domainIdentity != nil {
		identity = util.TypedObjectToObjectValue(ctx, &diags, *domainIdentity)
	}

	onPremConnectivity := util.TypedObjectToObjectValue(ctx, &diags, OnPremConnectivityModel{
		OnPremNetworkConnectionId: types.StringValue("11111111-2222-3333-4444-555555555555"),
		DomainIdentity:            identity,
	})
	require.False(t, diags.HasError(), "failed to build on_prem_connectivity: %s", diags)

	return CitrixManagedCatalogResourceModel{OnPremConnectivity: onPremConnectivity}
}

func TestGetDeleteCatalogModel(t *testing.T) {
	ctx := context.Background()
	placeholder := "unit-test-placeholder"
	joinAccount := util.MachineDomainIdentityModel{
		Domain:                 types.StringValue("corp.example.com"),
		Ou:                     types.StringNull(),
		ServiceAccountDomain:   types.StringNull(),
		ServiceAccount:         types.StringValue("svc-join"),
		ServiceAccountPassword: types.StringValue(placeholder),
		ServiceAccountId:       types.StringNull(),
	}

	tests := []struct {
		name              string
		state             CitrixManagedCatalogResourceModel
		expectCredentials bool
		expectAccount     string
		expectPassword    string
	}{
		{"domain identity in state", catalogStateWithOnPremConnectivity(ctx, t, &joinAccount), true, "svc-join", placeholder},
		{"on-prem connectivity without domain identity", catalogStateWithOnPremConnectivity(ctx, t, nil), false, "", ""},
		{"no on-prem connectivity", CitrixManagedCatalogResourceModel{}, false, "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diags diag.Diagnostics

			deleteModel, hasCredentials := getDeleteCatalogModel(ctx, &diags, tt.state)

			require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
			assert.Equal(t, tt.expectCredentials, hasCredentials)
			assert.True(t, deleteModel.GetDeleteVm())
			assert.True(t, deleteModel.GetDeleteResourceLocationIfUnused())

			_, accountSet := deleteModel.GetServiceAccountOk()
			_, passwordSet := deleteModel.GetServiceAccountPasswordOk()
			assert.Equal(t, tt.expectCredentials, accountSet)
			assert.Equal(t, tt.expectCredentials, passwordSet)
			assert.Equal(t, tt.expectAccount, deleteModel.GetServiceAccount())
			assert.Equal(t, tt.expectPassword, deleteModel.GetServiceAccountPassword())
		})
	}
}

func TestCatalogDeletionFailureMessage(t *testing.T) {
	const catalogId = "72c27b8b-d7a1-49ce-8c49-efb062b56eed"
	newStatus := func(state citrixquickdeploy.CatalogOverallState, subState citrixquickdeploy.CatalogOverallSubState, details, transactionId string) citrixquickdeploy.CatalogStatusOverview {
		var status citrixquickdeploy.CatalogStatusOverview
		status.SetState(state)
		if subState != "" {
			status.SetSubState(subState)
		}
		if details != "" {
			status.SetCatalogErrorDetails(details)
		}
		if transactionId != "" {
			status.SetTransactionId(transactionId)
		}
		return status
	}

	tests := []struct {
		name          string
		status        citrixquickdeploy.CatalogStatusOverview
		expectContain []string
		expectAbsent  []string
	}{
		{
			name: "credentials rejected",
			status: newStatus(citrixquickdeploy.CATALOGOVERALLSTATE_ERROR, citrixquickdeploy.CATALOGOVERALLSUBSTATE_ERROR_INCORRECT_DOMAIN_CREDENTIALS,
				"The user name or password is incorrect.", "426f72a2-1a5b-4a24-96b0-fffda3f3974d"),
			expectContain: []string{
				"current state: Error (ErrorIncorrectDomainCredentials)",
				"Details: The user name or password is incorrect.",
				"Deletion TransactionId: 426f72a2-1a5b-4a24-96b0-fffda3f3974d",
				"Apply the current service_account_password on its own first",
			},
		},
		{
			name: "credentials missing",
			status: newStatus(citrixquickdeploy.CATALOGOVERALLSTATE_ERROR, citrixquickdeploy.CATALOGOVERALLSUBSTATE_ERROR_DELETION_UNKNOWN,
				"username, domainName, and password must be provided when validating account information", ""),
			expectContain: []string{
				"current state: Error (ErrorDeletionUnknown)",
				"Details: username, domainName, and password must be provided",
			},
			expectAbsent: []string{"Deletion TransactionId", "Apply the current service_account_password"},
		},
		{
			name:          "no details",
			status:        newStatus(citrixquickdeploy.CATALOGOVERALLSTATE_UNKNOWN, "", "", ""),
			expectContain: []string{"Catalog deletion is no longer in progress for catalog ID: " + catalogId + ", current state: Unknown"},
			expectAbsent:  []string{"(", "Details:", "Deletion TransactionId"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			message := catalogDeletionFailureMessage(catalogId, tt.status)

			for _, want := range tt.expectContain {
				assert.Contains(t, message, want)
			}
			for _, unwanted := range tt.expectAbsent {
				assert.NotContains(t, message, unwanted)
			}
		})
	}
}

func TestWithReadBackDomainIdentity(t *testing.T) {
	ctx := context.Background()
	newCatalog := func(domainJoined bool) *citrixquickdeploy.CatalogOverview {
		catalog := &citrixquickdeploy.CatalogOverview{}
		catalog.SetVnetPeeringId("11111111-2222-3333-4444-555555555555")
		catalog.SetDomainJoined(domainJoined)
		catalog.SetDomainName("corp.example.com")
		catalog.SetDomainOU("OU=VDAs,DC=corp,DC=example,DC=com")
		catalog.SetDomainServiceAccount("svc-join")
		return catalog
	}
	placeholder := "unit-test-placeholder"
	configured := util.MachineDomainIdentityModel{
		Domain:                 types.StringValue("corp.example.com"),
		Ou:                     types.StringNull(),
		ServiceAccountDomain:   types.StringNull(),
		ServiceAccount:         types.StringValue("svc-join"),
		ServiceAccountPassword: types.StringValue(placeholder),
		ServiceAccountId:       types.StringNull(),
	}

	tests := []struct {
		name           string
		state          CitrixManagedCatalogResourceModel
		catalog        *citrixquickdeploy.CatalogOverview
		expectIdentity bool
		expectOu       string
		expectPassword string
	}{
		{"imported domain-joined catalog", catalogStateWithOnPremConnectivity(ctx, t, nil), newCatalog(true), true, "OU=VDAs,DC=corp,DC=example,DC=com", ""},
		{"existing domain identity is kept", catalogStateWithOnPremConnectivity(ctx, t, &configured), newCatalog(true), true, "", placeholder},
		{"not domain-joined", catalogStateWithOnPremConnectivity(ctx, t, nil), newCatalog(false), false, "", ""},
		{"no on-prem connectivity", CitrixManagedCatalogResourceModel{}, newCatalog(true), false, "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diags diag.Diagnostics

			refreshed := tt.state.withReadBackDomainIdentity(ctx, &diags, tt.catalog)

			require.False(t, diags.HasError(), "unexpected diagnostics: %s", diags)
			if refreshed.OnPremConnectivity.IsNull() {
				require.False(t, tt.expectIdentity)
				return
			}
			onPrem := util.ObjectValueToTypedObject[OnPremConnectivityModel](ctx, &diags, refreshed.OnPremConnectivity)
			require.Equal(t, !tt.expectIdentity, onPrem.DomainIdentity.IsNull())
			if !tt.expectIdentity {
				return
			}
			identity := util.ObjectValueToTypedObject[util.MachineDomainIdentityModel](ctx, &diags, onPrem.DomainIdentity)
			assert.Equal(t, "corp.example.com", identity.Domain.ValueString())
			assert.Equal(t, "svc-join", identity.ServiceAccount.ValueString())
			assert.Equal(t, tt.expectOu, identity.Ou.ValueString())
			assert.Equal(t, tt.expectPassword, identity.ServiceAccountPassword.ValueString())
		})
	}
}

func TestPersonaCatalogType(t *testing.T) {
	newPersona := func(session citrixquickdeploy.SessionSupport, allocation citrixquickdeploy.CatalogAllocationType) *citrixquickdeploy.Persona {
		persona := &citrixquickdeploy.Persona{}
		persona.SetSessionSupport(session)
		persona.SetAllocationType(allocation)
		return persona
	}
	tests := []struct {
		name     string
		persona  *citrixquickdeploy.Persona
		expected citrixquickdeploy.AddCatalogType
	}{
		{"multi-session", newPersona(citrixquickdeploy.SESSIONSUPPORT_MULTI_SESSION, citrixquickdeploy.CATALOGALLOCATIONTYPE_RANDOM), citrixquickdeploy.ADDCATALOGTYPE_MULTI_SESSION},
		{"single-session random", newPersona(citrixquickdeploy.SESSIONSUPPORT_SINGLE_SESSION, citrixquickdeploy.CATALOGALLOCATIONTYPE_RANDOM), citrixquickdeploy.ADDCATALOGTYPE_SINGLE_SESSION_RANDOM},
		{"single-session permanent", newPersona(citrixquickdeploy.SESSIONSUPPORT_SINGLE_SESSION, citrixquickdeploy.CATALOGALLOCATIONTYPE_PERMANENT), citrixquickdeploy.ADDCATALOGTYPE_SINGLE_SESSION_STATIC},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, personaCatalogType(tt.persona))
		})
	}
}

func TestPersonaMismatches(t *testing.T) {
	persona := &citrixquickdeploy.Persona{}
	var vmSku citrixquickdeploy.AzureVMSize
	vmSku.SetSku("d2asv5")
	persona.SetAzureVmSku(vmSku)
	persona.SetDiskSku("StandardSSD_LRS")
	persona.SetSessionsPerVm(1)
	catalogState := func(size, storage string, users int64) CitrixManagedCatalogResourceModel {
		return CitrixManagedCatalogResourceModel{MachineSize: types.StringValue(size), StorageType: types.StringValue(storage), MaxUsersPerVm: types.Int64Value(users)}
	}

	tests := []struct {
		name   string
		state  CitrixManagedCatalogResourceModel
		expect []string
	}{
		{"matches, storage type ignoring case", catalogState("d2asv5", "standardssd_lrs", 1), nil},
		{"machine size", catalogState("d4asv5", "StandardSSD_LRS", 1), []string{"machine size d2asv5, catalog d4asv5"}},
		{"machine size differs only in case", catalogState("D2ASV5", "StandardSSD_LRS", 1), []string{"machine size d2asv5, catalog D2ASV5"}},
		{"storage type", catalogState("d2asv5", "Premium_LRS", 1), []string{"storage type StandardSSD_LRS, catalog Premium_LRS"}},
		{"sessions per machine", catalogState("d2asv5", "StandardSSD_LRS", 4), []string{"sessions per machine 1, catalog 4"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expect, personaMismatches(persona, tt.state))
		})
	}
}

func TestCatalogAttributesRequireReplace(t *testing.T) {
	persona := types.StringValue("Task worker (light)")

	assert.False(t, personaRequiresReplace(types.StringNull(), persona), "import: state has no persona")
	assert.True(t, personaRequiresReplace(types.StringValue("Knowledge worker (light)"), persona), "persona changed")
	assert.True(t, personaRequiresReplace(types.StringNull(), types.StringUnknown()), "persona not known until apply")

	assert.False(t, catalogTypeRequiresReplace(types.StringNull(), persona), "persona supplies the type")
	assert.True(t, catalogTypeRequiresReplace(types.StringValue("SingleSessionStatic"), persona), "add-on changed")
	assert.True(t, catalogTypeRequiresReplace(types.StringUnknown(), persona), "catalog type not known until apply")
	assert.True(t, catalogTypeRequiresReplace(types.StringNull(), types.StringNull()), "no persona")
}
