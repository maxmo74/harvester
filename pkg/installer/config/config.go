package config

import (
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"strings"

	"github.com/imdario/mergo"
	yipSchema "github.com/rancher/yip/pkg/schema"
	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/harvester/harvester/pkg/installer/util"
)

const (
	SchemeVersion = 1
	SanitizeMask  = "***"
)

type NetworkInterface struct {
	Name   string `json:"name,omitempty"`
	HwAddr string `json:"hwAddr,omitempty"`
}

const (
	BondModeBalanceRR    = "balance-rr"
	BondModeActiveBackup = "active-backup"
	BondModeBalnaceXOR   = "balance-xor"
	BondModeBroadcast    = "broadcast"
	BondModeIEEE802_3ad  = "802.3ad"
	BondModeBalanceTLB   = "balance-tlb"
	BondModeBalanceALB   = "balance-alb"
)

const (
	SingleDiskMinSizeGiB   uint64 = 250
	MultipleDiskMinSizeGiB uint64 = 180
	HardMinDataDiskSizeGiB uint64 = 50
	MaxPods                       = 200 // default kubelet max-pods per node

	// Bounds for the configurable per-node pod CIDR prefix. Defaults preserve the
	// current upstream behaviour (/24) whenever the option is omitted.
	DefaultNodeCIDRMaskSize = 24
	MinNodeCIDRMaskSize     = 21
	MaxNodeCIDRMaskSize     = 24
	// MaxPodsCeiling is an input bound, not a supported workload density.
	MaxPodsCeiling = 2000
	// Planning allowance for IPAM reservations and headroom, not a CNI guarantee.
	podCIDRAddressReserve = 16
)

// refer: https://github.com/harvester/harvester/blob/master/pkg/settings/settings.go
func GetSystemSettingsAllowList() []string {
	return []string{
		"additional-ca",
		"api-ui-version",
		"cluster-registration-url",
		"server-version",
		"ui-index",
		"ui-path",
		"ui-source",
		"ui-plugin-index",
		"volume-snapshot-class",
		"backup-target",
		"upgradable-versions",
		"upgrade-checker-enabled",
		"upgrade-checker-url",
		"release-download-url",
		"log-level",
		"ssl-certificates",
		"ssl-parameters",
		"support-bundle-image",
		"support-bundle-namespaces",
		"support-bundle-timeout",
		"support-bundle-expiration",
		"support-bundle-node-collection-timeout",
		"default-storage-class",
		"http-proxy",
		"vm-force-reset-policy",
		"overcommit-config",
		"vip-pools",
		"auto-disk-provision-paths",
		"csi-driver-config",
		"containerd-registry",
		"storage-network",
		"default-vm-termination-grace-period-seconds",
		"auto-rotate-rke2-certs",
		"kubeconfig-default-token-ttl-minutes",
		"harvester-csi-ccm-versions",
		"ntp-servers",
		"additional-guest-memory-overhead-ratio",
		"csi-online-expand-validation",
		"ui-plugin-bundled-version",
		"upgrade-config",
		"longhorn-v2-data-engine-enabled",
		"max-hotplug-ratio",
		"vm-migration-network",
		"rancher-cluster",
		"kubevirt-migration",
		"cluster-pod-security-standard",
	}
}

type Network struct {
	Interfaces   []NetworkInterface `json:"interfaces,omitempty"`
	Method       string             `json:"method,omitempty"`
	IP           string             `json:"ip,omitempty"`
	SubnetMask   string             `json:"subnetMask,omitempty"`
	Gateway      string             `json:"gateway,omitempty"`
	DefaultRoute bool               `json:"-"`
	BondOptions  map[string]string  `json:"bondOptions,omitempty"`
	MTU          int                `json:"mtu,omitempty"`
	VlanID       int                `json:"vlanId,omitempty"`
}

type NTPSettings struct {
	NTPServers []string `json:"ntpServers,omitempty"`
}

type HTTPBasicAuth struct {
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
}

type Webhook struct {
	Event     string              `json:"event,omitempty"`
	Method    string              `json:"method,omitempty"`
	Headers   map[string][]string `json:"headers,omitempty"`
	URL       string              `json:"url,omitempty"`
	Payload   string              `json:"payload,omitempty"`
	Insecure  bool                `json:"insecure,omitempty"`
	BasicAuth HTTPBasicAuth       `json:"basicAuth,omitempty"`
}

