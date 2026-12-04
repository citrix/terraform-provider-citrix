// Copyright © 2026. Citrix Systems, Inc.

package cma_catalog

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/citrix/citrix-daas-rest-go/citrixorchestration"
	"github.com/citrix/citrix-daas-rest-go/citrixquickdeploy"
	citrixdaasclient "github.com/citrix/citrix-daas-rest-go/client"
	"github.com/citrix/terraform-provider-citrix/internal/util"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                   = &citrixManagedCatalogResource{}
	_ resource.ResourceWithConfigure      = &citrixManagedCatalogResource{}
	_ resource.ResourceWithImportState    = &citrixManagedCatalogResource{}
	_ resource.ResourceWithValidateConfig = &citrixManagedCatalogResource{}
	_ resource.ResourceWithModifyPlan     = &citrixManagedCatalogResource{}
)

func NewCitrixManagedCatalogResource() resource.Resource {
	return &citrixManagedCatalogResource{}
}

// citrixManagedCatalogResource is the resource implementation.
type citrixManagedCatalogResource struct {
	client *citrixdaasclient.CitrixDaasClient
}

// Metadata returns the resource type name.
func (r *citrixManagedCatalogResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_quickdeploy_catalog"
}

// Schema defines the schema for the resource.
func (r *citrixManagedCatalogResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = CitrixManagedCatalogResourceModel{}.GetSchema()
}

// Configure adds the provider configured client to the resource.
func (r *citrixManagedCatalogResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	r.client = req.ProviderData.(*citrixdaasclient.CitrixDaasClient) //nolint:forcetypeassert // framework guarantee
}

