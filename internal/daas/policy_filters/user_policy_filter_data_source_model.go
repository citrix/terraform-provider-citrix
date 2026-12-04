// Copyright © 2026. Citrix Systems, Inc.

package policy_filters

import (
	"context"
	"regexp"

	"github.com/citrix/citrix-daas-rest-go/citrixorchestration"
	"github.com/citrix/terraform-provider-citrix/internal/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// UserFilterDataSourceModel omits the resource's user attribute, which only exists in configuration.
type UserFilterDataSourceModel struct {
	Id       types.String `tfsdk:"id"`
	PolicyId types.String `tfsdk:"policy_id"`
	Allowed  types.Bool   `tfsdk:"allowed"`
	Enabled  types.Bool   `tfsdk:"enabled"`
	UserSid  types.String `tfsdk:"sid"`
}

func (UserFilterModel) GetDataSourceSchema() schema.Schema {
	return UserFilterDataSourceModel{}.GetDataSourceSchema()
}

func (UserFilterModel) GetDataSourceNestedAttributeObjectSchema() schema.NestedAttributeObject {
	return UserFilterDataSourceModel{}.GetDataSourceNestedAttributeObjectSchema()
}

func (UserFilterModel) GetDataSourceAttributes() map[string]schema.Attribute {
	return UserFilterDataSourceModel{}.GetDataSourceAttributes()
}

func (UserFilterDataSourceModel) GetDataSourceSchema() schema.Schema {
	return schema.Schema{
		Description: getPolicyFilterDataSourceDescription("User"),
		Attributes:  UserFilterDataSourceModel{}.GetDataSourceAttributes(),
	}
}

func (UserFilterDataSourceModel) GetDataSourceNestedAttributeObjectSchema() schema.NestedAttributeObject {
	return schema.NestedAttributeObject{
		Attributes: UserFilterDataSourceModel{}.GetDataSourceAttributes(),
	}
}

func (UserFilterDataSourceModel) GetDataSourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"id": schema.StringAttribute{
			Description: "Id of the user policy filter.",
			Required:    true,
			Validators: []validator.String{
				stringvalidator.RegexMatches(regexp.MustCompile(util.GuidRegex), "must be specified with ID in GUID format"),
			},
		},
		"policy_id": schema.StringAttribute{
			Description: "Id of the policy to which the filter belongs.",
			Computed:    true,
		},
		"enabled": schema.BoolAttribute{
			Description: "Indicate whether the filter is being enabled.",
			Computed:    true,
		},
		"allowed": schema.BoolAttribute{
			Description: "Indicate the filtered policy is allowed or denied if the filter condition is met.",
			Computed:    true,
		},
		"sid": schema.StringAttribute{
			Description: "SID of the user or user group to be filtered.",
			Computed:    true,
		},
	}
}

func (r UserFilterDataSourceModel) RefreshPropertyValues(ctx context.Context, diags *diag.Diagnostics, filter citrixorchestration.FilterResponse) UserFilterDataSourceModel {
	r.Id = types.StringValue(filter.GetFilterGuid())
	r.PolicyId = types.StringValue(filter.GetPolicyGuid())
	r.Allowed = types.BoolValue(filter.GetIsAllowed())
	r.Enabled = types.BoolValue(filter.GetIsEnabled())
	r.UserSid = types.StringValue(filter.GetFilterData())

	return r
}