type Addon struct {
	Enabled       bool   `json:"enabled,omitempty"`
	ValuesContent string `json:"valuesContent,omitempty"`
}

type LHDefaultSettings struct {
	// 0 is valid, means not setting CPU resources, use pointer to check if it is set
	GuaranteedEngineManagerCPU  *uint32 `json:"guaranteedEngineManagerCPU,omitempty"`
	GuaranteedReplicaManagerCPU *uint32 `json:"guaranteedReplicaManagerCPU,omitempty"`
	// from Longhorn v1.5.0, LH merges the above two into one
	// the above two are not used afterwards, but Harvester keeps them for compatibility
	GuaranteedInstanceManagerCPU *uint32 `json:"guaranteedInstanceManagerCPU,omitempty"`

	StorageReservedPercentageForDefaultDisk *uint32 `json:"storageReservedPercentageForDefaultDisk,omitempty"`
}

type LonghornChartValues struct {
	DefaultSettings LHDefaultSettings `json:"defaultSettings,omitempty"`
}

type StorageClass struct {
	// 0 is invalid, will be omitted
	ReplicaCount               uint32 `json:"replicaCount,omitempty"`
	SkipLonghornStorageClasses bool   `json:"skipLonghornStorageClasses,omitempty"`
}

type HarvesterChartValues struct {
	StorageClass     StorageClass        `json:"storageClass,omitempty"`
	Longhorn         LonghornChartValues `json:"longhorn,omitempty"`
	EnableGoCoverDir bool                `json:"enableGoCoverDir,omitempty"`
}

type Install struct {
	Automatic           bool    `json:"automatic,omitempty"`
	SkipChecks          bool    `json:"skipchecks,omitempty"`
	Mode                string  `json:"mode,omitempty"`
	ManagementInterface Network `json:"managementInterface,omitempty"`

	Vip       string `json:"vip,omitempty"`
	VipHwAddr string `json:"vipHwAddr,omitempty"`
	VipMode   string `json:"vipMode,omitempty"`

	ClusterDNS         string `json:"clusterDns,omitempty"`
	ClusterPodCIDR     string `json:"clusterPodCidr,omitempty"`
	ClusterServiceCIDR string `json:"clusterServiceCidr,omitempty"`
	// NodeCIDRMaskSize is the IPv4 per-node pod CIDR prefix length (e.g. 22 for /22).
	// 0 means unset and preserves the upstream default (/24). Accepted: 21..24.
	NodeCIDRMaskSize int `json:"nodeCidrMaskSize,omitempty"`
	// MaxPods is the kubelet max-pods per node. 0 means unset and preserves the
	// upstream default (200). Explicit values must be 200..2000 and fit the node subnet.
	MaxPods int `json:"maxPods,omitempty"`

	// IPFamilies defines the IP stack mode for this node using the same
	// convention as Kubernetes ipFamilies: ["IPv4"] for single-stack IPv4
	// or ["IPv4","IPv6"] for dual-stack IPv4-first.
	// An empty or nil slice defaults to IPv4-only.
	IPFamilies []string `json:"ipFamilies,omitempty"`

	ForceEFI      bool     `json:"forceEfi,omitempty"`
	Device        string   `json:"device,omitempty"`
	ConfigURL     string   `json:"configUrl,omitempty"`
	Silent        bool     `json:"silent,omitempty"`
	ISOURL        string   `json:"isoUrl,omitempty"`
	PowerOff      bool     `json:"powerOff,omitempty"`
	NoFormat      bool     `json:"noFormat,omitempty"`
	Debug         bool     `json:"debug,omitempty"`
	TTY           string   `json:"tty,omitempty"`
	ForceGPT      bool     `json:"forceGpt,omitempty"`
	Role          string   `json:"role,omitempty"`
	WithNetImages bool     `json:"withNetImages,omitempty"`
	WipeAllDisks  bool     `json:"wipeAllDisks,omitempty"`
	WipeDisksList []string `json:"wipeDisksList,omitempty"`
	Cordoned      bool     `json:"cordoned,omitempty"`

	// Following options are not cOS installer flag
	ForceMBR bool   `json:"forceMbr,omitempty"`
	DataDisk string `json:"dataDisk,omitempty"`
	// SkipLonghornDefaultDisk controls this node's Longhorn default disk.
	// The first create node also uses it to bootstrap cluster-wide storage defaults.
	SkipLonghornDefaultDisk bool `json:"skipLonghornDefaultDisk,omitempty"`

	Webhooks                []Webhook            `json:"webhooks,omitempty"`
	Addons                  map[string]Addon     `json:"addons,omitempty"`
	Harvester               HarvesterChartValues `json:"harvester,omitempty"`
	RawDiskImagePath        string               `json:"rawDiskImagePath,omitempty"`
	PersistentPartitionSize string               `json:"persistentPartitionSize,omitempty"`
}

