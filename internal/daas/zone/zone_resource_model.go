// Copyright © 2026. Citrix Systems, Inc.

package zone

import (
	"context"
	"regexp"

	"github.com/citrix/citrix-daas-rest-go/citrixorchestration"
	"github.com/citrix/terraform-provider-citrix/internal/util"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ZoneResourceModel maps the resource schema data.
type ZoneResourceModel struct {
	Id                 types.String `tfsdk:"id"`
	Name               types.String `tfsdk:"name"`
	ResourceLocationId types.String `tfsdk:"resource_location_id"`
	Description        types.String `tfsdk:"description"`
	Metadata           types.List   `tfsdk:"metadata"` // []utils.NameValueStringPairModel
	Scopes             types.Set    `tfsdk:"scopes"`   // Set[string]
}

func (ZoneResourceModel) GetSchema() schema.Schema {
	return schema.Schema{
		Description: "CVAD --- Manages a zone. " +
			"\n\n~> **Please Note** For Citrix Cloud customers, Citrix Cloud automatically creates the zone when its resource location is created, and automatically deletes it after the resource location is deleted. " +
			"This resource adopts the existing zone and manages its description and metadata. For on-premises customers there is no resource location, and this resource creates and deletes the zone directly." +
			"\n\n~> **Please Note** For Citrix Cloud Customer, Citrix Cloud Resource Location permissions are required to manage DaaS Zones.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "GUID identifier of the zone.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Name of the zone. " +
					"\n\n-> **Note** For Citrix Cloud Customer, `name` is not allowed to be used for creating zone and is computed only. Use `resource_location_id` to create zone Instead.",
				Optional: true,
				Computed: true,
			},
			"resource_location_id": schema.StringAttribute{
				Description: "GUID identifier off the resource location the zone belongs to. Only applies to Citrix Cloud customers. " +
					"\n\n-> **Note** When using `resource_location_id`, ensure that the resource location is already created, or the value must be a reference to a [`citrix_cloud_resource_location`](https://registry.terraform.io/providers/citrix/citrix/latest/docs/resources/cloud_resource_location)'s `id` property.",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(path.MatchRoot("name")),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"description": schema.StringAttribute{
				Description: "Description of the zone. " +
					"\n\n-> **Note** For Citrix Cloud customer, ensure this matches the description of the existing zone behind the `resource_location_id` that needs to be used.",
				Optional: true,
				Computed: true,
			},
			"metadata": util.GetMetadataListSchema("Zone"),
			"scopes": schema.SetAttribute{
				ElementType: types.StringType,
				Description: "The IDs of the scopes for the zone to be a part of. " +
					"\n\n-> **Note** For on-premises customers, scopes are supported from CVAD 2511 onwards.",
				Optional: true,
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(
						validator.String(
							stringvalidator.RegexMatches(regexp.MustCompile(util.GuidRegex), "must be specified with ID in GUID format"),
						),
						validator.String(
							stringvalidator.NoneOfCaseInsensitive(
								util.AllScopeId,
								util.AnyScopeId,
							),
						),
					),
					setvalidator.SizeAtLeast(1),
				},
			},
		},
	}
}

func (ZoneResourceModel) GetAttributes() map[string]schema.Attribute {
	return ZoneResourceModel{}.GetSchema().Attributes
}

func (ZoneResourceModel) GetAttributesNamesToMask() map[string]bool {
	return map[string]bool{}
}

func (r ZoneResourceModel) RefreshPropertyValues(ctx context.Context, diags *diag.Diagnostics, zone *citrixorchestration.ZoneDetailResponseModel, onpremises bool) ZoneResourceModel {
	// Overwrite zone with refreshed state
	r.Id = types.StringValue(zone.GetId())
	r.Name = types.StringValue(zone.GetName())
	r.Description = types.StringValue(zone.GetDescription())

	if zone.ResourceLocation != nil {
		resourceLocation := zone.GetResourceLocation()
		r.ResourceLocationId = types.StringValue(resourceLocation.GetId())
	} else {
		r.ResourceLocationId = types.StringNull()
	}

	effectiveMetadata := util.GetEffectiveMetadata(util.ObjectListToTypedArray[util.NameValueStringPairModel](ctx, diags, r.Metadata), zone.GetMetadata())

	if len(effectiveMetadata) > 0 {
		r.Metadata = util.RefreshListValueProperties[util.NameValueStringPairModel, citrixorchestration.NameValueStringPairModel](ctx, diags, r.Metadata, effectiveMetadata, util.GetOrchestrationNameValueStringPairKey)
	} else {
		r.Metadata = util.TypedArrayToObjectList[util.NameValueStringPairModel](ctx, diags, nil)
	}

	r.Scopes = util.RefreshConfiguredScopes(ctx, diags, zone.GetScopes(), r.Scopes)

	return r
}