// Create is the implementation of the Create method in the resource.ResourceWithValidateConfig interface.
func (r *citrixManagedCatalogResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	defer util.PanicHandler(&resp.Diagnostics)

	// Retrieve values from plan
	var plan CitrixManagedCatalogResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Generate API request body from plan
	var managedCatalogConfigBody citrixquickdeploy.CitrixManagedCatalogConfigDeployModel
	var persona *citrixquickdeploy.Persona

	// Configure managed catalog config model
	var addCatalog citrixquickdeploy.AddCitrixManagedCatalogModel
	addCatalog.SetName(plan.Name.ValueString())
	// Validate region and set region ID
	region := util.GetCmaRegion(ctx, r.client, &resp.Diagnostics, plan.Region.ValueString())
	if region == nil {
		// Region not supported, abort creation
		return
	}
	addCatalog.SetRegion(region.GetId())

	// Set subscription ID based on the subscription name
	subscription := util.GetCitrixManagedSubscriptionWithName(ctx, r.client, &resp.Diagnostics, plan.SubscriptionName.ValueString())
	if subscription == nil {
		return
	}
	managedCatalogConfigBody.SetManagedSubscriptionId(subscription.GetSubscriptionId())

	//If persona is specified, get the persona
	if !plan.Persona.IsNull() {
		persona = util.GetPersonaWithName(ctx, r.client, &resp.Diagnostics, subscription.GetSubscriptionId(), plan.Persona.ValueString())
		if persona == nil {
			return
		}

		// Set properties based on the persona
		addCatalog.SetType(personaCatalogType(persona))
	}

	if !plan.CatalogType.IsNull() {
		addCatalog.SetType(citrixquickdeploy.AddCatalogType(plan.CatalogType.ValueString()))
	}

	// Set static catalog configuration
	addCatalog.SetIsDomainJoined(false)
	addCatalog.SetIsAzureAdJoined(false)
	addCatalog.SetPersistStaticAllocatedVmDisks(true)
	addCatalog.SetMinUniqueUsers(int32(plan.NumberOfUsers.ValueInt64()))
	addCatalog.SetEnableAcceleratedNetworking(plan.EnableAcceleratedNetworking.ValueBool())

	if !plan.MachineNamingScheme.IsNull() {
		var namingScheme citrixquickdeploy.MachineNamingSchemeModel
		machineNamingScheme := util.ObjectValueToTypedObject[MachineNamingSchemeModel](ctx, &resp.Diagnostics, plan.MachineNamingScheme)
		namingScheme.SetNamingScheme(machineNamingScheme.NamingScheme.ValueString())
		namingScheme.SetIsSchemeTypeNumeric(citrixorchestration.AccountNamingSchemeType(machineNamingScheme.NamingSchemeType.ValueString()) == citrixorchestration.ACCOUNTNAMINGSCHEMETYPE_NUMERIC)
		addCatalog.SetMachineNamingScheme(namingScheme)
	}

	managedCatalogConfigBody.SetAddCatalog(addCatalog)

	// Configure managed catalog capacity model
	var catalogCapacity citrixquickdeploy.CatalogCapacitySettingsModel

	// Configure computer worker model
	computerWorker := getComputerWorkerRequestModel(plan, persona)
	catalogCapacity.SetComputeWorker(computerWorker)

	// Configure scale settings model
	catalogScaleSettings := util.ObjectValueToTypedObject[PowerScheduleModel](ctx, &resp.Diagnostics, plan.PowerSchedule)
	isMultiSessionCatalog := isMultiSessionCatalog(plan, persona)
	scaleSettings := getScaleSettingsRequestModel(ctx, &resp.Diagnostics, catalogScaleSettings, isMultiSessionCatalog)
	// Set max instance to be the same as number of machines
	catalogCapacity.SetScaleSettings(scaleSettings)

	// Set static catalog capacity settings
	catalogCapacity.SetSessionTimeout(int32(catalogScaleSettings.SessionTimeout.ValueInt64()))
	catalogCapacity.SetMultiSessionDisconnectedSessionTimeout(int32(catalogScaleSettings.MultiSessionDisconnectedSessionTimeout.ValueInt64()))

	managedCatalogConfigBody.SetAddCatalogCapacity(catalogCapacity)

	// Set template image
	var templateImageModel citrixquickdeploy.CatalogTemplateImageModel
	templateImage, _, err := util.GetTemplateImageWithId(ctx, r.client, &resp.Diagnostics, plan.TemplateImageId.ValueString(), false)
	if err != nil {
		return
	}
	templateImageModel.SetTemplateId(templateImage.GetId())
	templateImageModel.SetCitrixPrepared(templateImage.CitrixPrepared)
	managedCatalogConfigBody.SetAddCatalogImage(templateImageModel)

	// Set on-prem connectivity if specified
	if !plan.OnPremConnectivity.IsNull() {
		onPremConnectivity := util.ObjectValueToTypedObject[OnPremConnectivityModel](ctx, &resp.Diagnostics, plan.OnPremConnectivity)

		var connectivityModel citrixquickdeploy.CatalogOnPremConnectivityModel
		connectivityModel.SetVnetPeeringId(onPremConnectivity.OnPremNetworkConnectionId.ValueString())
		managedCatalogConfigBody.SetAddCatalogOnPremConnectivity(connectivityModel)

		if !onPremConnectivity.DomainIdentity.IsNull() {
			domainIdentity := util.ObjectValueToTypedObject[util.MachineDomainIdentityModel](ctx, &resp.Diagnostics, onPremConnectivity.DomainIdentity)
			var domainConfiguration citrixquickdeploy.CatalogDomainModel
			domainConfiguration.SetDomainName(domainIdentity.Domain.ValueString())
			if domainIdentity.Ou.ValueString() != "" {
				domainConfiguration.SetDomainOu(domainIdentity.Ou.ValueString())
			}
			domainConfiguration.SetServiceAccountName(domainIdentity.ServiceAccount.ValueString())
			managedCatalogConfigBody.SetAddCatalogDomain(domainConfiguration)

			var domainDeploymentSecret citrixquickdeploy.DeploySecretsModel
			domainDeploymentSecret.SetServiceAccountPassword(domainIdentity.ServiceAccountPassword.ValueString())
			managedCatalogConfigBody.SetDeploySecrets(domainDeploymentSecret)

			// Set domain joined to true
			addCatalog.SetIsDomainJoined(true)
			managedCatalogConfigBody.SetAddCatalog(addCatalog)
		}
	}

	createManagedCatalogRequest := r.client.QuickDeployClient.CatalogCMD.ConfigureAndDeployCitrixManagedCatalogApi(ctx, r.client.ClientConfig.CustomerId, r.client.ClientConfig.SiteId)
	createManagedCatalogRequest = createManagedCatalogRequest.CitrixManagedCatalogConfigDeployModel(managedCatalogConfigBody)

	// Create new Flex Catalog
	catalogId, httpResp, err := citrixdaasclient.AddRequestData(createManagedCatalogRequest, r.client).Execute()
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creating Flex Catalog: "+plan.Name.ValueString(),
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: "+util.ReadCatalogServiceClientError(err),
		)
		return
	}

	catalogId = strings.Trim(catalogId, "\"") // Remove quotes from the catalog ID

	// Try getting the new Flex Catalog
	catalog, httpResp, err := waitForCatalogDeployCompletion(ctx, r.client, &resp.Diagnostics, catalogId)
	if err != nil {
		return
	}

	// Verify catalog state
	if catalog.GetState() != citrixquickdeploy.CATALOGOVERALLSTATE_INPUT_REQUIRED && catalog.GetState() != citrixquickdeploy.CATALOGOVERALLSTATE_ACTIVE {
		resp.Diagnostics.AddError(
			"Error Creating Flex Catalog: "+plan.Name.ValueString(),
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: Catalog state is "+string(catalog.GetState())+
				"\nError details: "+catalog.GetStatusMessage(),
		)
	}

	// Get catalog capacity
	catalogCapacitySettings, err := getManagedCatalogCapacityWithId(ctx, r.client, &resp.Diagnostics, catalog.GetId(), true)
	if err != nil {
		return
	}

	// Get catalog region
	catalogRegion := util.GetCmaRegion(ctx, r.client, &resp.Diagnostics, catalog.GetRegion())

	// Map response body to schema and populate computed attribute values
	plan = plan.RefreshPropertyValues(ctx, &resp.Diagnostics, catalog, catalogCapacitySettings, catalogRegion)

	// Set state to fully populated data
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Read is the implementation of the Read method in the resource.ResourceWithRead interface.
func (r *citrixManagedCatalogResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	defer util.PanicHandler(&resp.Diagnostics)

	// Retrieve values from state
	var state CitrixManagedCatalogResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Try getting the Flex Azure Template Image
	catalog, _, err := getManagedCatalogWithId(ctx, r.client, &resp.Diagnostics, state.Id.ValueString(), true)
	if err != nil {
		// Remove from state
		resp.State.RemoveResource(ctx)
		return
	}
	// Check capacity settings
	catalogCapacitySettings, err := getManagedCatalogCapacityWithId(ctx, r.client, &resp.Diagnostics, catalog.GetId(), true)
	if err != nil {
		return
	}
	// Check image region
	region := util.GetCmaRegion(ctx, r.client, &resp.Diagnostics, catalog.GetRegion())

	// Map response body to schema and populate computed attribute values
	state = state.RefreshPropertyValues(ctx, &resp.Diagnostics, catalog, catalogCapacitySettings, region)
	state = state.withReadBackDomainIdentity(ctx, &resp.Diagnostics, catalog)

	// Set state to fully populated data
	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Update is the implementation of the Update method in the resource.Resource interface.
func (r *citrixManagedCatalogResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	defer util.PanicHandler(&resp.Diagnostics)

	// Retrieve values from plan
	var plan CitrixManagedCatalogResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Retrieve values from state
	var state CitrixManagedCatalogResourceModel
	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var persona *citrixquickdeploy.Persona

	catalogId := plan.Id.ValueString()
	// Try getting the existing Flex Catalog
	catalog, _, err := getManagedCatalogWithId(ctx, r.client, &resp.Diagnostics, catalogId, true)
	if err != nil {
		return
	}

	if !plan.Persona.IsNull() {
		persona = util.GetPersonaWithName(ctx, r.client, &resp.Diagnostics, catalog.GetSubscriptionId(), plan.Persona.ValueString())
		if persona == nil {
			return
		}
	}

	templateImageId := plan.TemplateImageId.ValueString()
	if !strings.EqualFold(catalog.GetImageId(), templateImageId) {
		// If the template image ID has changed, we need to update the catalog image.
		templateImage, _, err := util.GetTemplateImageWithId(ctx, r.client, &resp.Diagnostics, templateImageId, true)
		if err != nil {
			return
		}

		var templateImageUpdateModel citrixquickdeploy.UpdateCatalogTemplateImageModel
		templateImageUpdateModel.SetTemplateId(templateImage.GetId())
		templateImageUpdateModel.SetCitrixPrepared(templateImage.GetCitrixPrepared())

		updateCatalogImageRequest := r.client.QuickDeployClient.CatalogCMD.UpdateCatalogImage(ctx, r.client.ClientConfig.CustomerId, r.client.ClientConfig.SiteId, catalogId)
		updateCatalogImageRequest = updateCatalogImageRequest.UpdateCatalogTemplateImageModel(templateImageUpdateModel)

		// Update Flex Azure Template Image
		_, httpResp, err := citrixdaasclient.AddRequestData(updateCatalogImageRequest, r.client).Execute()
		if err != nil {
			resp.Diagnostics.AddError(
				"Error updating Flex Catalog Image: "+plan.Name.ValueString(),
				"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
					"\nError message: "+util.ReadCatalogServiceClientError(err),
			)
			return
		}

		// Try getting the new Flex Catalog
		catalog, httpResp, err := waitForCatalogDeployCompletion(ctx, r.client, &resp.Diagnostics, catalogId)
		if err != nil {
			return
		}

		// Verify catalog state
		if catalog.GetState() != citrixquickdeploy.CATALOGOVERALLSTATE_INPUT_REQUIRED && catalog.GetState() != citrixquickdeploy.CATALOGOVERALLSTATE_ACTIVE {
			resp.Diagnostics.AddError(
				"Error Creating Flex Catalog: "+plan.Name.ValueString(),
				"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
					"\nError message: Catalog state is "+string(catalog.GetState())+
					"\nError details: "+catalog.GetStatusMessage(),
			)

			return
		}
	}

	// Configure managed catalog capacity model
	var catalogCapacity citrixquickdeploy.CatalogCapacitySettingsModel

	// Configure computer worker model
	computerWorker := getComputerWorkerRequestModel(plan, persona)
	catalogCapacity.SetComputeWorker(computerWorker)

	// Configure scale settings model
	catalogScaleSettings := util.ObjectValueToTypedObject[PowerScheduleModel](ctx, &resp.Diagnostics, plan.PowerSchedule)
	isMultiSessionCatalog := isMultiSessionCatalog(plan, persona)
	scaleSettings := getScaleSettingsRequestModel(ctx, &resp.Diagnostics, catalogScaleSettings, isMultiSessionCatalog)
	var additionalUsers = plan.NumberOfUsers.ValueInt64() - state.NumberOfUsers.ValueInt64()
	scaleSettings.SetAdditionalUsers(int32(additionalUsers))

	// Get catalog capacity to workaround mandatory input for MaxInstances
	catalogCapacitySettings, err := getManagedCatalogCapacityWithId(ctx, r.client, &resp.Diagnostics, catalog.GetId(), true)
	if err != nil {
		return
	}
	currentScaleSettings := catalogCapacitySettings.GetScaleSettings()
	scaleSettings.SetMaxInstances(currentScaleSettings.GetMaxInstances())

	// Set pending max instances to be the same as number of machines for update instead of max instances
	catalogCapacity.SetScaleSettings(scaleSettings)

	// Set static catalog capacity settings
	catalogCapacity.SetSessionTimeout(int32(catalogScaleSettings.SessionTimeout.ValueInt64()))
	catalogCapacity.SetMultiSessionDisconnectedSessionTimeout(int32(catalogScaleSettings.MultiSessionDisconnectedSessionTimeout.ValueInt64()))

	updateCatalogCapacityRequest := r.client.QuickDeployClient.CatalogCMD.UpdateCatalogScaleConfiguration(ctx, r.client.ClientConfig.CustomerId, r.client.ClientConfig.SiteId, catalogId)
	updateCatalogCapacityRequest = updateCatalogCapacityRequest.CatalogCapacitySettingsModel(catalogCapacity)

	// Update Flex Catalog Capacity Settings
	httpResp, err := citrixdaasclient.AddRequestData(updateCatalogCapacityRequest, r.client).Execute()
	if err != nil {
		resp.Diagnostics.AddError(
			"Error updating Flex Catalog Capacity Settings: "+plan.Name.ValueString(),
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: "+util.ReadCatalogServiceClientError(err),
		)
		return
	}

	// Wait for the catalog to be updated
	catalog, httpResp, err = waitForCatalogDeployCompletion(ctx, r.client, &resp.Diagnostics, catalogId)
	if err != nil {
		return
	}

	// Verify catalog state
	if catalog.GetState() != citrixquickdeploy.CATALOGOVERALLSTATE_INPUT_REQUIRED && catalog.GetState() != citrixquickdeploy.CATALOGOVERALLSTATE_ACTIVE {
		resp.Diagnostics.AddError(
			"Error Creating Flex Catalog: "+plan.Name.ValueString(),
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: Catalog state is "+string(catalog.GetState())+
				"\nError details: "+catalog.GetStatusMessage(),
		)
	}

	// Try getting the new Flex Catalog
	catalog, _, err = getManagedCatalogWithId(ctx, r.client, &resp.Diagnostics, catalogId, true)
	if err != nil {
		return
	}
	// Get catalog capacity
	catalogCapacitySettings, err = getManagedCatalogCapacityWithId(ctx, r.client, &resp.Diagnostics, catalog.GetId(), true)
	if err != nil {
		return
	}
	// Check image region
	region := util.GetCmaRegion(ctx, r.client, &resp.Diagnostics, catalog.GetRegion())

	// Map response body to schema and populate computed attribute values
	plan = plan.RefreshPropertyValues(ctx, &resp.Diagnostics, catalog, catalogCapacitySettings, region)

	// Set state to fully populated data
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Delete is the implementation of the Delete method in the resource.Resource interface.
func (r *citrixManagedCatalogResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	defer util.PanicHandler(&resp.Diagnostics)

	// Retrieve values from state
	var state CitrixManagedCatalogResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	getCatalogRequest := r.client.QuickDeployClient.CatalogCMD.GetCustomerCatalog(ctx, r.client.ClientConfig.CustomerId, r.client.ClientConfig.SiteId, state.Id.ValueString())
	catalog, httpResp, err := citrixdaasclient.ExecuteWithRetry[*citrixquickdeploy.CatalogOverview](getCatalogRequest, r.client)
	if err != nil {
		if util.IsNotFound(httpResp) {
			return
		}
		resp.Diagnostics.AddError(
			"Error removing Flex Catalog: "+state.Name.ValueString(),
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: "+util.ReadCatalogServiceClientError(err),
		)
		return
	}

	deleteModel, hasCredentials := getDeleteCatalogModel(ctx, &resp.Diagnostics, state)
	if resp.Diagnostics.HasError() {
		return
	}

	if catalog.GetState() != citrixquickdeploy.CATALOGOVERALLSTATE_DELETING {
		// Delete Flex Catalog
		deleteCatalogRequest := r.client.QuickDeployClient.CatalogCMD.DeleteCustomerCatalog(ctx, r.client.ClientConfig.CustomerId, r.client.ClientConfig.SiteId, state.Id.ValueString())
		deleteCatalogRequest = deleteCatalogRequest.DeleteCatalogModel(deleteModel)
		httpResp, err := citrixdaasclient.AddRequestData(deleteCatalogRequest, r.client).Execute()
		if err != nil {
			// A deletion started by someone else since the read above is waited for, like one already running.
			statusState, statusRead := getCatalogStatusState(ctx, r.client, state.Id.ValueString())
			if !statusRead || statusState != citrixquickdeploy.CATALOGOVERALLSTATE_DELETING {
				resp.Diagnostics.AddError(
					"Error removing Flex Catalog: "+state.Name.ValueString(),
					"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
						"\nError message: "+util.ReadCatalogServiceClientError(err),
				)
				return
			}
		}
	}

	// Wait for the catalog to be deleted
	httpResp, err = waitForCatalogDeleteCompletion(ctx, r.client, &resp.Diagnostics, state.Id.ValueString())
	if err != nil && httpResp != nil {
		errorDetail := "TransactionId: " + citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp) +
			"\nError message: " + util.ReadCatalogServiceClientError(err)
		if catalog.GetDomainJoined() && !hasCredentials {
			errorDetail += "\nThe catalog is domain-joined, but the Terraform state has no domain service account credentials for it, for example because it was imported. " +
				"Add on_prem_connectivity.domain_identity with the service account and password to the configuration and apply it on its own, without any change that replaces the catalog, then delete the catalog again. " +
				"If on_prem_connectivity is listed in lifecycle.ignore_changes, remove it first."
		}
		resp.Diagnostics.AddError(
			"Error removing Flex Catalog: "+state.Name.ValueString(),
			errorDetail,
		)
	} else if err != nil {
		resp.Diagnostics.AddError(
			"Error waiting for Flex Catalog deletion: "+state.Name.ValueString(),
			"Error message: "+util.ReadCatalogServiceClientError(err),
		)
	}
}

func (r *citrixManagedCatalogResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Retrieve import ID and save to id attribute
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *citrixManagedCatalogResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	defer util.PanicHandler(&resp.Diagnostics)

	var data CitrixManagedCatalogResourceModel
	diags := req.Config.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	catalogScaleSettings := util.ObjectValueToTypedObject[PowerScheduleModel](ctx, &resp.Diagnostics, data.PowerSchedule)

	if !catalogScaleSettings.PeakExtendedDisconnectTimeout.IsNull() && catalogScaleSettings.PeakExtendedDisconnectTimeout.ValueInt64() <= catalogScaleSettings.PeakDisconnectedSessionTimeout.ValueInt64() {
		resp.Diagnostics.AddAttributeError(
			path.Root("power_schedule").AtName("peak_extended_disconnect_timeout"),
			"Invalid peak extended disconnected session timeout",
			"Peak extended disconnected session timeout must be greater than peak disconnected session timeout.",
		)
	}

	if !catalogScaleSettings.OffPeakExtendedDisconnectTimeout.IsNull() && catalogScaleSettings.OffPeakExtendedDisconnectTimeout.ValueInt64() <= catalogScaleSettings.OffPeakDisconnectedSessionTimeout.ValueInt64() {
		resp.Diagnostics.AddAttributeError(
			path.Root("power_schedule").AtName("off_peak_extended_disconnect_timeout"),
			"Invalid off peak extended disconnected session timeout",
			"Off peak extended disconnected session timeout must be greater than off peak disconnected session timeout.",
		)
	}

	if !catalogScaleSettings.PeakExtendedDisconnectTimeout.IsNull() && catalogScaleSettings.PeakDisconnectedSessionAction.ValueString() != string(citrixorchestration.SESSIONCHANGEHOSTINGACTION_SUSPEND) {
		resp.Diagnostics.AddAttributeError(
			path.Root("power_schedule").AtName("peak_extended_disconnect_timeout"),
			"Invalid peak extended disconnect timeout.",
			"Peak extended disconnect timeout can only be specified when peak_disconnected_session_action is set to `Suspend`.",
		)
	}

	if !catalogScaleSettings.OffPeakExtendedDisconnectTimeout.IsNull() && catalogScaleSettings.OffPeakDisconnectedSessionAction.ValueString() != string(citrixorchestration.SESSIONCHANGEHOSTINGACTION_SUSPEND) {
		resp.Diagnostics.AddAttributeError(
			path.Root("power_schedule").AtName("off_peak_extended_disconnect_timeout"),
			"Invalid off peak extended disconnect timeout.",
			"Off peak extended disconnect timeout can only be specified when off_peak_disconnected_session_action is set to `Suspend`.",
		)
	}

	// Validate Catalog Type
	if !data.CatalogType.IsNull() && citrixquickdeploy.AddCatalogType(data.CatalogType.ValueString()) != citrixquickdeploy.ADDCATALOGTYPE_MULTI_SESSION {
		// Configure scale settings model
		if !catalogScaleSettings.PowerOffDelay.IsNull() {
			resp.Diagnostics.AddError(
				"Invalid power off delay.",
				"Power off delay is only applicable for Multi-Session Catalogs. Please set the catalog type to MultiSession or remove power_off_delay from power_schedule.",
			)
		}

		if data.MaxUsersPerVm.ValueInt64() > 1 {
			resp.Diagnostics.AddError(
				"Invalid maximum users per VM.",
				fmt.Sprintf("Catalog Type is set to %s, but the maximum users per VM was set to %d. "+
					"Maximum users per VM are only applicable for Multi-Session Catalogs. Please set the catalog type to MultiSession or remove max_users_per_vm.",
					data.CatalogType.ValueString(), data.MaxUsersPerVm.ValueInt64()),
			)
		}

		if !catalogScaleSettings.MultiSessionDisconnectedSessionTimeout.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("power_schedule").AtName("multi_session_disconnected_session_timeout"),
				"Invalid multi-session disconnected session timeout.",
				"Multi-session disconnected session timeout is only applicable for MultiSession catalogs.",
			)
		}
	}

	if !data.CatalogType.IsNull() && citrixquickdeploy.AddCatalogType(data.CatalogType.ValueString()) == citrixquickdeploy.ADDCATALOGTYPE_MULTI_SESSION {
		if !catalogScaleSettings.PeakDisconnectedSessionTimeout.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("power_schedule").AtName("peak_disconnected_session_timeout"),
				"Invalid peak disconnected session timeout.",
				"Peak disconnected session timeout is only applicable for Single Session catalogs.",
			)
		}
		if !catalogScaleSettings.OffPeakDisconnectedSessionTimeout.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("power_schedule").AtName("off_peak_disconnected_session_timeout"),
				"Invalid off peak disconnected session timeout.",
				"Off peak disconnected session timeout is only applicable for Single Session catalogs.",
			)
		}
		if !catalogScaleSettings.PeakExtendedDisconnectTimeout.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("power_schedule").AtName("peak_extended_disconnect_timeout"),
				"Invalid peak extended disconnect timeout.",
				"Peak extended disconnect timeout is only applicable for Single Session catalogs.",
			)
		}
		if !catalogScaleSettings.OffPeakExtendedDisconnectTimeout.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("power_schedule").AtName("off_peak_extended_disconnect_timeout"),
				"Invalid off peak extended disconnect timeout.",
				"Off peak extended disconnect timeout is only applicable for Single Session catalogs.",
			)
		}
		if !catalogScaleSettings.PeakDisconnectedSessionAction.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("power_schedule").AtName("peak_disconnected_session_action"),
				"Invalid peak disconnected session action.",
				"Peak disconnected session action is only applicable for Single Session catalogs.",
			)
		}
		if !catalogScaleSettings.OffPeakDisconnectedSessionAction.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("power_schedule").AtName("off_peak_disconnected_session_action"),
				"Invalid off peak disconnected session action.",
				"Off peak disconnected session action is only applicable for Single Session catalogs.",
			)
		}
	}

	if !data.Persona.IsNull() {
		if !data.MaxUsersPerVm.IsNull() {
			resp.Diagnostics.AddError(
				"Invalid maximum users per VM.",
				"Maximum users per VM cannot be specified when a persona is specified.",
			)
		}
	}

	schemaType, configValuesForSchema := util.GetConfigValuesForSchema(ctx, &resp.Diagnostics, &data)
	tflog.Debug(ctx, "Validate Config - "+schemaType, configValuesForSchema)
}

