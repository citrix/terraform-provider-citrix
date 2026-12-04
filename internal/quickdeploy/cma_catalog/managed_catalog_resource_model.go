// Copyright © 2026. Citrix Systems, Inc.

package cma_catalog

import (
	"context"
	"regexp"
	"strings"

	"github.com/citrix/citrix-daas-rest-go/citrixorchestration"
	"github.com/citrix/citrix-daas-rest-go/citrixquickdeploy"
	"github.com/citrix/terraform-provider-citrix/internal/util"
	"github.com/citrix/terraform-provider-citrix/internal/validators"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type CitrixManagedCatalogResourceModel struct {
	Id                          types.String `tfsdk:"id"`
	Name                        types.String `tfsdk:"name"`
	CatalogType                 types.String `tfsdk:"catalog_type"`
	Region                      types.String `tfsdk:"region"`
	SubscriptionName            types.String `tfsdk:"subscription_name"`
	TemplateImageId             types.String `tfsdk:"template_image_id"`
	MachineSize                 types.String `tfsdk:"machine_size"`
	StorageType                 types.String `tfsdk:"storage_type"`
	NumberOfUsers               types.Int64  `tfsdk:"number_of_users"`
	MaxNumberOfUsers            types.Int64  `tfsdk:"max_number_of_users"`
	MaxUsersPerVm               types.Int64  `tfsdk:"max_users_per_vm"`
	MachineNamingScheme         types.Object `tfsdk:"machine_naming_scheme"` // MachineNamingSchemeModel
	PowerSchedule               types.Object `tfsdk:"power_schedule"`        // PowerScheduleModel
	OnPremConnectivity          types.Object `tfsdk:"on_prem_connectivity"`  // OnPremConnectivityModel
	Persona                     types.String `tfsdk:"persona"`
	EnableAcceleratedNetworking types.Bool   `tfsdk:"enable_accelerated_networking"`
}

func (CitrixManagedCatalogResourceModel) GetSchema() schema.Schema {
	return schema.Schema{
		Description: "DaaS Quick Deploy for Azure --- Manages a Flex Catalog. **Note that this feature is in Tech Preview.**",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "GUID identifier of the managed catalog.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Name of the managed catalog.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"catalog_type": schema.StringAttribute{
				Description: "Denotes how the machines in the catalog are allocated to a user. Choose between `MultiSession`, `SingleSessionStatic` and `SingleSessionRandom`." +
					"\n\n -> **Note** Catalog type is required when `persona` is not specified. When a persona is specified, the catalog type associated with the persona will be used. However, catalog type can still be specified alongside certain personas as an add-on (extra credits).",
				Optional: true,
				Validators: []validator.String{
					util.GetValidatorFromEnum(citrixquickdeploy.AllowedAddCatalogTypeEnumValues),
					stringvalidator.AtLeastOneOf(
						path.MatchRoot("catalog_type"),
						path.MatchRoot("persona"),
					),
					validators.AlsoRequiresOnStringValues(
						[]string{
							string(citrixquickdeploy.ADDCATALOGTYPE_MULTI_SESSION),
						},
						path.MatchRelative().AtParent().AtName("max_users_per_vm"),
					),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIf(
						func(ctx context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
							var persona types.String
							resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("persona"), &persona)...)
							resp.RequiresReplace = catalogTypeRequiresReplace(req.ConfigValue, persona)
						},
						"Changing the catalog type replaces the catalog.",
						"Changing the catalog type replaces the catalog.",
					),
				},
			},
			"region": schema.StringAttribute{
				Description: "The Azure region to deploy the managed catalog.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"subscription_name": schema.StringAttribute{
				Description: "The name of the Flex Azure subscription to deploy the managed catalog. Defaults to `Citrix Managed` if omitted.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("Citrix Managed"),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"template_image_id": schema.StringAttribute{
				Description: "The GUID identifier of the template image for creating the managed catalog.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(util.GuidRegex), "must be a valid GUID"),
				},
			},
			"machine_size": schema.StringAttribute{
				Description: "The Azure VM SKU to use for creating machines." +
					"\n\n -> **Note** Machine size is required when `persona` is not specified. When a persona is specified, the machine size associated with the persona is used.",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(
						path.MatchRoot("machine_size"),
						path.MatchRoot("persona"),
					),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"storage_type": schema.StringAttribute{
				Description: "Storage account type used for provisioned virtual machine disks on Azure. Storage types include: `Standard_LRS`, `StandardSSD_LRS` and `Premium_LRS`." +
					"\n\n -> **Note** Storage type is required when `persona` is not specified. When a persona is specified, the storage type associated with the persona is used.",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidator.OneOf(
						util.StandardLRS,
						util.StandardSSDLRS,
						util.Premium_LRS,
					),
					stringvalidator.ExactlyOneOf(
						path.MatchRoot("storage_type"),
						path.MatchRoot("persona"),
					),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"number_of_users": schema.Int64Attribute{
				Description: "Number of users for the catalog. Defaults to `1`.",
				Required:    true,
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
			},
			"max_number_of_users": schema.Int64Attribute{
				Description: "Maximum number of users allowed for the current catalog capacity.",
				Computed:    true,
			},
			"max_users_per_vm": schema.Int64Attribute{
				Description: "Maximum number of concurrent users that could launch session on the same machine. Only allowed to have more than 1 concurrent user when `catalog_type` is `MultiSession`." +
					"\n\n -> **Note** When a persona is specified, the max users per VM associated with the persona is used and this field must not be specified.",
				Optional: true,
				Computed: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"machine_naming_scheme": MachineNamingSchemeModel{}.GetSchema(),
			"power_schedule":        PowerScheduleModel{}.GetSchema(),
			"on_prem_connectivity":  OnPremConnectivityModel{}.GetSchema(),
			"persona": schema.StringAttribute{
				Description: "The name of the persona to be used for the catalog." +
					"\n\n -> **Note** When persona is specified, values for `machine_size`, `storage_type` and `catalog_type` are derived from the persona. Only `catalog_type` can be specified alongside certain personas as an add-on.",
				Optional: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplaceIf(
						func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
							resp.RequiresReplace = personaRequiresReplace(req.StateValue, req.PlanValue)
						},
						"Changing the persona replaces the catalog.",
						"Changing the persona replaces the catalog.",
					),
				},
			},
			"enable_accelerated_networking": schema.BoolAttribute{
				Description: "Whether to enable accelerated networking on the network interfaces of the catalog's machines. The machine size must support accelerated networking. Defaults to `false`. Changing it replaces the catalog." +
					"\n\n -> **Note** A catalog that already has accelerated networking on, such as one created in the console and imported, must set this to `true`, or the catalog is replaced.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (CitrixManagedCatalogResourceModel) GetAttributes() map[string]schema.Attribute {
	return CitrixManagedCatalogResourceModel{}.GetSchema().Attributes
}

func (CitrixManagedCatalogResourceModel) GetAttributesNamesToMask() map[string]bool {
	return map[string]bool{}
}

type MachineNamingSchemeModel struct {
	NamingScheme     types.String `tfsdk:"naming_scheme"`
	NamingSchemeType types.String `tfsdk:"naming_scheme_type"`
}

func (MachineNamingSchemeModel) GetSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: "Rules specifying how Active Directory machine accounts should be created when machines are provisioned." +
			"\n\n~> **Please Note** When importing a `citrix_quickdeploy_catalog` resource, `machine_naming_scheme` must be omitted in the terraform resource body. Explicitly setting it will result in replacing the quick deploy catalog.",
		Optional: true,
		PlanModifiers: []planmodifier.Object{
			objectplanmodifier.RequiresReplace(),
		},
		Attributes: map[string]schema.Attribute{
			"naming_scheme": schema.StringAttribute{
				Description: "Defines the template name for AD accounts created in the identity pool.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.LengthAtMost(15),
				},
			},
			"naming_scheme_type": schema.StringAttribute{
				Description: "Type of naming scheme. This defines the format of the variable part of the AD account names that will be created. Choose between `Numeric` and `Alphabetic`.",
				Required:    true,
				Validators: []validator.String{
					util.GetValidatorFromEnum(citrixorchestration.AllowedAccountNamingSchemeTypeEnumValues),
				},
			},
		},
	}
}

