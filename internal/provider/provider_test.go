// Copyright © 2026. Citrix Systems, Inc.

package provider

import (
	"context"
	"testing"

	citrixclient "github.com/citrix/citrix-daas-rest-go/client"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
)

func TestValidateAndInitializeStorefrontClient_Valid(t *testing.T) {
	tests := []struct {
		name     string
		username string
		password string
	}{
		{name: "Explicit credentials", username: "admin", password: "secret"}, // gitleaks:allow
		{name: "Current Windows credentials", username: "", password: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &citrixclient.CitrixDaasClient{}
			resp := &provider.ConfigureResponse{}

			validateAndInitializeStorefrontClient(context.Background(), resp, client, "host", tt.username, tt.password, false)

			assert.False(t, resp.Diagnostics.HasError())
			assert.NotNil(t, client.StorefrontClient)
		})
	}
}

func TestValidateStorefrontCredentialsKnown(t *testing.T) {
	tests := []struct {
		name          string
		username      types.String
		password      types.String
		expectedError bool
	}{
		{name: "Both known", username: types.StringValue("admin"), password: types.StringValue("secret"), expectedError: false}, // gitleaks:allow
		{name: "Both null", username: types.StringNull(), password: types.StringNull(), expectedError: false},
		{name: "Unknown username", username: types.StringUnknown(), password: types.StringNull(), expectedError: true},
		{name: "Unknown password", username: types.StringNull(), password: types.StringUnknown(), expectedError: true},
		{name: "Both unknown", username: types.StringUnknown(), password: types.StringUnknown(), expectedError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &provider.ConfigureResponse{}

			validateStorefrontCredentialsKnown(resp, &storefrontConfig{ADadminUserName: tt.username, AdAdminPassword: tt.password})

			assert.Equal(t, tt.expectedError, resp.Diagnostics.HasError())
		})
	}
}

func TestValidateAndInitializeStorefrontClient_Invalid(t *testing.T) {
	tests := []struct {
		name     string
		computer string
		username string
		password string
	}{
		{name: "Missing computer name", computer: "", username: "admin", password: "secret"},    // gitleaks:allow
		{name: "Username without password", computer: "host", username: "admin", password: ""},  // gitleaks:allow
		{name: "Password without username", computer: "host", username: "", password: "secret"}, // gitleaks:allow
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &citrixclient.CitrixDaasClient{}
			resp := &provider.ConfigureResponse{}

			validateAndInitializeStorefrontClient(context.Background(), resp, client, tt.computer, tt.username, tt.password, false)

			assert.True(t, resp.Diagnostics.HasError())
			assert.Nil(t, client.StorefrontClient)
		})
	}
}