func (r *citrixManagedCatalogResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	defer util.PanicHandler(&resp.Diagnostics)

	if r.client != nil && r.client.QuickDeployClient == nil {
		resp.Diagnostics.AddError(util.ProviderInitializationErrorMsg, util.MissingProviderClientIdAndSecretErrorMsg)
		return
	}

	if req.Plan.Raw.IsNull() {
		return
	}

	var plan CitrixManagedCatalogResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validate region
	if !plan.Region.IsUnknown() && r.client != nil {
		util.GetCmaRegion(ctx, r.client, &resp.Diagnostics, plan.Region.ValueString())
	}

	// Validate subscription
	if !plan.SubscriptionName.IsUnknown() && r.client != nil {
		subscription := util.GetCitrixManagedSubscriptionWithName(ctx, r.client, &resp.Diagnostics, plan.SubscriptionName.ValueString())
		if subscription == nil {
			return
		}

		if !plan.Persona.IsUnknown() && !plan.Persona.IsNull() {
			persona := util.GetPersonaWithName(ctx, r.client, &resp.Diagnostics, subscription.GetSubscriptionId(), plan.Persona.ValueString())
			if persona == nil {
				return
			}

			catalogScaleSettings := util.ObjectValueToTypedObject[PowerScheduleModel](ctx, &resp.Diagnostics, plan.PowerSchedule)
			if persona.GetSessionSupport() != citrixquickdeploy.SESSIONSUPPORT_MULTI_SESSION && !catalogScaleSettings.PowerOffDelay.IsNull() {
				resp.Diagnostics.AddError(
					"Invalid power off delay.",
					"Power off delay is not applicable for Single Session personas. Please remove power_off_delay from power_schedule.",
				)
				return
			}

			if persona.GetSessionSupport() != citrixquickdeploy.SESSIONSUPPORT_MULTI_SESSION && !catalogScaleSettings.MultiSessionDisconnectedSessionTimeout.IsNull() {
				resp.Diagnostics.AddAttributeError(
					path.Root("power_schedule").AtName("multi_session_disconnected_session_timeout"),
					"Invalid multi-session disconnected session timeout.",
					"Multi-session disconnected session timeout is not applicable for Single Session personas.",
				)
				return
			}

			if persona.GetSessionSupport() == citrixquickdeploy.SESSIONSUPPORT_MULTI_SESSION {
				if !catalogScaleSettings.PeakDisconnectedSessionTimeout.IsNull() {
					resp.Diagnostics.AddAttributeError(
						path.Root("power_schedule").AtName("peak_disconnected_session_timeout"),
						"Invalid peak disconnected session timeout.",
						"Peak disconnected session timeout is only applicable for Single Session catalogs.",
					)
				}
				if !catalogScaleSettings.OffPeakDisconnectedSessionTimeout.IsNull() {
					resp.Diagnostics.AddAttributeError(
						path.Root("power_schedule").AtName("off_peak_disconnected_session_timeout"),
						"Invalid off peak disconnected session timeout.",
						"Off peak disconnected session timeout is only applicable for Single Session catalogs.",
					)
				}
				if !catalogScaleSettings.PeakExtendedDisconnectTimeout.IsNull() {
					resp.Diagnostics.AddAttributeError(
						path.Root("power_schedule").AtName("peak_extended_disconnect_timeout"),
						"Invalid peak extended disconnect timeout.",
						"Peak extended disconnect timeout is only applicable for Single Session catalogs.",
					)
				}
				if !catalogScaleSettings.OffPeakExtendedDisconnectTimeout.IsNull() {
					resp.Diagnostics.AddAttributeError(
						path.Root("power_schedule").AtName("off_peak_extended_disconnect_timeout"),
						"Invalid off peak extended disconnect timeout.",
						"Off peak extended disconnect timeout is only applicable for Single Session catalogs.",
					)
				}
				if !catalogScaleSettings.PeakDisconnectedSessionAction.IsNull() {
					resp.Diagnostics.AddAttributeError(
						path.Root("power_schedule").AtName("peak_disconnected_session_action"),
						"Invalid peak disconnected session action.",
						"Peak disconnected session action is only applicable for Single Session catalogs.",
					)
				}
				if !catalogScaleSettings.OffPeakDisconnectedSessionAction.IsNull() {
					resp.Diagnostics.AddAttributeError(
						path.Root("power_schedule").AtName("off_peak_disconnected_session_action"),
						"Invalid off peak disconnected session action.",
						"Off peak disconnected session action is only applicable for Single Session catalogs.",
					)
				}
			}

			if persona.GetSessionSupport() == citrixquickdeploy.SESSIONSUPPORT_MULTI_SESSION && !plan.CatalogType.IsNull() {
				resp.Diagnostics.AddError(
					"Invalid catalog type",
					"Catalog type cannot be overridden for MultiSession personas and must not be specified.",
				)
			} else if !plan.CatalogType.IsNull() && citrixquickdeploy.AddCatalogType(plan.CatalogType.ValueString()) != citrixquickdeploy.ADDCATALOGTYPE_SINGLE_SESSION_STATIC {
				resp.Diagnostics.AddError(
					"Invalid catalog type",
					"The specified catalog type is not valid as an add-on for the specified persona.",
				)
			}

			// The client exposes no persona after an import, so accept a configured one in place only if it matches.
			if !req.State.Raw.IsNull() {
				var state CitrixManagedCatalogResourceModel
				resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
				if resp.Diagnostics.HasError() {
					return
				}
				if state.Persona.ValueString() == "" {
					if mismatches := personaMismatches(persona, state); len(mismatches) > 0 {
						resp.Diagnostics.AddAttributeWarning(
							path.Root("persona"),
							"Persona doesn't match the catalog",
							fmt.Sprintf("Persona %s doesn't match catalog %s (%s), so the catalog will be replaced.",
								plan.Persona.ValueString(), state.Name.ValueString(), strings.Join(mismatches, "; ")),
						)
						resp.RequiresReplace = append(resp.RequiresReplace, path.Root("persona"))
					}
				}
				if plan.CatalogType.ValueString() == "" && state.CatalogType.ValueString() != "" &&
					string(personaCatalogType(persona)) != state.CatalogType.ValueString() {
					resp.RequiresReplace = append(resp.RequiresReplace, path.Root("catalog_type"))
				}
			}
		}
	}
}