func (MachineNamingSchemeModel) GetAttributes() map[string]schema.Attribute {
	return MachineNamingSchemeModel{}.GetSchema().Attributes
}

func (a MachineNamingSchemeModel) Equals(b MachineNamingSchemeModel) bool {
	return types.String.Equal(a.NamingScheme, b.NamingScheme) && types.String.Equal(a.NamingSchemeType, b.NamingSchemeType)
}

type PowerScheduleModel struct {
	PeakDisconnectedSessionTimeout         types.Int64  `tfsdk:"peak_disconnected_session_timeout"`
	OffPeakDisconnectedSessionTimeout      types.Int64  `tfsdk:"off_peak_disconnected_session_timeout"`
	PeakExtendedDisconnectTimeout          types.Int64  `tfsdk:"peak_extended_disconnect_timeout"`
	OffPeakExtendedDisconnectTimeout       types.Int64  `tfsdk:"off_peak_extended_disconnect_timeout"`
	PeakDisconnectedSessionAction          types.String `tfsdk:"peak_disconnected_session_action"`
	OffPeakDisconnectedSessionAction       types.String `tfsdk:"off_peak_disconnected_session_action"`
	PeakEndTime                            types.Int64  `tfsdk:"peak_end_time"`
	PeakStartTime                          types.Int64  `tfsdk:"peak_start_time"`
	PeakTimeZoneId                         types.String `tfsdk:"peak_time_zone_id"`
	Weekdays                               types.Set    `tfsdk:"weekdays"`
	PowerOffDelay                          types.Int64  `tfsdk:"power_off_delay"`
	SessionTimeout                         types.Int64  `tfsdk:"session_timeout"`
	MultiSessionDisconnectedSessionTimeout types.Int64  `tfsdk:"multi_session_disconnected_session_timeout"`
}