// IsIPv6Enabled reports whether IPv6 is part of this install's IPFamilies,
// i.e. whether IPv6 addressing, NIC configuration and CIDR validation need
// to be handled at all. It returns true for both dual-stack (IPv4+IPv6) and
// any future IPv6-only single-stack installs. It does not by itself imply
// dual-stack; use IsDualStackEnabled for that. An empty or nil IPFamilies
// slice means IPv4-only and returns false.
func (i *Install) IsIPv6Enabled() bool {
	return slices.Contains(i.IPFamilies, IPFamilyIPv6)
}

// IsDualStackEnabled reports whether the install is configured for
// dual-stack (both IPv4 and IPv6 present in IPFamilies). Unlike
// IsIPv6Enabled, this returns false for a hypothetical IPv6-only
// single-stack install, since that is single-stack, not dual-stack. Use
// this (not IsIPv6Enabled) to decide whether a Service should request
// ipFamilyPolicy: PreferDualStack.
func (i *Install) IsDualStackEnabled() bool {
	return slices.Contains(i.IPFamilies, IPFamilyIPv4) && slices.Contains(i.IPFamilies, IPFamilyIPv6)
}

type File struct {
	Encoding           string `json:"encoding"`
	Content            string `json:"content"`
	Owner              string `json:"owner"`
	Path               string `json:"path"`
	RawFilePermissions string `json:"permissions"`
}

type OS struct {
	AfterInstallChrootCommands []string `json:"afterInstallChrootCommands,omitempty"`
	SSHAuthorizedKeys          []string `json:"sshAuthorizedKeys,omitempty"`
	WriteFiles                 []File   `json:"writeFiles,omitempty"`
	Hostname                   string   `json:"hostname,omitempty"`

	Modules        []string          `json:"modules,omitempty"`
	Sysctls        map[string]string `json:"sysctls,omitempty"`
	NTPServers     []string          `json:"ntpServers,omitempty"`
	DNSNameservers []string          `json:"dnsNameservers,omitempty"`
	Password       string            `json:"password,omitempty"`
	Environment    map[string]string `json:"environment,omitempty"`
	Labels         map[string]string `json:"labels,omitempty"`
	SSHD           SSHDConfig        `json:"sshd,omitempty"`

	PersistentStatePaths      []string              `json:"persistentStatePaths,omitempty"`
	ExternalStorage           ExternalStorageConfig `json:"externalStorageConfig,omitempty"`
	AdditionalKernelArguments string                `json:"additionalKernelArguments,omitempty"`
}

type ExternalStorageConfig struct {
	Enabled bool `json:"enabled,omitempty"`

	// Unified multipath configuration that supports both []DiskConfig and MultiPath formats
	MultiPathConfig interface{} `json:"multiPathConfig,omitempty"`
}

