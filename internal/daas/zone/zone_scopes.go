// Copyright © 2026. Citrix Systems, Inc.

package zone

import (
	"context"

	citrixdaasclient "github.com/citrix/citrix-daas-rest-go/client"
	"github.com/citrix/terraform-provider-citrix/internal/util"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const zoneScopesFeature = "Assigning admin scopes to zones"

// checkZoneScopesSupport reports whether admin scopes can be assigned to zones for the
// connected site, recording a diagnostic when they cannot. Only on-premises sites are
// checked, since every cloud site is already past the Orchestration version that added them.
func checkZoneScopesSupport(client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics, errorSummary string) bool {
	if client == nil || client.ClientConfig == nil || client.AuthConfig == nil || !client.AuthConfig.OnPremises {
		return true
	}

	return util.CheckProductVersion(client, diagnostics,
		0, util.ScopableZonesOnPremOrchestrationApiVersion,
		util.ScopableZonesProductMajorVersion, util.ScopableZonesProductMinorVersion,
		errorSummary, zoneScopesFeature)
}

// applyZoneScopes sets the scopes on a zone request body. The attribute is optional without
// being computed, so a configuration without scopes means the zone should have none rather
// than that its scopes are unmanaged, and the request always states the full set.
//
// StringSetToStringArray returns nil for a null set and a nil slice is omitted from the
// request entirely, which would leave the existing scopes in place, so no scopes has to be
// sent as an explicit empty slice.
//
// Older on-premises sites do not know the field. ModifyPlan rejects configured scopes for
// them, so the field is left out instead of sending an empty list they cannot accept.
func applyZoneScopes(ctx context.Context, client *citrixdaasclient.CitrixDaasClient, diagnostics *diag.Diagnostics, plannedScopes types.Set, setScopes func([]string)) {
	var unsupported diag.Diagnostics
	if !checkZoneScopesSupport(client, &unsupported, "") {
		return
	}

	scopes := []string{}
	if !plannedScopes.IsNull() {
		scopes = util.StringSetToStringArray(ctx, diagnostics, plannedScopes)
	}

	setScopes(scopes)
}