func getManagedCatalogWithId(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics, catalogId string, addWarningIfNotFound bool) (*citrixquickdeploy.CatalogOverview, *http.Response, error) {
	getCatalogRequest := client.QuickDeployClient.CatalogCMD.GetCustomerCatalog(ctx, client.ClientConfig.CustomerId, client.ClientConfig.SiteId, catalogId)
	catalog, httpResp, err := citrixdaasclient.ExecuteWithRetry[*citrixquickdeploy.CatalogOverview](getCatalogRequest, client)

	if err != nil {
		if addWarningIfNotFound && util.IsNotFound(httpResp) {
			diagnostics.AddWarning(
				fmt.Sprintf("Managed Catalog with ID: %s not found", catalogId),
				fmt.Sprintf("Managed Catalog with ID: %s was not found and will be removed from the state file. An apply action will result in the creation of a new resource.", catalogId),
			)
			return nil, httpResp, err
		}
		diagnostics.AddError(
			"Error getting Managed Catalog: "+catalogId,
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: "+util.ReadCatalogServiceClientError(err),
		)
		return nil, httpResp, err
	}

	return catalog, httpResp, nil
}

func getCatalogStatus(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics, catalogId string) (*citrixquickdeploy.CustomerCatalogsStatusOverview, *http.Response, error) {
	getCatalogStatusRequest := client.QuickDeployClient.CatalogCMD.GetCustomerCatalogsStatus(ctx, client.ClientConfig.CustomerId, client.ClientConfig.SiteId)
	getCatalogStatusRequest = getCatalogStatusRequest.CatalogId([]string{catalogId})
	catalogStatus, httpResp, err := citrixdaasclient.ExecuteWithRetry[*citrixquickdeploy.CustomerCatalogsStatusOverview](getCatalogStatusRequest, client)

	if err != nil {
		diagnostics.AddError(
			"Error getting status for Managed Catalog: "+catalogId,
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: "+util.ReadCatalogServiceClientError(err),
		)

		return nil, httpResp, err
	}

	return catalogStatus, httpResp, nil
}

