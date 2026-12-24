package resource

import (
	"errors"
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
	"server", "volume", "snapshot", "network", "subnet", "port", "router", "floatingip", "secgroup", "loadbalancer", "keypair",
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

// limits are the quotas an administrator can set: API key, label, CLI flag.
var limits = []struct {
	service, path, key, usage string
	fields                    [][3]string
}{
	{"compute", "/os-quota-sets/", "quota_set", "/detail", [][3]string{
		{"instances", "Instances", "--instances"}, {"cores", "vCPUs", "--cores"}, {"ram", "RAM (MiB)", "--ram"},
		{"server_groups", "Server groups", "--server-groups"}, {"key_pairs", "Keypairs", "--key-pairs"},
	}},
	{"volume", "/os-quota-sets/", "quota_set", "?usage=true", [][3]string{
		{"volumes", "Volumes", "--volumes"}, {"gigabytes", "Total size (GB)", "--gigabytes"}, {"snapshots", "Snapshots", "--snapshots"},
		{"backups", "Backups", "--backups"}, {"backup_gigabytes", "Backup size (GB)", "--backup-gigabytes"},
	}},
	{"network", "/quotas/", "quota", "/details.json", [][3]string{
		{"network", "Networks", "--networks"}, {"subnet", "Subnets", "--subnets"}, {"port", "Ports", "--ports"},
		{"router", "Routers", "--routers"}, {"floatingip", "Floating IPs", "--floating-ips"},
		{"security_group", "Security groups", "--secgroups"}, {"security_group_rule", "Security rules", "--secgroup-rules"},
	}},
}

func quotaActions() []Action {
	var out []Action
	for _, l := range limits {
		used := "in_use"
		if l.service == "network" {
			used = "used"
		}
		out = append(out,
			Action{Label: "show the " + l.service + " quotas", Admin: true, Output: tableOf(l.key, used, "limit"),
				Request: get(l.service, func(o Object) string { return l.path + o.Str("id") + l.usage })},
			Action{Label: "set the " + l.service + " quotas", Admin: true, Batch: true, Form: func(o Object) *Form {
				var fields []Field
				for _, f := range l.fields {
					fields = append(fields, Field{Key: f[0], Label: f[1], Validate: intBetween(-1, 1<<31-1), Help: "Empty: unchanged. -1: unlimited."})
				}
				return &Form{
					Title: "Set the " + l.service + " quotas of " + o.Str("name"), Fields: fields,
					CLI: oneCommand(func(v Values, n Namer) *Command {
						c := command("quota set", n("project", o.Str("id")))
						for _, f := range l.fields {
							c.opt(f[2], v[f[0]])
						}
						return c
					}),
					Submit: func(v Values) (Request, error) {
						b := body{}
						for _, f := range l.fields {
							if v[f[0]] != "" {
								b[f[0]] = v.Int(f[0])
							}
						}
						if len(b) == 0 {
							return Request{}, errors.New("nothing to change")
						}
						return Request{Method: "PUT", Service: l.service, Path: l.path + o.Str("id"), Body: body{l.key: b}}, nil
					},
				}
			}})
	}
	return out
}