func (PowerScheduleModel) GetSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: "The power management schedule for the Flex catalog.",
		Required:    true,
		Attributes: map[string]schema.Attribute{
			"peak_disconnected_session_timeout": schema.Int64Attribute{
				Description: "The number of minutes before the configured action should be performed after a user session disconnects in peak hours." +
					"\n\n-> **Note** Applies only to Single Session catalogs. ",
				Optional: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(0),
				},
			},
			"off_peak_disconnected_session_timeout": schema.Int64Attribute{
				Description: "The number of minutes before the configured action should be performed after a user session disconnects outside peak hours." +
					"\n\n-> **Note** Applies only to Single Session catalogs. ",
				Optional: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(0),
				},
			},
			"peak_extended_disconnect_timeout": schema.Int64Attribute{
				Description: "The number of minutes after which shutdown should be performed if a user session is suspended the first time in peak hours." +
					"\n\n-> **Note** Applies only to Single Session catalogs. ",
				Optional: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(0),
				},
			},
			"off_peak_extended_disconnect_timeout": schema.Int64Attribute{
				Description: "The number of minutes after which shutdown should be performed if a user session is suspended the first time outside peak hours." +
					"\n\n-> **Note** Applies only to Single Session catalogs. ",
				Optional: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(0),
				},
			},
			"peak_disconnected_session_action": schema.StringAttribute{
				Description: "The action to be performed after a configurable period of a user session disconnecting in peak hours. Choose between `Nothing`, `Suspend`, and `Shutdown`. Default is `Shutdown`." +
					"\n\n-> **Note** Applies only to Single Session catalogs. ",
				Optional: true,
				Validators: []validator.String{
					util.GetValidatorFromEnum(citrixorchestration.AllowedSessionChangeHostingActionEnumValues),
				},
			},
			"off_peak_disconnected_session_action": schema.StringAttribute{
				Description: "The action to be performed after a configurable period of a user session disconnecting outside peak hours. Choose between `Nothing`, `Suspend`, and `Shutdown`. Default is `Shutdown`." +
					"\n\n-> **Note** Applies only to Single Session catalogs. ",
				Optional: true,
				Validators: []validator.String{
					util.GetValidatorFromEnum(citrixorchestration.AllowedSessionChangeHostingActionEnumValues),
				},
			},
			"peak_end_time": schema.Int64Attribute{
				Description: "The end time of peak hours (0-23).",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(16),
				Validators: []validator.Int64{
					int64validator.Between(0, 23),
				},
			},
			"peak_start_time": schema.Int64Attribute{
				Description: "The start time of peak hours (0-23).",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(8),
				Validators: []validator.Int64{
					int64validator.Between(0, 23),
				},
			},
			"peak_time_zone_id": schema.StringAttribute{
				Description: "The time zone for peak hours. Default is `Eastern Standard Time`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("Eastern Standard Time"),
			},
			"weekdays": schema.SetAttribute{
				ElementType: types.StringType,
				Description: "The pattern of days of the week that the power time scheme covers.",
				Optional:    true,
				Computed:    true,
				Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(
						stringvalidator.OneOf(
							"sunday",
							"monday",
							"tuesday",
							"wednesday",
							"thursday",
							"friday",
							"saturday",
						),
					),
				},
			},
			"power_off_delay": schema.Int64Attribute{
				Description: "Delay before machines are powered off, when scaling down. Specified in minutes. " +
					"\n\n~> **Please Note** Applies only to multi-session machines. " +
					"\n\n-> **Note** If not specified, the power-off delay is 30 minutes. You can set it in a range of 0 to 60 minutes. ",
				Optional: true,
				Validators: []validator.Int64{
					int64validator.Between(0, 60),
				},
			},
			"session_timeout": schema.Int64Attribute{
				Description: "The idle timeout in minutes after which sessions are disconnected. Defaults to `15`.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(15),
				Validators: []validator.Int64{
					int64validator.AtLeast(0),
				},
			},
			"multi_session_disconnected_session_timeout": schema.Int64Attribute{
				Description: "The timeout in minutes after which disconnected sessions on multi-session VMs should be logged off. This value is valid only for `MultiSession` catalogs. Defaults to `45` if not specified." +
					"\n\n-> **Note** Applies only to Multi Session catalogs. ",
				Optional: true,
				Validators: []validator.Int64{
					int64validator.AtLeast(0),
				},
			},
		},
	}
}