//nolint:unparam // keep the addWarningIfNotFound parameter for future use
func getManagedCatalogCapacityWithId(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics, catalogId string, addWarningIfNotFound bool) (*citrixquickdeploy.CatalogCapacitySettingsModel, error) {
	getCatalogCapacityRequest := client.QuickDeployClient.CatalogCMD.GetCatalogCapacityConfiguration(ctx, client.ClientConfig.CustomerId, client.ClientConfig.SiteId, catalogId)
	capacitySettings, httpResp, err := citrixdaasclient.ExecuteWithRetry[*citrixquickdeploy.CatalogCapacitySettingsModel](getCatalogCapacityRequest, client)

	if err != nil {
		if addWarningIfNotFound && util.IsNotFound(httpResp) {
			diagnostics.AddWarning(
				fmt.Sprintf("Managed Catalog with ID: %s not found", catalogId),
				fmt.Sprintf("Managed Catalog with ID: %s was not found and will be removed from the state file. An apply action will result in the creation of a new resource.", catalogId),
			)
			return nil, err
		}
		diagnostics.AddError(
			"Error getting Managed Catalog Capacity Settings for catalog: "+catalogId,
			"TransactionId: "+citrixdaasclient.GetTransactionIdFromHttpResponse(httpResp)+
				"\nError message: "+util.ReadCatalogServiceClientError(err),
		)
		return nil, err
	}

	return capacitySettings, nil
}