// ParseMultiPathConfig parses the MultiPathConfig interface{} into appropriate types
// Priority: 1. MultiPath struct, 2. []DiskConfig
func (esc *ExternalStorageConfig) ParseMultiPathConfig() (err error) {
	if esc.MultiPathConfig == nil {
		return nil
	}

	var jsonBytes []byte

	// Check if input is already a JSON string
	if jsonStr, ok := esc.MultiPathConfig.(string); ok {
		jsonBytes = []byte(jsonStr)
	} else {
		// Convert interface{} to JSON bytes for easier parsing
		jsonBytes, err = json.Marshal(esc.MultiPathConfig)
		if err != nil {
			return fmt.Errorf("failed to marshal multiPathConfig: %w", err)
		}
	}

	// Try to parse as MultiPathOption2 first
	mp := &MultiPathOption2{}
	if err := json.Unmarshal(jsonBytes, mp); err == nil {
		esc.MultiPathConfig = *mp
		return nil
	}

	// Try to parse as MultipathOption1
	var diskConfigs MultipathOption1
	if err := json.Unmarshal(jsonBytes, &diskConfigs); err == nil {
		esc.MultiPathConfig = diskConfigs
		return nil
	}

	return fmt.Errorf("unsupported multiPathConfig format")
}

type MultiPathOption interface {
	Render() (string, error)
	GetConfig() MultiPathOption2 // use MultiPathOption2 as the unified config
}

type MultiPathOption2 struct {
	Blacklist               []DiskConfig `json:"blacklist,omitempty"`
	BlacklistWwids          []string     `json:"blacklistWwids,omitempty"`
	BlacklistExceptions     []DiskConfig `json:"blacklistExceptions,omitempty"`
	BlacklistExceptionWwids []string     `json:"blacklistExceptionWwids,omitempty"`
}

func (m MultiPathOption2) Render() (string, error) {
	return render("multipath.conf.option2.tmpl", m)
}

func (m MultiPathOption2) GetConfig() MultiPathOption2 {
	return MultiPathOption2{
		Blacklist:               m.Blacklist,
		BlacklistWwids:          m.BlacklistWwids,
		BlacklistExceptions:     m.BlacklistExceptions,
		BlacklistExceptionWwids: m.BlacklistExceptionWwids,
	}
}

type MultipathOption1 []DiskConfig

func (m MultipathOption1) Render() (string, error) {
	return render("multipath.conf.option1.tmpl", m)
}

func (m MultipathOption1) GetConfig() MultiPathOption2 {
	return MultiPathOption2{
		Blacklist:               m,
		BlacklistWwids:          []string{},
		BlacklistExceptions:     []DiskConfig{},
		BlacklistExceptionWwids: []string{},
	}
}

type DiskConfig struct {
	Vendor  string `json:"vendor"`
	Product string `json:"product"`
}

// SSHDConfig is the SSHD configuration for the node
//
//   - SFTP: the switch to enable/disable SFTP
//   - DisablePasswordAuth: the switch to disable SSH password authentication after installation
type SSHDConfig struct {
	SFTP                bool `json:"sftp,omitempty"`
	DisablePasswordAuth bool `json:"disablePasswordAuth,omitempty"`
}

type HarvesterConfig struct {
	// Harvester will use scheme version to determine current version and migrate config to new scheme version
	SchemeVersion               uint32   `json:"schemeVersion,omitempty"`
	ServerURL                   string   `json:"serverUrl,omitempty"`
	Token                       string   `json:"token,omitempty"`
	SANS                        []string `json:"sans,omitempty"`
	OS                          `json:"os,omitempty"`
	Install                     `json:"install,omitempty"`
	RuntimeVersion              string            `json:"runtimeVersion,omitempty"`
	RancherVersion              string            `json:"rancherVersion,omitempty"`
	SystemDefaultRegistry       string            `json:"systemDefaultRegistry,omitempty"`
	HarvesterChartVersion       string            `json:"harvesterChartVersion,omitempty"`
	MonitoringChartVersion      string            `json:"monitoringChartVersion,omitempty"`
	SystemSettings              map[string]string `json:"systemSettings,omitempty"`
	LoggingChartVersion         string            `json:"loggingChartVersion,omitempty"`
	KubeovnOperatorChartVersion string            `json:"kubeovnChartVersion,omitempty"`
}

func NewHarvesterConfig() *HarvesterConfig {
	return &HarvesterConfig{}
}

func (c *HarvesterConfig) DeepCopy() (*HarvesterConfig, error) {
	newConf := NewHarvesterConfig()
	if err := mergo.Merge(newConf, c, mergo.WithAppendSlice); err != nil {
		return nil, fmt.Errorf("fail to create copy of %T at %p: %s", *c, c, err.Error())
	}
	return newConf, nil
}