func (PowerScheduleModel) GetAttributes() map[string]schema.Attribute {
	return PowerScheduleModel{}.GetSchema().Attributes
}

type OnPremConnectivityModel struct {
	OnPremNetworkConnectionId types.String `tfsdk:"onprem_network_connection_id"`
	DomainIdentity            types.Object `tfsdk:"domain_identity"` // MachineDomainIdentityModel
}

func (OnPremConnectivityModel) GetSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: "On-Premises connectivity configuration for creating a domain-joined catalog.",
		Optional:    true,
		Attributes: map[string]schema.Attribute{
			"onprem_network_connection_id": schema.StringAttribute{
				Description: "The GUID identifier of the Network Connection for the on-premises network.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(util.GuidRegex), "must be a valid GUID"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"domain_identity": util.MachineDomainIdentityModel{}.GetCmaSchema(),
		},
	}
}

func (OnPremConnectivityModel) GetAttributes() map[string]schema.Attribute {
	return OnPremConnectivityModel{}.GetSchema().Attributes
}

func (r CitrixManagedCatalogResourceModel) RefreshPropertyValues(ctx context.Context, diagnostics *diag.Diagnostics, catalog *citrixquickdeploy.CatalogOverview, capacity *citrixquickdeploy.CatalogCapacitySettingsModel, region *citrixquickdeploy.DeploymentRegionModel) CitrixManagedCatalogResourceModel {
	r.Id = types.StringValue(catalog.GetId())
	r.Name = types.StringValue(catalog.GetName())
	r.NumberOfUsers = types.Int64Value(int64(catalog.GetNumOfUsers()))
	r.MaxNumberOfUsers = types.Int64Value(int64(catalog.GetMaxNumOfUsers()))

	sessionSupport := catalog.GetSessionSupport()
	allocationType := catalog.GetAllocationType()

	if r.Persona.IsNull() {
		switch sessionSupport {
		case citrixquickdeploy.SESSIONSUPPORT_MULTI_SESSION:
			r.CatalogType = types.StringValue(string(citrixquickdeploy.ADDCATALOGTYPE_MULTI_SESSION))
		case citrixquickdeploy.SESSIONSUPPORT_SINGLE_SESSION:
			switch allocationType {
			case citrixquickdeploy.CATALOGALLOCATIONTYPE_PERMANENT:
				r.CatalogType = types.StringValue(string(citrixquickdeploy.ADDCATALOGTYPE_SINGLE_SESSION_STATIC))
			case citrixquickdeploy.CATALOGALLOCATIONTYPE_RANDOM:
				r.CatalogType = types.StringValue(string(citrixquickdeploy.ADDCATALOGTYPE_SINGLE_SESSION_RANDOM))
			}
		}
	}

	r.SubscriptionName = types.StringValue(catalog.GetSubscriptionName())
	if region == nil || r.shouldSetRegion(*region) {
		// Set region only if region is not set in state, or inconsistent with plan
		// If region is nil, it will not be consistent with plan
		r.Region = types.StringValue(catalog.GetRegion())
	}
	r.TemplateImageId = types.StringValue(catalog.GetImageId())
	r.EnableAcceleratedNetworking = types.BoolValue(catalog.GetEnableAcceleratedNetworking())
	computerWorker := capacity.GetComputeWorker()
	r.MachineSize = types.StringValue(computerWorker.GetInstanceTypeId())
	r.StorageType = types.StringValue(string(computerWorker.GetStorageType()))
	r.MaxUsersPerVm = types.Int64Value(int64(computerWorker.GetMaxUsersPerVM()))

	r = r.updatePlanWithPowerSchedule(ctx, diagnostics, capacity)

	// Refresh on-prem connectivity if domain joined
	if catalog.GetVnetPeeringId() != "" {
		r = r.updatePlanWithOnPremConnectivity(ctx, diagnostics, catalog)
	}

	return r
}