func waitForCatalogDeployCompletion(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics, catalogId string) (*citrixquickdeploy.CatalogOverview, *http.Response, error) {
	// default polling to every 30 seconds
	startTime := time.Now()

	for time.Since(startTime) <= time.Minute*time.Duration(75) {
		// Set create timeout to 60 minutes

		// Sleep ahead of getting the image to account for the time of resource group creation
		time.Sleep(time.Second * time.Duration(30))

		catalogStatus, httpResp, err := getCatalogStatus(ctx, client, diagnostics, catalogId)
		if err != nil {
			return nil, httpResp, err
		}

		statusMap := catalogStatus.GetCatalogsStatus()
		if status, exists := statusMap[catalogId]; exists {
			if status.GetState() == citrixquickdeploy.CATALOGOVERALLSTATE_PRE_DEPLOYMENT || status.GetState() == citrixquickdeploy.CATALOGOVERALLSTATE_PROCESSING {
				continue
			} else {
				break
			}
		}
	}

	return getManagedCatalogWithId(ctx, client, diagnostics, catalogId, false)
}

func waitForCatalogDeleteCompletion(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics, catalogId string) (*http.Response, error) {
	// default polling to every 30 seconds
	startTime := time.Now()

	for time.Since(startTime) <= time.Minute*time.Duration(30) {
		// Set deletion timeout to 30 minutes

		// Sleep ahead of getting the image to account for the time of resource group creation
		time.Sleep(time.Second * time.Duration(30))

		catalogStatus, httpResp, err := getCatalogStatus(ctx, client, diagnostics, catalogId)
		if err != nil {
			return httpResp, err
		}

		statusMap := catalogStatus.GetCatalogsStatus()
		if status, exists := statusMap[catalogId]; exists {
			if status.GetState() == citrixquickdeploy.CATALOGOVERALLSTATE_NOT_FOUND {
				return httpResp, nil
			} else if status.GetState() == citrixquickdeploy.CATALOGOVERALLSTATE_DELETING {
				continue
			} else {
				return httpResp, fmt.Errorf("%s", catalogDeletionFailureMessage(catalogId, status))
			}
		}
	}

	return nil, fmt.Errorf("Timed out waiting for catalog deletion to complete for catalog ID: %s", catalogId)
}

