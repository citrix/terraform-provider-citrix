// Copyright © 2026. Citrix Systems, Inc.

package util

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
)

func TestDomainRequiresReplace(t *testing.T) {
	assert.False(t, DomainRequiresReplace(types.StringValue("corp.example.com"), types.StringValue("CORP.EXAMPLE.COM")), "case-only difference")
	assert.True(t, DomainRequiresReplace(types.StringValue("corp.example.com"), types.StringValue("other.example.com")), "different domain")
	assert.True(t, DomainRequiresReplace(types.StringValue("corp.example.com"), types.StringUnknown()), "domain not known until apply")
}