func (c *HarvesterConfig) sanitized() (*HarvesterConfig, error) {
	copied, err := c.DeepCopy()
	if err != nil {
		return nil, err
	}
	if copied.Password != "" {
		copied.Password = SanitizeMask
	}
	if copied.Token != "" {
		copied.Token = SanitizeMask
	}
	return copied, nil
}

func (c *HarvesterConfig) String() string {
	s, err := c.sanitized()
	if err != nil {
		return err.Error()
	}
	return fmt.Sprintf("%+v", *s)
}

func (c *HarvesterConfig) GetKubeletArgs() ([]string, error) {
	// node-labels=key1=val1,key2=val2
	// max-pods=200 https://github.com/harvester/harvester/issues/2707
	labelStrs := make([]string, 0, len(c.Labels))
	for labelName, labelValue := range c.Labels {
		if errs := validation.IsQualifiedName(labelName); len(errs) > 0 {
			errJoined := strings.Join(errs, ", ")
			return nil, fmt.Errorf("invalid label name '%s': %s", labelName, errJoined)
		}

		if errs := validation.IsValidLabelValue(labelValue); len(errs) > 0 {
			errJoined := strings.Join(errs, ", ")
			return nil, fmt.Errorf("invalid label value '%s': %s", labelValue, errJoined)
		}
		labelStrs = append(labelStrs, fmt.Sprintf("%s=%s", labelName, labelValue))
	}

	var args = []string{
		fmt.Sprintf("max-pods=%d", c.EffectiveMaxPods()),
	}

	if len(labelStrs) > 0 {
		args = append(args,
			fmt.Sprintf("node-labels=%s", strings.Join(labelStrs, ",")),
		)
	}

	if c.Role == RoleWitness {
		args = append(args, "--register-with-taints=node-role.kubernetes.io/etcd=true:NoExecute")
	}

	return args, nil
}

// make system:kube cpu reservation ration 2:3
func (c *HarvesterConfig) GetSystemReserved() string {
	return fmt.Sprintf("system-reserved=cpu=%dm", calculateCPUReservedInMilliCPU(runtime.NumCPU(), c.EffectiveMaxPods())*2*2/5)
}

// make system:kube cpu reservation ration 2:3
func (c *HarvesterConfig) GetKubeReserved() string {
	return fmt.Sprintf("kube-reserved=cpu=%dm", calculateCPUReservedInMilliCPU(runtime.NumCPU(), c.EffectiveMaxPods())*2*3/5)
}

// EffectiveMaxPods returns the configured kubelet max-pods per node, falling back
// to the upstream default (200) when the option is omitted.
func (c *HarvesterConfig) EffectiveMaxPods() int {
	if c.MaxPods == 0 {
		return MaxPods
	}
	return c.MaxPods
}

// PodDensityWarning is advisory only, including for unattended installs.
func (c *HarvesterConfig) PodDensityWarning() string {
	if c.SkipChecks || (c.Install.Mode != ModeCreate && c.Install.Mode != ModeJoin) {
		return ""
	}
	var notes []string
	if c.Install.Mode == ModeCreate && (c.NodeCIDRMaskSize != 0 || (c.Install.IsDualStackEnabled() && c.MaxPods != 0)) {
		pool, v6, err := c.podPools()
		mask := c.EffectiveNodeCIDRMaskSize()
		if count := nodeSubnetCount(pool, mask); err == nil && count > 0 {
			if v6.IsValid() {
				count = min(count, 1<<(defaultIPv6NodePrefix-v6.Bits()))
				notes = append(notes, fmt.Sprintf("The pod pools fit %d nodes with IPv4 /%d and IPv6 /%d per node.", count, mask, defaultIPv6NodePrefix))
			} else {
				notes = append(notes, fmt.Sprintf("The %s pod pool fits %d /%d node subnets.", pool, count, mask))
			}
			if count < 3 {
				notes = append(notes, "Insufficient subnets for three management nodes.")
			}
		}
	}
	if c.EffectiveMaxPods() > MaxPods {
		notes = append(notes, fmt.Sprintf("High pod limit: %d (default %d), %d logical CPUs detected.\nCheck CPU and memory headroom under peak load and pod churn.", c.EffectiveMaxPods(), MaxPods, runtime.NumCPU()))
	}
	return strings.Join(notes, "\n")
}

