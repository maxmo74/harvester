package config

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/harvester/harvester/pkg/installer/util"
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
		{"below minimum", "", 24, 199, true},
		{"/24+240", "10.52.0.0/16", 24, 240, false},
		{"/24+241", "", 24, 241, true},
		{"prefix alone preserves 200", "", 21, 0, false},
		{"limit alone uses /24", "", 0, 241, true},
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
		{"/22 exact capacity", "", 22, 1008, false},
		{"/22 overflow", "", 22, 1009, true},
		{"/21 ceiling", "", 21, 2000, false},
		{"/21 above ceiling", "", 21, 2001, true},
		{"negative mask", "", -1, 0, true},
		{"dual-stack defaults", DefaultDualStackPodCIDR, 0, 0, false},
		{"dual pool without dual families", DefaultDualStackPodCIDR, 22, 500, true},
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

func TestPodDensityInputs(t *testing.T) {
	for _, data := range []string{
		"install:\n  node_cidr_mask_size: 22\n  max_pods: 500\n",
		"install:\n  nodeCidrMaskSize: 22\n  maxPods: 500\n",
	} {
		c, err := LoadHarvesterConfig([]byte(data))
		require.NoError(t, err)
		assert.Equal(t, 22, c.NodeCIDRMaskSize)
		assert.Equal(t, 500, c.MaxPods)
	}
	args, err := util.ParseCmdLine("harvester.install.node_cidr_mask_size=22 harvester.install.max_pods=500", "harvester")
	require.NoError(t, err)
	c, err := readConfigFromMap(args)
	require.NoError(t, err)
	assert.Equal(t, 22, c.NodeCIDRMaskSize)
	assert.Equal(t, 500, c.MaxPods)
}

func TestPodDensityFixedPool(t *testing.T) {
	pool := netip.MustParsePrefix("10.52.0.0/16")
	for _, tc := range []struct{ mask, nodes, capacity int }{
		{24, 256, 240}, {23, 128, 496}, {22, 64, 1008}, {21, 32, 2000},
	} {
		assert.Equal(t, tc.nodes, nodeSubnetCount(pool, tc.mask))
		assert.Equal(t, tc.capacity, nodePodCapacity(tc.mask))
		c := NewHarvesterConfig()
		c.NodeCIDRMaskSize, c.MaxPods = tc.mask, tc.capacity
		require.NoError(t, c.ValidateClusterNetworking())
		assert.Empty(t, c.ClusterPodCIDR, "validation must not set the cluster CIDR")
		server, err := render("rke2-90-harvester-server.yaml", c)
		require.NoError(t, err)
		assert.Contains(t, server, "cluster-cidr: 10.52.0.0/16\n")
	}
}

func TestPodDensityCustomNetworkYAML(t *testing.T) {
	c, err := LoadHarvesterConfig([]byte(`install:
  mode: create
  ip_families: [IPv4, IPv6]
  cluster_pod_cidr: "172.20.0.0/19,fdab:10::/60"
  cluster_service_cidr: "172.21.0.0/20,fdab:11::/114"
  cluster_dns: "172.21.0.42,fdab:11::2a"
  node_cidr_mask_size: 22
  max_pods: 500
`))
	require.NoError(t, err)
	require.NoError(t, c.ValidateClusterNetworking())
	assert.Contains(t, c.PodDensityWarning(), "8 nodes")
	for _, tmpl := range []string{"rke2-90-harvester-server.yaml", "rancherd-10-harvester.yaml"} {
		out, err := render(tmpl, c)
		require.NoError(t, err)
		assert.Contains(t, out, "172.20.0.0/19,fdab:10::/60")
		assert.Contains(t, out, "172.21.0.0/20,fdab:11::/114")
		assert.Contains(t, out, "172.21.0.42,fdab:11::2a")
	}
	c.ClusterDNS = ""
	require.ErrorContains(t, c.ValidateClusterNetworking(), "not in the service CIDR")
	c.Install.IPFamilies = []string{IPFamilyIPv4}
	c.ClusterPodCIDR, c.ClusterServiceCIDR = "172.20.0.0/19", "172.21.0.0/20"
	require.ErrorContains(t, c.ValidateClusterNetworking(), "not in the service CIDR")
	c.ClusterDNS = "172.21.0.42"
	require.NoError(t, c.ValidateClusterNetworking())
}