func (r CitrixManagedCatalogResourceModel) updatePlanWithPowerSchedule(ctx context.Context, diagnostics *diag.Diagnostics, capacity *citrixquickdeploy.CatalogCapacitySettingsModel) CitrixManagedCatalogResourceModel {
	scaleSettings := capacity.GetScaleSettings()
	powerSchedule := util.ObjectValueToTypedObject[PowerScheduleModel](ctx, diagnostics, r.PowerSchedule)

	powerSchedule.PeakStartTime = types.Int64Value(int64(scaleSettings.GetPeakStartTime()))
	powerSchedule.PeakEndTime = types.Int64Value(int64(scaleSettings.GetPeakEndTime()))
	powerSchedule.PeakTimeZoneId = types.StringValue(scaleSettings.GetPeakTimeZoneId())
	powerSchedule.SessionTimeout = types.Int64Value(int64(capacity.GetSessionTimeout()))

	if !powerSchedule.PeakDisconnectedSessionAction.IsNull() {
		powerSchedule.PeakDisconnectedSessionAction = types.StringValue(string(scaleSettings.GetPeakDisconnectedSessionAction()))
	}
	if !powerSchedule.OffPeakDisconnectedSessionAction.IsNull() {
		powerSchedule.OffPeakDisconnectedSessionAction = types.StringValue(string(scaleSettings.GetOffPeakDisconnectedSessionAction()))
	}
	if !powerSchedule.PeakDisconnectedSessionTimeout.IsNull() {
		powerSchedule.PeakDisconnectedSessionTimeout = types.Int64Value(int64(scaleSettings.GetPeakDisconnectedSessionTimeout()))
	}
	if !powerSchedule.OffPeakDisconnectedSessionTimeout.IsNull() {
		powerSchedule.OffPeakDisconnectedSessionTimeout = types.Int64Value(int64(scaleSettings.GetOffPeakDisconnectedSessionTimeout()))
	}
	if !powerSchedule.PeakExtendedDisconnectTimeout.IsNull() {
		powerSchedule.PeakExtendedDisconnectTimeout = types.Int64Value(int64(scaleSettings.GetPeakExtendedDisconnectTimeoutMinutes()))
	}
	if !powerSchedule.OffPeakExtendedDisconnectTimeout.IsNull() {
		powerSchedule.OffPeakExtendedDisconnectTimeout = types.Int64Value(int64(scaleSettings.GetOffPeakExtendedDisconnectTimeoutMinutes()))
	}

	if !powerSchedule.PowerOffDelay.IsNull() {
		powerSchedule.PowerOffDelay = types.Int64Value(int64(scaleSettings.GetPowerOffDelay()))
	}

	if !powerSchedule.MultiSessionDisconnectedSessionTimeout.IsNull() {
		powerSchedule.MultiSessionDisconnectedSessionTimeout = types.Int64Value(int64(capacity.GetMultiSessionDisconnectedSessionTimeout()))
	}

	weekdayString := scaleSettings.GetWeekdaysString()
	weekdays := []string{}
	if weekdayString != "" {
		weekdays = strings.Split(weekdayString, ",")
	}
	powerSchedule.Weekdays = util.StringArrayToStringSet(ctx, diagnostics, weekdays)

	r.PowerSchedule = util.TypedObjectToObjectValue(ctx, diagnostics, powerSchedule)
	return r
}