// EffectiveNodeCIDRMaskSize returns the configured IPv4 per-node pod CIDR prefix
// length, falling back to the upstream default (/24) when the option is omitted.
func (c *HarvesterConfig) EffectiveNodeCIDRMaskSize() int {
	if c.NodeCIDRMaskSize == 0 {
		return DefaultNodeCIDRMaskSize
	}
	return c.NodeCIDRMaskSize
}

// ValidateNodeCIDRMaskSize accepts zero for the default controller-manager prefix.
func ValidateNodeCIDRMaskSize(mask int) error {
	if mask != 0 && (mask < MinNodeCIDRMaskSize || mask > MaxNodeCIDRMaskSize) {
		return fmt.Errorf("node_cidr_mask_size must be between %d and %d", MinNodeCIDRMaskSize, MaxNodeCIDRMaskSize)
	}
	return nil
}

// Kubernetes nodeipam uses /64 by default for IPv6 and limits its CIDRSet
// bitmap to a 16-bit difference between cluster and node prefix lengths.
const defaultIPv6NodePrefix = 64

// Use the same network defaults in validation, bootstrap and promotion. Keep
// the existing template fallbacks for configurations without density options.
func (c *HarvesterConfig) networkValue(value, single, dual string) string {
	if value != "" {
		return value
	}
	if (c.NodeCIDRMaskSize != 0 || c.MaxPods != 0) && c.Install.IsDualStackEnabled() {
		return dual
	}
	return single
}

func (c *HarvesterConfig) EffectivePodCIDR() string {
	return c.networkValue(c.ClusterPodCIDR, DefaultPodCIDR, DefaultDualStackPodCIDR)
}

func (c *HarvesterConfig) EffectiveServiceCIDR() string {
	return c.networkValue(c.ClusterServiceCIDR, DefaultServiceCIDR, DefaultDualStackServiceCIDR)
}

func (c *HarvesterConfig) EffectiveClusterDNS() string {
	return c.networkValue(c.ClusterDNS, DefaultClusterDNS, DefaultDualStackClusterDNS)
}

// podPools reads the existing pools. Only the IPv4 node prefix is configurable.
func (c *HarvesterConfig) podPools() (v4, v6 netip.Prefix, err error) {
	families := c.Install.IPFamilies
	if len(families) > 0 && !slices.Equal(families, []string{IPFamilyIPv4}) &&
		!slices.Equal(families, []string{IPFamilyIPv4, IPFamilyIPv6}) {
		return v4, v6, fmt.Errorf("pod density requires IPv4 or IPv4-first dual-stack")
	}
	cidr := c.EffectivePodCIDR()
	if err := util.ValidateCIDR(cidr); err != nil {
		return v4, v6, err
	}
	if err := util.ValidateCIDRMatchesIPFamilies(cidr, c.Install.IsDualStackEnabled()); err != nil {
		return v4, v6, err
	}
	first, second, dual := strings.Cut(cidr, ",")
	v4, err = netip.ParsePrefix(strings.TrimSpace(first))
	if err != nil || !dual {
		return v4, v6, err
	}
	v6, err = netip.ParsePrefix(strings.TrimSpace(second))
	if err != nil || v6.Addr().Is4In6() || v6.Bits() < defaultIPv6NodePrefix-16 || v6.Bits() > defaultIPv6NodePrefix {
		return v4, v6, fmt.Errorf("IPv6 pod pool must be /48 through /64 for Kubernetes /64 node subnets")
	}
	return v4, v6, nil
}

func (c *HarvesterConfig) validateClusterServices() error {
	services, dns := c.EffectiveServiceCIDR(), c.EffectiveClusterDNS()
	if err := util.ValidateCIDR(services); err != nil {
		return err
	}
	if err := util.ValidateCIDRMatchesIPFamilies(services, c.Install.IsDualStackEnabled()); err != nil {
		return err
	}
	if err := util.ValidateCIDRConsistency(c.EffectivePodCIDR(), services); err != nil {
		return err
	}
	return util.ValidateDNSIP(dns, services)
}

