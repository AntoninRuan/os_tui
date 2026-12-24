package resource

import (
	"math"
	"strconv"
)

// Quota is a limit shown in the region overview.
type Quota struct {
	Label, Used, Limit string
	// MiB values are shown in GiB.
	MiB bool
}

// QuotaSource is an API call returning quotas.
type QuotaSource struct {
	Service string
	Path    func(project string) string
	Quotas  []Quota
}

// OverviewKinds are counted in the region overview.
var OverviewKinds = []string{
	"server", "volume", "snapshot", "network", "subnet", "port", "router", "floatingip", "secgroup", "keypair",
}

var QuotaSources = []QuotaSource{
	{"compute", func(string) string { return "/limits" }, []Quota{
		{"Instances", "limits.absolute.totalInstancesUsed", "limits.absolute.maxTotalInstances", false},
		{"vCPUs", "limits.absolute.totalCoresUsed", "limits.absolute.maxTotalCores", false},
		{"RAM", "limits.absolute.totalRAMUsed", "limits.absolute.maxTotalRAMSize", true},
	}},
	{"volume", func(string) string { return "/limits" }, []Quota{
		{"Volumes", "limits.absolute.totalVolumesUsed", "limits.absolute.maxTotalVolumes", false},
		{"Volume GB", "limits.absolute.totalGigabytesUsed", "limits.absolute.maxTotalVolumeGigabytes", false},
		{"Snapshots", "limits.absolute.totalSnapshotsUsed", "limits.absolute.maxTotalSnapshots", false},
	}},
	{"network", func(p string) string { return "/quotas/" + p + "/details.json" }, []Quota{
		{"Networks", "quota.network.used", "quota.network.limit", false},
		{"Subnets", "quota.subnet.used", "quota.subnet.limit", false},
		{"Ports", "quota.port.used", "quota.port.limit", false},
		{"Routers", "quota.router.used", "quota.router.limit", false},
		{"Floating IPs", "quota.floatingip.used", "quota.floatingip.limit", false},
		{"Sec. groups", "quota.security_group.used", "quota.security_group.limit", false},
	}},
}

// Read returns the usage and the limit; a negative limit means unlimited.
func (q Quota) Read(o Object) (used, limit int, ok bool) {
	used, err1 := strconv.Atoi(o.Str(q.Used))
	limit, err2 := strconv.Atoi(o.Str(q.Limit))
	return used, limit, err1 == nil && err2 == nil
}

// Format writes both values, with their common unit on the limit only.
func (q Quota) Format(used, limit int) (string, string) {
	number, unit := strconv.Itoa, ""
	if q.MiB {
		unit = " GiB"
		number = func(n int) string { return strconv.FormatFloat(math.Round(float64(n)/102.4)/10, 'f', -1, 64) }
	}
	if limit < 0 {
		return number(used) + unit, "∞"
	}
	return number(used), number(limit) + unit
}
