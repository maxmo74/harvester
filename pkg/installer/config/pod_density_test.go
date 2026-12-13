package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEffectiveMaxPodsAndNodeCIDRMaskSize(t *testing.T) {
	c := NewHarvesterConfig()
	// omitted -> upstream defaults
	assert.Equal(t, MaxPods, c.EffectiveMaxPods())
	assert.Equal(t, DefaultNodeCIDRMaskSize, c.EffectiveNodeCIDRMaskSize())

	c.MaxPods = 500
	c.NodeCIDRMaskSize = 22
	assert.Equal(t, 500, c.EffectiveMaxPods())
	assert.Equal(t, 22, c.EffectiveNodeCIDRMaskSize())
}

func TestGetKubeletArgsUsesEffectiveMaxPods(t *testing.T) {
	c := NewHarvesterConfig()
	args, err := c.GetKubeletArgs()
	require.NoError(t, err)
	assert.Contains(t, args, "max-pods=200") // default preserved

	c.MaxPods = 500
	args, err = c.GetKubeletArgs()
	require.NoError(t, err)
	assert.Contains(t, args, "max-pods=500")
	assert.NotContains(t, args, "max-pods=200")
}

func TestValidateClusterNetworking(t *testing.T) {
	tests := []struct {
		name    string
		podCIDR string
		mask    int
		pods    int
		wantErr bool
	}{
		{"defaults omitted", "", 0, 0, false},
		{"/24+200", "10.52.0.0/16", 24, 200, false},
		{"/24+240", "10.52.0.0/16", 24, 240, false},
		{"/24+500 reject", "10.52.0.0/16", 24, 500, true},
		{"/23+400", "10.52.0.0/16", 23, 400, false},
		{"/23+600 reject", "10.52.0.0/16", 23, 600, true},
		{"/22+500", "10.52.0.0/16", 22, 500, false},
		{"/22+600", "10.52.0.0/16", 22, 600, false},
		{"/21+1000", "10.52.0.0/16", 21, 1000, false},
		{"negative pods reject", "10.52.0.0/16", 22, -1, true},
		{"ceiling reject", "10.52.0.0/16", 21, MaxPodsCeiling + 1, true},
		{"mask too small reject", "10.52.0.0/16", 20, 500, true},
		{"mask too large reject", "10.52.0.0/16", 25, 500, true},
		{"non-/16 pool /20 mask /22 ok", "10.52.0.0/20", 22, 500, false},
		{"mask shorter than pool reject", "10.52.0.0/22", 21, 500, true},
		{"ipv6 with IPv4 options", "2001:db8::/64", 22, 500, true},
		{"ipv6 without options", "2001:db8::/64", 0, 0, false},
		{"malformed pool", "invalid", 22, 500, true},
		{"/23 exact capacity", "", 23, 496, false},
		{"/23 overflow", "", 23, 497, true},
		{"/22 ceiling", "", 22, 1000, false},
		{"/22 above ceiling", "", 22, 1001, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := NewHarvesterConfig()
			c.ClusterPodCIDR = tc.podCIDR
			c.NodeCIDRMaskSize = tc.mask
			c.MaxPods = tc.pods

			err := c.ValidateClusterNetworking()
			if tc.wantErr {
				assert.Error(t, err, "expected error for %s", tc.name)
			} else {
				assert.NoError(t, err, "expected no error for %s", tc.name)
			}
		})
	}
}

func TestPodDensityWarning(t *testing.T) {
	c := NewHarvesterConfig()
	c.Install.Mode = ModeCreate
	for _, pods := range []int{0, 150, 200} {
		c.MaxPods = pods
		assert.Empty(t, c.PodDensityWarning())
	}
	c.MaxPods = 201
	assert.Contains(t, c.PodDensityWarning(), "201 (default 200)")
	c.Install.Mode = ModeJoin
	c.MaxPods = 500
	assert.Contains(t, c.PodDensityWarning(), "logical CPUs")
	c.SkipChecks = true
	assert.Empty(t, c.PodDensityWarning())
	c.SkipChecks = false
	c.Install.Mode = ""
	assert.Empty(t, c.PodDensityWarning())
}

func TestPodDensityRendering(t *testing.T) {
	c := NewHarvesterConfig()
	for _, name := range []string{"rke2-90-harvester-agent.yaml", "rke2-90-harvester-server.yaml", "rancherd-10-harvester.yaml"} {
		t.Run(name, func(t *testing.T) {
			c.NodeCIDRMaskSize, c.MaxPods = 0, 0
			defaults, err := render(name, c)
			require.NoError(t, err)
			assert.NotContains(t, defaults, "nodeCIDRMaskSize:")
			assert.NotContains(t, defaults, "node-cidr-mask-size-ipv4=")
			c.NodeCIDRMaskSize, c.MaxPods = 22, 500
			configured, err := render(name, c)
			require.NoError(t, err)
			if name == "rancherd-10-harvester.yaml" {
				assert.Contains(t, configured, "promote:\n        nodeCIDRMaskSize: 22")
				return
			}
			assert.Contains(t, defaults, "max-pods=200")
			assert.Contains(t, configured, "max-pods=500")
			if name == "rke2-90-harvester-server.yaml" {
				assert.Contains(t, configured, "node-cidr-mask-size-ipv4=22")
			} else {
				assert.NotContains(t, configured, "node-cidr-mask-size-ipv4=")
			}
		})
	}
}

func TestSuggestedNodeCIDRMaskSize(t *testing.T) {
	// capacity with the 16-address reserve: /24=240, /23=496, /22=1008, /21=2032
	assert.Equal(t, 24, suggestedNodeCIDRMaskSize(200))
	assert.Equal(t, 23, suggestedNodeCIDRMaskSize(496)) // fits /23 exactly
	assert.Equal(t, 22, suggestedNodeCIDRMaskSize(500)) // 500 > 496 -> /22
	assert.Equal(t, 22, suggestedNodeCIDRMaskSize(600))
	assert.Equal(t, 22, suggestedNodeCIDRMaskSize(1000)) // /22 (1008) already fits 1000
	assert.Equal(t, 21, suggestedNodeCIDRMaskSize(1500)) // >1008 -> /21
}