// catalogDeletionFailureMessage describes a deletion that stopped before the catalog was gone, with the service's own
// reason and the TransactionId of the deletion itself.
func catalogDeletionFailureMessage(catalogId string, status citrixquickdeploy.CatalogStatusOverview) string {
	message := fmt.Sprintf("Catalog deletion is no longer in progress for catalog ID: %s, current state: %s", catalogId, status.GetState())
	if subState := status.GetSubState(); subState != "" {
		message += fmt.Sprintf(" (%s)", subState)
	}
	if details := status.GetCatalogErrorDetails(); details != "" {
		message += "\nDetails: " + details
	}
	if statusMessage := status.GetStatusMessage(); statusMessage != "" {
		message += "\nStatus message: " + statusMessage
	}
	if transactionId := status.GetTransactionId(); transactionId != "" {
		message += "\nDeletion TransactionId: " + transactionId
	}
	if status.GetSubState() == citrixquickdeploy.CATALOGOVERALLSUBSTATE_ERROR_INCORRECT_DOMAIN_CREDENTIALS {
		message += "\nThe domain service account password was rejected. Apply the current service_account_password on its own first, then delete the catalog again."
	}
	return message
}

// getCatalogStatusState returns the catalog's state from the status endpoint, and whether it could be read. Callers
// report their own error when it can't, so the status read's diagnostics are only logged.
func getCatalogStatusState(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, catalogId string) (citrixquickdeploy.CatalogOverallState, bool) {
	var statusDiagnostics diag.Diagnostics
	catalogStatus, _, err := getCatalogStatus(ctx, client, &statusDiagnostics, catalogId)
	if err != nil {
		tflog.Debug(ctx, "Could not read the catalog status", map[string]any{"catalogId": catalogId, "error": err.Error()})
		return "", false
	}
	status, exists := catalogStatus.GetCatalogsStatus()[catalogId]
	if !exists {
		return "", false
	}
	return status.GetState(), true
}

// getDeleteCatalogModel builds the delete request body, adding the domain join account when the state holds it.
// The second return value reports whether it did.
func getDeleteCatalogModel(ctx context.Context, diagnostics *diag.Diagnostics, state CitrixManagedCatalogResourceModel) (citrixquickdeploy.DeleteCatalogModel, bool) {
	var deleteModel citrixquickdeploy.DeleteCatalogModel
	deleteModel.SetDeleteResourceLocationIfUnused(true)
	deleteModel.SetDeleteVm(true)

	if state.OnPremConnectivity.IsNull() {
		return deleteModel, false
	}
	onPremConnectivity := util.ObjectValueToTypedObject[OnPremConnectivityModel](ctx, diagnostics, state.OnPremConnectivity)
	if onPremConnectivity.DomainIdentity.IsNull() {
		return deleteModel, false
	}
	domainIdentity := util.ObjectValueToTypedObject[util.MachineDomainIdentityModel](ctx, diagnostics, onPremConnectivity.DomainIdentity)
	if domainIdentity.ServiceAccount.ValueString() == "" || domainIdentity.ServiceAccountPassword.ValueString() == "" {
		return deleteModel, false
	}

	deleteModel.SetServiceAccount(domainIdentity.ServiceAccount.ValueString())
	deleteModel.SetServiceAccountPassword(domainIdentity.ServiceAccountPassword.ValueString())
	return deleteModel, true
}