func (r CitrixManagedCatalogResourceModel) shouldSetRegion(region citrixquickdeploy.DeploymentRegionModel) bool {
	// Always store name in state for the first time, but allow either if already specified in state or plan
	return r.Region.ValueString() == "" ||
		(!strings.EqualFold(r.Region.ValueString(), region.GetName()) && !strings.EqualFold(r.Region.ValueString(), region.GetId()))
}

func (r CitrixManagedCatalogResourceModel) updatePlanWithOnPremConnectivity(ctx context.Context, diagnostics *diag.Diagnostics, catalog *citrixquickdeploy.CatalogOverview) CitrixManagedCatalogResourceModel {
	onPremConnectivity := util.ObjectValueToTypedObject[OnPremConnectivityModel](ctx, diagnostics, r.OnPremConnectivity)

	onPremConnectivity.OnPremNetworkConnectionId = types.StringValue(catalog.GetVnetPeeringId())

	r.OnPremConnectivity = util.TypedObjectToObjectValue(ctx, diagnostics, onPremConnectivity)
	return r
}

// withReadBackDomainIdentity fills the domain identity from the catalog when the state has none, as after an import,
// so a matching configuration doesn't replace the catalog. Only Read calls it: Create and Update write the planned
// identity, and filling it there would contradict a plan without one. The password can't be read back and stays
// empty until an apply stores it.
func (r CitrixManagedCatalogResourceModel) withReadBackDomainIdentity(ctx context.Context, diagnostics *diag.Diagnostics, catalog *citrixquickdeploy.CatalogOverview) CitrixManagedCatalogResourceModel {
	if r.OnPremConnectivity.IsNull() || !catalog.GetDomainJoined() || catalog.GetDomainName() == "" {
		return r
	}
	onPremConnectivity := util.ObjectValueToTypedObject[OnPremConnectivityModel](ctx, diagnostics, r.OnPremConnectivity)
	if !onPremConnectivity.DomainIdentity.IsNull() {
		return r
	}

	onPremConnectivity.DomainIdentity = util.TypedObjectToObjectValue(ctx, diagnostics, util.MachineDomainIdentityModel{
		Domain:                 types.StringValue(catalog.GetDomainName()),
		Ou:                     stringValueOrNull(catalog.GetDomainOU()),
		ServiceAccountDomain:   types.StringNull(),
		ServiceAccount:         stringValueOrNull(catalog.GetDomainServiceAccount()),
		ServiceAccountPassword: types.StringNull(),
		ServiceAccountId:       types.StringNull(),
	})
	r.OnPremConnectivity = util.TypedObjectToObjectValue(ctx, diagnostics, onPremConnectivity)
	return r
}

func stringValueOrNull(value string) types.String {
	if value == "" {
		return types.StringNull()
	}
	return types.StringValue(value)
}