func TestPodDensityPreservesClusterNetworks(t *testing.T) {
	for _, tc := range []struct {
		name, podPool, services, dns string
		families                     []string
		mask, limit                  int
	}{
		{"custom IPv4 pools", "10.96.0.0/16", "10.97.0.0/16", "10.97.0.10", []string{IPFamilyIPv4}, 22, 500},
		{"IPv4 first dual stack", DefaultDualStackPodCIDR, DefaultDualStackServiceCIDR, DefaultDualStackClusterDNS, []string{IPFamilyIPv4, IPFamilyIPv6}, 0, 0},
		{"custom dual stack", "10.96.0.0/16,fd96::/56", "10.97.0.0/16,fd97::/112", "10.97.0.10,fd97::a", []string{IPFamilyIPv4, IPFamilyIPv6}, 22, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := NewHarvesterConfig()
			c.Install.Mode = ModeCreate
			c.Install.IPFamilies = tc.families
			c.ClusterPodCIDR, c.ClusterServiceCIDR, c.ClusterDNS = tc.podPool, tc.services, tc.dns
			c.NodeCIDRMaskSize, c.MaxPods = tc.mask, tc.limit
			require.NoError(t, c.ValidateClusterNetworking())
			server, err := render("rke2-90-harvester-server.yaml", c)
			require.NoError(t, err)
			var values map[string]any
			require.NoError(t, yaml.Unmarshal([]byte(server), &values))
			assert.Equal(t, tc.podPool, values["cluster-cidr"])
			assert.Equal(t, tc.services, values["service-cidr"])
			assert.Equal(t, tc.dns, values["cluster-dns"])
			chart, err := render("rancherd-10-harvester.yaml", c)
			require.NoError(t, err)
			assert.Contains(t, chart, "clusterPodCIDR: "+tc.podPool+"\n")
			assert.Contains(t, chart, "clusterServiceCIDR: "+tc.services+"\n")
			assert.Contains(t, chart, "clusterDNS: "+tc.dns+"\n")
			if tc.mask == 0 {
				assert.NotContains(t, chart, "nodeCIDRMaskSize:")
				assert.NotContains(t, values, "kube-controller-manager-arg")
				assert.Contains(t, values["kubelet-arg"], "max-pods=200")
			} else {
				assert.Contains(t, chart, "nodeCIDRMaskSize: 22")
				assert.Equal(t, []any{"node-cidr-mask-size-ipv4=22"}, values["kube-controller-manager-arg"])
				assert.Contains(t, values["kubelet-arg"], "max-pods=500")
			}
		})
	}
}

func TestPodDensityFamiliesAndPool(t *testing.T) {
	for _, mode := range []string{ModeCreate, ModeJoin} {
		c := NewHarvesterConfig()
		c.Install.Mode = mode
		c.SkipChecks = true
		c.Install.IPFamilies = []string{IPFamilyIPv4, IPFamilyIPv6}
		require.NoError(t, c.ValidateClusterNetworking())
		c.MaxPods = 200
		require.NoError(t, c.ValidateClusterNetworking())
		c.Install.IPFamilies = []string{IPFamilyIPv6, IPFamilyIPv4}
		require.Error(t, c.ValidateClusterNetworking())
		c.Install.IPFamilies = []string{IPFamilyIPv6}
		require.Error(t, c.ValidateClusterNetworking())
		c.Install.IPFamilies = nil
		c.ClusterPodCIDR = "10.52.0.0/24"
		c.MaxPods = 500
		err := c.ValidateClusterNetworking()
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "/22")
		c.ClusterPodCIDR = DefaultPodCIDR
		c.NodeCIDRMaskSize = 22
		require.NoError(t, c.ValidateClusterNetworking())
		assert.Equal(t, DefaultPodCIDR, c.ClusterPodCIDR)
	}
}