func getScaleSettingsRequestModel(ctx context.Context, diagnostics *diag.Diagnostics, plan PowerScheduleModel, isMultiSession bool) citrixquickdeploy.CatalogScaleSettingsModel {
	var scaleSettings citrixquickdeploy.CatalogScaleSettingsModel
	scaleSettings.SetPeakStartTime(int32(plan.PeakStartTime.ValueInt64()))
	scaleSettings.SetPeakEndTime(int32(plan.PeakEndTime.ValueInt64()))
	scaleSettings.SetPeakTimeZoneId(plan.PeakTimeZoneId.ValueString())
	scaleSettings.SetPeakDisconnectedSessionTimeout(int32(plan.PeakDisconnectedSessionTimeout.ValueInt64()))
	scaleSettings.SetOffPeakDisconnectedSessionTimeout(int32(plan.OffPeakDisconnectedSessionTimeout.ValueInt64()))
	scaleSettings.SetPeakExtendedDisconnectTimeoutMinutes(int32(plan.PeakExtendedDisconnectTimeout.ValueInt64()))
	scaleSettings.SetOffPeakExtendedDisconnectTimeoutMinutes(int32(plan.OffPeakExtendedDisconnectTimeout.ValueInt64()))
	scaleSettings.SetPeakMinInstances(0)
	scaleSettings.SetMinInstances(0)

	if isMultiSession {
		scaleSettings.SetPeakDisconnectedSessionAction(citrixquickdeploy.SessionChangeHostingAction(citrixorchestration.SESSIONCHANGEHOSTINGACTION_NOTHING))
		scaleSettings.SetOffPeakDisconnectedSessionAction(citrixquickdeploy.SessionChangeHostingAction(citrixorchestration.SESSIONCHANGEHOSTINGACTION_NOTHING))
	} else {
		if plan.PeakDisconnectedSessionAction.IsNull() {
			scaleSettings.SetPeakDisconnectedSessionAction(citrixquickdeploy.SessionChangeHostingAction(citrixorchestration.SESSIONCHANGEHOSTINGACTION_SHUTDOWN))
		} else {
			scaleSettings.SetPeakDisconnectedSessionAction(citrixquickdeploy.SessionChangeHostingAction(plan.PeakDisconnectedSessionAction.ValueString()))
		}

		if plan.OffPeakDisconnectedSessionAction.IsNull() {
			scaleSettings.SetOffPeakDisconnectedSessionAction(citrixquickdeploy.SessionChangeHostingAction(citrixorchestration.SESSIONCHANGEHOSTINGACTION_SHUTDOWN))
		} else {
			scaleSettings.SetOffPeakDisconnectedSessionAction(citrixquickdeploy.SessionChangeHostingAction(plan.OffPeakDisconnectedSessionAction.ValueString()))
		}
	}

	if !plan.PowerOffDelay.IsNull() {
		scaleSettings.SetPowerOffDelay(int32(plan.PowerOffDelay.ValueInt64()))
	}

	weekdaysMap := make(map[string]bool)
	weekdays := util.StringSetToStringArray(ctx, diagnostics, plan.Weekdays)
	for _, weekday := range weekdays {
		weekdaysMap[weekday] = true
	}
	scaleSettings.SetWeekdays(weekdaysMap)

	return scaleSettings
}

func isMultiSessionCatalog(plan CitrixManagedCatalogResourceModel, persona *citrixquickdeploy.Persona) bool {
	if persona != nil {
		return persona.GetSessionSupport() == citrixquickdeploy.SESSIONSUPPORT_MULTI_SESSION
	}

	return citrixquickdeploy.AddCatalogType(plan.CatalogType.ValueString()) == citrixquickdeploy.ADDCATALOGTYPE_MULTI_SESSION
}

// personaCatalogType returns the catalog type a persona produces.
func personaCatalogType(persona *citrixquickdeploy.Persona) citrixquickdeploy.AddCatalogType {
	if persona.GetSessionSupport() != citrixquickdeploy.SESSIONSUPPORT_SINGLE_SESSION {
		return citrixquickdeploy.ADDCATALOGTYPE_MULTI_SESSION
	}
	if persona.GetAllocationType() == citrixquickdeploy.CATALOGALLOCATIONTYPE_PERMANENT {
		return citrixquickdeploy.ADDCATALOGTYPE_SINGLE_SESSION_STATIC
	}
	return citrixquickdeploy.ADDCATALOGTYPE_SINGLE_SESSION_RANDOM
}

// personaMismatches lists how a persona differs from the catalog in state, comparing the values Update sends for a
// persona (getComputerWorkerRequestModel). The disk SKU is compared too: storage_type is Computed with
// UseStateForUnknown, so a persona with another disk SKU would make Update return a storage type the plan didn't promise.
// The machine size is compared exactly, because the service rejects any change to it after deployment, even of letter case.
func personaMismatches(persona *citrixquickdeploy.Persona, state CitrixManagedCatalogResourceModel) []string {
	var mismatches []string
	vmSku := persona.GetAzureVmSku()
	if vmSku.GetSku() != state.MachineSize.ValueString() {
		mismatches = append(mismatches, fmt.Sprintf("machine size %s, catalog %s", vmSku.GetSku(), state.MachineSize.ValueString()))
	}
	if !strings.EqualFold(persona.GetDiskSku(), state.StorageType.ValueString()) {
		mismatches = append(mismatches, fmt.Sprintf("storage type %s, catalog %s", persona.GetDiskSku(), state.StorageType.ValueString()))
	}
	if int64(persona.GetSessionsPerVm()) != state.MaxUsersPerVm.ValueInt64() {
		mismatches = append(mismatches, fmt.Sprintf("sessions per machine %d, catalog %d", persona.GetSessionsPerVm(), state.MaxUsersPerVm.ValueInt64()))
	}
	return mismatches
}

// personaRequiresReplace: the client exposes no persona, so a persona configured where state has none (after an import)
// is checked against the catalog in ModifyPlan instead. A persona not known until apply is replaced, because ModifyPlan
// can't check it at plan time.
func personaRequiresReplace(stateValue, planValue types.String) bool {
	return stateValue.ValueString() != "" || planValue.IsUnknown()
}

// catalogTypeRequiresReplace: when a persona supplies the catalog type, ModifyPlan checks it against the catalog. A catalog
// type not known until apply is replaced, because ModifyPlan can't check it at plan time.
func catalogTypeRequiresReplace(configValue, planPersona types.String) bool {
	return configValue.IsUnknown() || configValue.ValueString() != "" || planPersona.ValueString() == ""
}

func getComputerWorkerRequestModel(plan CitrixManagedCatalogResourceModel, persona *citrixquickdeploy.Persona) citrixquickdeploy.CatalogComputeWorkerModel {
	// Configure computer worker model
	var computeWorker citrixquickdeploy.CatalogComputeWorkerModel
	computeWorker.SetInstanceTypeId(plan.MachineSize.ValueString())
	computeWorker.SetStorageType(citrixquickdeploy.CatalogCapacityStorageType(plan.StorageType.ValueString()))

	if plan.MaxUsersPerVm.IsNull() {
		// Set default max users per VM to 1 if not specified since CMA requires it to be at least 1
		computeWorker.SetMaxUsersPerVM(1)
	} else {
		computeWorker.SetMaxUsersPerVM(int32(plan.MaxUsersPerVm.ValueInt64()))
	}

	// Always use Azure Hub and Managed Disks for managed catalogs
	computeWorker.SetUseManagedDisks(true)
	computeWorker.SetUseAzureHUB(true)

	if persona != nil {
		vmSku := persona.GetAzureVmSku()
		computeWorker.SetInstanceTypeId(vmSku.GetSku())
		computeWorker.SetStorageType(citrixquickdeploy.CatalogCapacityStorageType(persona.GetDiskSku()))
		computeWorker.SetMaxUsersPerVM(persona.GetSessionsPerVm())
	}

	return computeWorker
}