// nodeSubnetCount counts equal-sized node subnets inside an unchanged IPv4 pool.
func nodeSubnetCount(pool netip.Prefix, mask int) int {
	if !pool.Addr().Is4() || mask < pool.Bits() || mask < MinNodeCIDRMaskSize || mask > MaxNodeCIDRMaskSize {
		return 0
	}
	return 1 << (mask - pool.Bits())
}

// nodePodCapacity takes a validated prefix length, not a cluster CIDR.
func nodePodCapacity(mask int) int {
	return min(MaxPodsCeiling, (1<<(32-mask))-podCIDRAddressReserve)
}

// ValidateClusterNetworking checks local inputs. On join, only the existing
// cluster's controller managers allocate subnets; this is not a prefix change.
func (c *HarvesterConfig) ValidateClusterNetworking() error {
	if c.MaxPods == 0 && c.NodeCIDRMaskSize == 0 {
		return nil // Leave upstream IPv4 and dual-stack validation unchanged.
	}
	if c.MaxPods != 0 && (c.MaxPods < MaxPods || c.MaxPods > MaxPodsCeiling) {
		return fmt.Errorf("max_pods must be between %d and %d", MaxPods, MaxPodsCeiling)
	}
	if err := ValidateNodeCIDRMaskSize(c.NodeCIDRMaskSize); err != nil {
		return err
	}
	pool, _, err := c.podPools()
	if err != nil {
		return err
	}
	if c.Install.Mode != ModeJoin {
		if err := c.validateClusterServices(); err != nil {
			return err
		}
	}
	mask, pods := c.EffectiveNodeCIDRMaskSize(), c.EffectiveMaxPods()
	if nodeSubnetCount(pool, mask) == 0 {
		return fmt.Errorf("node subnet /%d does not fit in cluster pod CIDR %s", mask, pool)
	}
	if capacity := nodePodCapacity(mask); pods > capacity {
		hint := "reduce max_pods"
		if suggested := suggestedNodeCIDRMaskSize(pods); c.Install.Mode != ModeJoin && suggested >= pool.Bits() {
			hint = fmt.Sprintf("use a /%d node subnet or %s", suggested, hint)
		}
		return fmt.Errorf("max_pods %d exceeds the /%d budget of %d; %s", pods, mask, capacity, hint)
	}
	return nil
}

// suggestedNodeCIDRMaskSize returns the most specific allowed per-node prefix
// whose capacity can still hold the requested number of pods, so the error hint
// does not over-allocate address space.
func suggestedNodeCIDRMaskSize(pods int) int {
	for mask := MaxNodeCIDRMaskSize; mask >= MinNodeCIDRMaskSize; mask-- {
		if nodePodCapacity(mask) >= pods {
			return mask
		}
	}
	return MinNodeCIDRMaskSize
}

func (c HarvesterConfig) ShouldCreateDataPartitionOnOsDisk() bool {
	// Witness nodes don't need a data partition
	if c.Install.Role == RoleWitness {
		return false
	}

	if c.SkipLonghornDefaultDisk {
		return false
	}
	// DataDisk is empty means only using the OS disk, and most of the time we should create data
	// partition on OS disk, unless when ForceMBR=true then we should not create data partition.
	return c.DataDisk == "" && !c.ForceMBR
}

func (c HarvesterConfig) ShouldMountDataPartition() bool {
	// Witness nodes don't need a data partition
	if c.Install.Role == RoleWitness {
		return false
	}
	// With ForceMBR=true and no DataDisk assigned (Using the OS disk), no data partition/disk will
	// be created, so no need to mount the data disk/partition
	if c.ForceMBR && c.DataDisk == "" {
		return false
	}

	return true
}

func (c *HarvesterConfig) Merge(other HarvesterConfig) error {
	if err := mergo.Merge(c, other, mergo.WithAppendSlice); err != nil {
		return err
	}

	return nil
}

func (n *NetworkInterface) FindNetworkInterfaceNameAndHwAddr() error {
	if err := n.FindNetworkInterfaceName(); err != nil {
		return err
	}

	if err := n.FindNetworkInterfaceHwAddr(); err != nil {
		return err
	}

	// Default, there is no Name or HwAddress, do nothing. Let validation capture it
	return nil
}

