// Copyright © 2026. Citrix Systems, Inc.

package cc_identity_providers

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
)

func TestCertFilePathRequiresReplace(t *testing.T) {
	tests := []struct {
		name            string
		stateValue      types.String
		configValue     types.String
		requiresReplace bool
	}{
		{
			name:            "set after import",
			stateValue:      types.StringNull(),
			configValue:     types.StringValue("./certs/okta.cer"),
			requiresReplace: false,
		},
		{
			name:            "path changed",
			stateValue:      types.StringValue("./certs/old.cer"),
			configValue:     types.StringValue("./certs/new.cer"),
			requiresReplace: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := planmodifier.StringRequest{
				StateValue:  tt.stateValue,
				ConfigValue: tt.configValue,
				PlanValue:   tt.configValue,
			}
			resp := &stringplanmodifier.RequiresReplaceIfFuncResponse{}

			certFilePathRequiresReplace(context.Background(), req, resp)

			assert.Equal(t, tt.requiresReplace, resp.RequiresReplace)
		})
	}
}