func TestPodDensityDualStack(t *testing.T) {
	c, err := LoadHarvesterConfig([]byte("install:\n  mode: create\n  ip_families: [IPv4, IPv6]\n  node_cidr_mask_size: 22\n  max_pods: 500\n"))
	require.NoError(t, err)
	require.True(t, c.Install.IsDualStackEnabled())
	require.NoError(t, c.ValidateClusterNetworking())
	assert.Contains(t, c.PodDensityWarning(), "64 nodes")
	server, err := render("rke2-90-harvester-server.yaml", c)
	require.NoError(t, err)
	assert.Contains(t, server, "cluster-cidr: "+DefaultDualStackPodCIDR)
	assert.Contains(t, server, "service-cidr: "+DefaultDualStackServiceCIDR)
	assert.Contains(t, server, "cluster-dns: "+DefaultDualStackClusterDNS)
	assert.Contains(t, server, "node-cidr-mask-size-ipv4=22")
	assert.NotContains(t, server, "node-cidr-mask-size-ipv6")
	for _, invalid := range []string{"fd52::/56,10.52.0.0/16", "10.52.0.0/16", "10.52.0.0/16,fd52::/47", "10.52.0.0/16,fd52::/65", "10.52.0.0/16,invalid", "10.52.0.0/16,fd53::/56"} {
		c.ClusterPodCIDR = invalid
		require.Error(t, c.ValidateClusterNetworking(), invalid)
	}
	c.ClusterPodCIDR = "10.52.0.0/16,fd52::/63"
	require.NoError(t, c.ValidateClusterNetworking())
	assert.Contains(t, c.PodDensityWarning(), "2 nodes")
	assert.Contains(t, c.PodDensityWarning(), "Insufficient subnets")
	c.ClusterServiceCIDR = DefaultServiceCIDR
	require.Error(t, c.ValidateClusterNetworking())
	c.ClusterServiceCIDR, c.ClusterDNS = DefaultDualStackServiceCIDR, "10.53.0.10,fd54::a"
	require.Error(t, c.ValidateClusterNetworking())
	c.ClusterDNS = DefaultClusterDNS // upstream permits IPv4-only DNS
	c.NodeCIDRMaskSize = 24
	require.ErrorContains(t, c.ValidateClusterNetworking(), "/24 budget")
	c.NodeCIDRMaskSize, c.MaxPods = 21, 2000
	require.NoError(t, c.ValidateClusterNetworking())
}

func TestPodDensityProvisioning(t *testing.T) {
	for _, mode := range []string{ModeCreate, ModeJoin} {
		t.Run(mode, func(t *testing.T) {
			c, err := LoadHarvesterConfig(util.LoadFixture(t, "harvester-config.yaml"))
			require.NoError(t, err)
			c.Install.Mode, c.ServerURL = mode, ""
			if mode == ModeJoin {
				c.ServerURL = "https://192.0.2.1"
			}
			c.ClusterPodCIDR, c.NodeCIDRMaskSize, c.MaxPods = DefaultPodCIDR, 22, 500
			cfg, err := ConvertToCOS(c)
			require.NoError(t, err)
			files := map[string]string{}
			for _, f := range cfg.Stages["initramfs"][0].Files {
				files[f.Path] = f.Content
			}
			const dir = "/etc/rancher/rke2/config.yaml.d/"
			assert.Contains(t, files[dir+"90-harvester-agent.yaml"], "max-pods=500")
			const chart = "/etc/rancher/rancherd/config.yaml.d/10-harvester.yaml"
			const server = dir + "90-harvester-server.yaml"
			if mode == ModeJoin {
				assert.NotContains(t, files, server)
				assert.NotContains(t, files, chart)
				return
			}
			assert.Contains(t, files[chart], "nodeCIDRMaskSize: 22")
			var values map[string]any
			require.NoError(t, yaml.Unmarshal([]byte(files[server]), &values))
			assert.Equal(t, DefaultPodCIDR, values["cluster-cidr"])
			assert.Equal(t, []any{"node-cidr-mask-size-ipv4=22"}, values["kube-controller-manager-arg"])
			assert.Contains(t, values["kubelet-arg"], "max-pods=500")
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
	c.NodeCIDRMaskSize = 22
	assert.Contains(t, c.PodDensityWarning(), "64 /22 node subnets")
	c.ClusterPodCIDR = "10.52.0.0/21"
	assert.Contains(t, c.PodDensityWarning(), "Insufficient subnets")
	c.MaxPods = 201
	assert.Contains(t, c.PodDensityWarning(), "201 (default 200)")
	c.Install.Mode = ModeJoin
	c.MaxPods = 500
	assert.Contains(t, c.PodDensityWarning(), "logical CPUs")
	assert.NotContains(t, c.PodDensityWarning(), "subnets")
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