// FindNetworkInterfaceName uses MAC address to lookup interface name
func (n *NetworkInterface) FindNetworkInterfaceName() error {
	if n.Name != "" {
		return nil
	}

	if n.Name == "" && n.HwAddr != "" {
		hwAddr, err := net.ParseMAC(n.HwAddr)
		if err != nil {
			return err
		}

		interfaces, err := net.Interfaces()
		if err != nil {
			return err
		}

		for _, iface := range interfaces {
			if iface.HardwareAddr.String() == hwAddr.String() {
				n.Name = iface.Name
				return nil
			}
		}

		return fmt.Errorf("no interface matching hardware address %s found", n.HwAddr)
	}

	// Default, there is no Name or HwAddress, do nothing. Let validation capture it
	return nil

}

// FindNetworkInterfaceHwAddr uses device name to lookup hardware address
func (n *NetworkInterface) FindNetworkInterfaceHwAddr() error {
	if n.HwAddr != "" {
		return nil
	}

	if n.Name != "" && n.HwAddr == "" {
		interfaces, err := net.Interfaces()
		if err != nil {
			return err
		}

		for _, iface := range interfaces {
			if iface.Name == n.Name {
				n.HwAddr = iface.HardwareAddr.String()
				return nil
			}
		}

		return fmt.Errorf("no interface matching name %s found", n.Name)
	}

	// Default, there is no Name or HwAddress, do nothing. Let validation capture it
	return nil
}

func GenerateRancherdConfig(config *HarvesterConfig) (*yipSchema.YipConfig, error) {

	runtimeConfig := yipSchema.Stage{
		Users:            make(map[string]yipSchema.User),
		TimeSyncd:        make(map[string]string),
		SSHKeys:          make(map[string][]string),
		Sysctl:           make(map[string]string),
		Environment:      make(map[string]string),
		SystemdFirstBoot: make(map[string]string),
	}

	runtimeConfig.Hostname = config.OS.Hostname
	if len(config.OS.NTPServers) > 0 {
		runtimeConfig.TimeSyncd["NTP"] = strings.Join(config.OS.NTPServers, " ")
		runtimeConfig.Systemctl.Enable = append(runtimeConfig.Systemctl.Enable, ntpdService)
		runtimeConfig.Systemctl.Enable = append(runtimeConfig.Systemctl.Enable, timeWaitSyncService)
	}
	err := initRancherdStage(config, &runtimeConfig)
	if err != nil {
		return nil, err
	}

	ipv6Enabled := config.Install.IsIPv6Enabled()
	if err := UpdateManagementInterfaceConfig(config.ManagementInterface, config.OS.DNSNameservers, NMConnectionPath, true, ipv6Enabled); err != nil {
		return nil, err
	}

	runtimeConfig.SSHKeys[cosLoginUser] = config.OS.SSHAuthorizedKeys
	runtimeConfig.Users[cosLoginUser] = yipSchema.User{
		PasswordHash: config.OS.Password,
	}

	conf := &yipSchema.YipConfig{
		Name: "RancherD Configuration",
		Stages: map[string][]yipSchema.Stage{
			"live": {
				runtimeConfig,
			},
		},
	}

	return conf, nil
}

// inspired by GKE CPU reservations https://cloud.google.com/kubernetes-engine/docs/concepts/plan-node-sizes
func calculateCPUReservedInMilliCPU(cores int, maxPods int) int64 {
	// this shouldn't happen
	if cores <= 0 || maxPods <= 0 {
		return 0
	}

	var reserved float64

	// 6% of the first core
	reserved += float64(6) / 100

	// 1% of the next core (up to 2 cores)
	if cores > 1 {
		reserved += float64(1) / 100
	}

	// 0.5% of the next 2 cores (up to 4 cores)
	if cores > 2 {
		reserved += float64(2) * float64(0.5) / 100
	}

	// 0.25% of any cores above 4 cores
	if cores > 4 {
		reserved += float64(cores-4) * float64(0.25) / 100
	}

	// if the maximum number of Pods per node beyond the default of 110,
	// reserves an extra 400 mCPU in addition to the preceding reservations.
	if maxPods > 110 {
		reserved += 0.4
	}

	return int64(reserved * 1000)
}
