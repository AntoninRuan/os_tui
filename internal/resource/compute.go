package resource

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type body = map[string]any

func computeKinds() []*Kind {
	return []*Kind{
		{
			Name: "server", Title: "Servers", Aliases: []string{"s", "srv", "vm", "instance", "instances"}, Group: "Compute",
			Service: "compute", Path: "/servers", ListPath: "/servers/detail", ListKey: "servers",
			AllProjects: map[string][]string{"all_tenants": {"1"}},
			Columns: []Column{
				nameOf("server"),
				status("status"),
				{Title: "TASK", Value: func(o Object, _ Resolver) string { return o.Str("OS-EXT-STS:task_state") }},
				{Title: "ADDRESSES", Value: serverAddresses},
				{Title: "FLAVOR", Ref: "flavor", Value: serverFlavor},
				{Title: "IMAGE", Ref: "image", Value: func(o Object, r Resolver) string {
					if id := o.Str("image.id"); id != "" {
						return Name(r, "image", id)
					}
					return "(volume)"
				}},
				attr("ZONE", "OS-EXT-AZ:availability_zone"),
				age("created"),
				detail("KEYPAIR", "key_name"),
				adminOnly(attr("HOST", "OS-EXT-SRV-ATTR:host")),
				detail("PROJECT", "tenant_id"),
				detail("LOCKED", "locked"),
				detail("FAULT", "fault.message"),
			},
			Links: []Link{
				{Label: "Ports", Kind: "port", Match: sameID("id", "device_id")},
				{Label: "Volumes", Kind: "volume", Match: func(p, c Object) bool {
					for _, a := range c.Objects("attachments") {
						if a.Str("server_id") == p.Str("id") {
							return true
						}
					}
					return false
				}},
				{Label: "Networks", Kind: "network", Match: func(p, c Object) bool {
					_, ok := p.Get("addresses").(map[string]any)[c.Str("name")]
					return ok
				}},
				{Label: "Migrations", Kind: "migration", Match: sameID("id", "instance_uuid")},
			},
			Actions: []Action{
				{Key: "s", Label: "start", Enabled: statusIn("SHUTOFF"), Request: serverAction("os-start", nil)},
				{Key: "S", Label: "stop", Confirm: true, Enabled: statusIn("ACTIVE", "ERROR"), Request: serverAction("os-stop", nil)},
				{Key: "b", Label: "reboot (soft)", Confirm: true, Enabled: statusIn("ACTIVE"),
					Request: serverAction("reboot", body{"type": "SOFT"})},
				{Key: "B", Label: "reboot (hard)", Confirm: true, Danger: true, Request: serverAction("reboot", body{"type": "HARD"})},
				{Key: "v", Label: "console log", Request: serverAction("os-getConsoleOutput", body{"length": 500}),
					Output: func(o Object) string { s, _ := o.Get("output").(string); return s }},
				{Key: "V", Label: "VNC console URL", Enabled: statusIn("ACTIVE"),
					Request: func(o Object) Request {
						return post("compute", "/servers/"+o.Str("id")+"/remote-consoles", "remote_console",
							body{"protocol": "vnc", "type": "novnc"})
					},
					Output: func(o Object) string { return o.Str("remote_console.url") }},
				{Key: "i", Label: "create an image", Form: serverImageForm},
				{Label: "resize", Enabled: statusIn("ACTIVE", "SHUTOFF"), Form: serverResizeForm},
				{Label: "confirm the resize or migration", Confirm: true, Enabled: statusIn("VERIFY_RESIZE"), Request: serverAction("confirmResize", nil)},
				{Label: "revert the resize or migration", Confirm: true, Danger: true, Enabled: statusIn("VERIFY_RESIZE"),
					Request: serverAction("revertResize", nil)},
				{Label: "lock", Request: serverAction("lock", nil), Enabled: func(o Object) bool { return o.Str("locked") != "true" }},
				{Label: "unlock", Request: serverAction("unlock", nil), Enabled: func(o Object) bool { return o.Str("locked") == "true" }},
				{Key: "m", Label: "live migrate", Admin: true, Batch: true, Enabled: statusIn("ACTIVE", "PAUSED"),
					Form: serverMoveForm("Live migrate", "os-migrateLive", "2.30")},
				{Label: "cold migrate", Admin: true, Batch: true, Enabled: statusIn("ACTIVE", "SHUTOFF"),
					Form: serverMoveForm("Cold migrate", "migrate", "2.56")},
				{Label: "evacuate from a failed host", Admin: true, Batch: true, Danger: true,
					Form: serverMoveForm("Evacuate", "evacuate", "2.29")},
				{Label: "reset the state", Admin: true, Batch: true, Form: serverStateForm},
				{Label: "force delete", Admin: true, Confirm: true, Danger: true, Request: serverAction("forceDelete", nil)},
			},
			Create: serverForm, CreateKey: "server", Deletable: true, Touches: []string{"port", "volume"},
		},
		{
			Name: "flavor", Title: "Flavors", Aliases: []string{"fl"}, Group: "Compute",
			Service: "compute", Path: "/flavors", ListPath: "/flavors/detail", ListKey: "flavors",
			Query: map[string][]string{"is_public": {"None"}},
			Columns: []Column{
				nameOf("flavor"), attr("VCPUS", "vcpus"),
				{Title: "RAM", Value: func(o Object, _ Resolver) string { return mebibytes(o.Str("ram")) },
					Sort: func(o Object) string { return o.Str("ram") }},
				attr("DISK GB", "disk"), attr("EPHEMERAL", "OS-FLV-EXT-DATA:ephemeral"),
				yesNo("PUBLIC", "os-flavor-access:is_public"), adminOnly(pairs("PROPERTIES", "extra_specs")),
			},
			Actions: append(accessActions("flavor", "compute", "/flavors/", "TenantAccess", "tenant"),
				Action{Label: "set properties", Admin: true, Form: flavorPropertiesForm},
				Action{Label: "show the projects with access", Admin: true, Enabled: private("os-flavor-access:is_public"),
					Request: get("compute", func(o Object) string { return "/flavors/" + o.Str("id") + "/os-flavor-access" }),
					Output:  projectIDs("flavor_access", "tenant_id")}),
			Links:  []Link{{Label: "Servers", Kind: "server", Match: sameID("name", "flavor.original_name")}},
			Create: flavorForm, CreateKey: "flavor", Deletable: true,
		},
		{
			Name: "keypair", Title: "Keypairs", Aliases: []string{"key", "keys", "kp"}, Group: "Compute",
			Service: "compute", Path: "/os-keypairs", ListKey: "keypairs", Unwrap: "keypair", IDKey: "name",
			Columns: []Column{nameOf("keypair"), attr("TYPE", "type"), attr("FINGERPRINT", "fingerprint")},
			Links:   []Link{{Label: "Servers", Kind: "server", Match: sameID("name", "key_name")}},
			Create:  keypairForm, CreateKey: "keypair", Deletable: true,
		},
		{
			Name: "servergroup", Title: "Server groups", Aliases: []string{"sgrp"}, Group: "Compute",
			Service: "compute", Path: "/os-server-groups", ListKey: "server_groups",
			AllProjects: map[string][]string{"all_projects": {"True"}},
			Columns: []Column{
				nameOf("servergroup"), attr("POLICY", "policy"),
				{Title: "MEMBERS", Ref: "server", Value: func(o Object, r Resolver) string {
					var out []string
					for _, id := range o.List("members") {
						out = append(out, Name(r, "server", Text(id)))
					}
					return strings.Join(out, " ")
				}},
			},
			Links:  []Link{{Label: "Servers", Kind: "server", Match: listed("members", "id")}},
			Create: serverGroupForm, CreateKey: "server_group", Deletable: true,
		},
		{
			Name: "hypervisor", Title: "Hypervisors", Aliases: []string{"hv", "hypervisors"}, Group: "Compute", Admin: true,
			Service: "compute", Path: "/os-hypervisors", ListPath: "/os-hypervisors/detail", ListKey: "hypervisors",
			NameKey: "hypervisor_hostname",
			Columns: []Column{
				nameOf("hypervisor"), healthy("STATE", "state"), healthy("STATUS", "status"), attr("TYPE", "hypervisor_type"),
				attr("ADDRESS", "host_ip"), attr("UPTIME", "uptime"), detail("VERSION", "hypervisor_version"),
			},
			Links: []Link{
				{Label: "Servers", Kind: "server", Match: sameID("hypervisor_hostname", "OS-EXT-SRV-ATTR:hypervisor_hostname")},
				{Label: "Compute service", Kind: "computeservice", Match: sameID("service.host", "host")},
				{Label: "Resource provider", Kind: "provider", Match: sameID("id", "uuid")},
			},
			Open: "Servers",
		},
		{
			Name: "aggregate", Title: "Aggregates", Aliases: []string{"agg"}, Group: "Compute", Admin: true,
			Service: "compute", Path: "/os-aggregates", ListKey: "aggregates",
			Columns: []Column{
				nameOf("aggregate"), attr("ZONE", "availability_zone"), joined("HOSTS", "hosts"), pairs("PROPERTIES", "metadata"),
			},
			Links:   []Link{{Label: "Compute services", Kind: "computeservice", Match: listed("hosts", "host")}},
			Actions: []Action{{Key: "i", Label: "add a host", Form: aggregateHostForm("add")}, {Key: "I", Label: "remove a host", Form: aggregateHostForm("remove")}, {Label: "set properties", Form: aggregatePropertiesForm}},
			Create:  aggregateForm, CreateKey: "aggregate", Deletable: true,
		},
		{
			Name: "computeservice", Title: "Compute services", Aliases: []string{"cs"}, Group: "Compute", Admin: true,
			Service: "compute", Path: "/os-services", ListKey: "services", NameKey: "host",
			Columns: []Column{
				{Title: "HOST", Value: func(o Object, _ Resolver) string { return o.Str("host") }},
				attr("BINARY", "binary"), attr("ZONE", "zone"), healthy("STATUS", "status"), healthy("STATE", "state"),
				attr("REASON", "disabled_reason"), age("updated_at"), detail("FORCED DOWN", "forced_down"),
			},
			Links:     []Link{{Label: "Servers", Kind: "server", Match: sameID("host", "OS-EXT-SRV-ATTR:host")}},
			Deletable: true,
			Actions: []Action{
				{Label: "force down (before an evacuation)", Confirm: true, Danger: true, Request: computeServiceSet(body{"forced_down": true}),
					Enabled: func(o Object) bool { return o.Str("binary") == "nova-compute" && o.Str("forced_down") != "true" }},
				{Label: "cancel force down", Confirm: true, Request: computeServiceSet(body{"forced_down": false}),
					Enabled: func(o Object) bool { return o.Str("forced_down") == "true" }},
				{Key: "e", Label: "enable", Enabled: statusIn("disabled"), Request: computeServiceSet(body{"status": "enabled"})},
				{Key: "D", Label: "disable", Enabled: statusIn("enabled"), Form: func(o Object) *Form {
					return &Form{
						Title:  "Disable " + o.Str("binary") + " on " + o.Str("host"),
						Fields: []Field{{Key: "reason", Label: "Reason"}},
						Submit: func(v Values) (Request, error) {
							b := body{"status": "disabled"}
							set(b, v, "disabled_reason", "reason")
							return computeServiceSet(b)(o), nil
						},
						CLI: oneCommand(func(v Values, _ Namer) *Command {
							return command("compute service set", o.Str("host"), o.Str("binary")).flag("--disable", true).opt("--disable-reason", v["reason"])
						}),
					}
				}},
			},
		},
		{
			Name: "migration", Title: "Migrations", Aliases: []string{"mig"}, Group: "Compute", Admin: true,
			Service: "compute", Path: "/os-migrations", ListKey: "migrations", NameKey: "id",
			Columns: []Column{
				nameOf("migration"), ref("SERVER", "instance_uuid", "server"), attr("TYPE", "migration_type"), status("status"),
				attr("FROM", "source_compute"), attr("TO", "dest_compute"), age("created_at"),
			},
			Links: []Link{{Label: "Server", Kind: "server", Match: sameID("instance_uuid", "id")}},
			Actions: []Action{
				{Label: "abort", Confirm: true, Enabled: liveMigration("queued", "preparing", "running"), Request: func(o Object) Request {
					return Request{Method: "DELETE", Service: "compute", Path: migrationPath(o)}
				}},
				{Label: "force to complete", Confirm: true, Danger: true, Enabled: liveMigration("running"), Request: func(o Object) Request {
					return post("compute", migrationPath(o)+"/action", "force_complete", nil)
				}},
			},
			Touches: []string{"server"},
		},
		{
			Name: "computehost", Title: "Compute hosts", Hidden: true, Admin: true,
			Service: "compute", Path: "/os-services", ListKey: "services", IDKey: "host", NameKey: "host",
			Query: map[string][]string{"binary": {"nova-compute"}},
		},
		{
			Name: "hypervisorname", Title: "Hypervisors", Hidden: true, Admin: true,
			Service: "compute", Path: "/os-hypervisors", ListKey: "hypervisors",
			IDKey: "hypervisor_hostname", NameKey: "hypervisor_hostname",
		},
		{
			Name: "az", Title: "Availability zones", Hidden: true,
			Service: "compute", Path: "/os-availability-zone", ListKey: "availabilityZoneInfo",
			IDKey: "zoneName", NameKey: "zoneName",
		},
	}
}

func computeHostHint(o Object) string {
	return o.Str("zone") + " · " + o.Str("status") + " · " + o.Str("state")
}

func serverAddresses(o Object, _ Resolver) string {
	nets, _ := o.Get("addresses").(map[string]any)
	var fixed, floating []string
	for _, l := range nets {
		addrs, _ := l.([]any)
		for _, a := range addrs {
			m, _ := a.(map[string]any)
			ip := Text(m["addr"])
			if m["OS-EXT-IPS:type"] == "floating" {
				floating = append(floating, ip)
			} else {
				fixed = append(fixed, ip)
			}
		}
	}
	// IPv4 first: the column may be cut.
	order := func(l []string) {
		sort.Slice(l, func(i, j int) bool {
			a, b := strings.Contains(l[i], ":"), strings.Contains(l[j], ":")
			if a != b {
				return b
			}
			return l[i] < l[j]
		})
	}
	order(fixed)
	order(floating)
	return strings.Join(append(floating, fixed...), " ")
}

func serverFlavor(o Object, r Resolver) string {
	if n := o.Str("flavor.original_name"); n != "" {
		return n
	}
	return Name(r, "flavor", o.Str("flavor.id"))
}

func statusIn(want ...string) func(Object) bool {
	return func(o Object) bool {
		for _, w := range want {
			if strings.EqualFold(o.Str("status"), w) {
				return true
			}
		}
		return false
	}
}

func serverAction(name string, arg any) func(Object) Request {
	return func(o Object) Request {
		return Request{Method: "POST", Service: "compute", Path: "/servers/" + o.Str("id") + "/action", Body: body{name: arg}}
	}
}

func serverImageForm(o Object) *Form {
	return &Form{
		Title:  "Image from server " + o.Str("name"),
		Fields: []Field{{Key: "name", Label: "Image name", Required: true, Default: o.Str("name") + "-snapshot"}},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("server image create", n("server", o.Str("id"))).opt("--name", v["name"])
		}),
		Submit: func(v Values) (Request, error) {
			return serverAction("createImage", body{"name": v["name"]})(o), nil
		},
	}
}

func flavorHint(o Object) string {
	return fmt.Sprintf("%s vCPU · %s · %s GB", o.Str("vcpus"), mebibytes(o.Str("ram")), o.Str("disk"))
}

func serverForm() *Form {
	return &Form{
		Title: "New server",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "flavor", Label: "Flavor", Type: Select, Kind: "flavor", Required: true, Hint: flavorHint},
			{Key: "image", Label: "Image", Type: Select, Kind: "image", Required: true, Filter: statusIn("active"),
				Hint: func(o Object) string { return o.Str("visibility") + " · " + Bytes(o.Str("size")) }},
			{Key: "networks", Label: "Networks", Type: Multi, Kind: "network", Required: true,
				Help: "One port is created on each selected network."},
			{Key: "keypair", Label: "Keypair", Type: Select, Kind: "keypair"},
			{Key: "groups", Label: "Security groups", Type: Multi, Kind: "secgroup", Help: "Empty: the project's default group."},
			{Key: "zone", Label: "Availability zone", Type: Select, Kind: "az", Help: "Empty: chosen by the scheduler."},
			{Key: "boot", Label: "Boot disk", Type: Select, Options: []string{"local", "volume"}, Default: "local", Required: true,
				Help: "local: the flavor's disk. volume: a new volume created from the image."},
			{Key: "size", Label: "Volume size (GB)", Default: "20", Required: true, Visible: when("boot", "volume"), Validate: intBetween(1, 1<<20)},
			{Key: "keep", Label: "Keep the volume", Type: Bool, Visible: when("boot", "volume"), Help: "Keep it when the server is deleted."},
			{Key: "count", Label: "Count", Default: "1", Required: true, Validate: intBetween(1, 100)},
			{Key: "userdata", Label: "User data file", Help: "Path of a cloud-init file."},
			{Key: "description", Label: "Description"},
			{Key: "servergroup", Label: "Server group", Type: Select, Kind: "servergroup",
				Hint: func(o Object) string { return o.Str("policy") }},
			{Key: "properties", Label: "Properties", Validate: each(isKeyValue), Help: "Comma-separated key=value metadata."},
			{Key: "tags", Label: "Tags", Help: "Comma-separated."},
			{Key: "configdrive", Label: "Config drive", Type: Bool},
			{Key: "host", Label: "Host", Type: Select, Kind: "computehost", Admin: true, Hint: computeHostHint,
				Help: "Admin: compute host to create the server on. The scheduler still checks that it fits."},
			{Key: "hypervisor", Label: "Hypervisor", Type: Select, Kind: "hypervisorname", Admin: true,
				Help: "Admin: hypervisor hostname, for hosts with several nodes."},
			{Key: "hints", Label: "Scheduler hints", Validate: each(isKeyValue), Help: "Comma-separated key=value."},
		},
		CLI: serverCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "flavorRef": v["flavor"]}
			if v["boot"] == "volume" {
				b["block_device_mapping_v2"] = []any{body{
					"boot_index": 0, "source_type": "image", "uuid": v["image"], "destination_type": "volume",
					"volume_size": v.Int("size"), "delete_on_termination": !v.Bool("keep"),
				}}
			} else {
				b["imageRef"] = v["image"]
			}
			var nets, groups []any
			for _, id := range v.List("networks") {
				nets = append(nets, body{"uuid": id})
			}
			b["networks"] = nets
			for _, id := range v.List("groups") {
				groups = append(groups, body{"name": id})
			}
			if groups != nil {
				b["security_groups"] = groups
			}
			if n := v.Int("count"); n > 1 {
				b["min_count"], b["max_count"] = n, n
			}
			set(b, v, "key_name", "keypair", "availability_zone", "zone")
			if p := v["userdata"]; p != "" {
				data, err := readFile(p)
				if err != nil {
					return Request{}, err
				}
				b["user_data"] = base64.StdEncoding.EncodeToString(data)
			}
			if v["properties"] != "" {
				b["metadata"] = v.Map("properties")
			}
			if l := v.List("tags"); l != nil {
				b["tags"] = l
			}
			if v.Bool("configdrive") {
				b["config_drive"] = true
			}
			set(b, v, "description", "description", "host", "host", "hypervisor_hostname", "hypervisor")
			r := post("compute", "/servers", "server", b)
			hints := v.Map("hints")
			if v["servergroup"] != "" {
				hints["group"] = v["servergroup"]
			}
			if len(hints) > 0 {
				r.Body["OS-SCH-HNT:scheduler_hints"] = hints
			}
			return r, nil
		},
	}
}

func keypairForm() *Form {
	return &Form{
		Title: "Import a public key",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "file", Label: "Public key file", Required: true, Default: "~/.ssh/id_ed25519.pub"},
		},
		CLI: keypairCLI,
		Submit: func(v Values) (Request, error) {
			data, err := readFile(v["file"])
			if err != nil {
				return Request{}, err
			}
			key := strings.TrimSpace(string(data))
			if strings.Contains(key, "PRIVATE KEY") || strings.Contains(key, "\n") || !strings.Contains(key, " ") {
				return Request{}, fmt.Errorf("%s is not an OpenSSH public key", v["file"])
			}
			return post("compute", "/os-keypairs", "keypair", body{"name": v["name"], "type": "ssh", "public_key": key}), nil
		},
	}
}

func readFile(p string) ([]byte, error) {
	p, err := expandHome(p)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

func expandHome(p string) (string, error) {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, rest)
	}
	return p, nil
}

func computeServiceSet(b body) func(Object) Request {
	return func(o Object) Request {
		return Request{Method: "PUT", Service: "compute", Path: "/os-services/" + o.Str("id"), Body: b}
	}
}

func flavorForm() *Form {
	return &Form{
		Title: "New flavor (admin)",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "vcpus", Label: "vCPUs", Required: true, Default: "1", Validate: intBetween(1, 1<<16)},
			{Key: "ram", Label: "RAM (MiB)", Required: true, Default: "2048", Validate: intBetween(1, 1<<30)},
			{Key: "disk", Label: "Disk (GB)", Required: true, Default: "20", Validate: intBetween(0, 1<<20)},
			{Key: "private", Label: "Private", Type: Bool},
		},
		CLI: oneCommand(func(v Values, _ Namer) *Command {
			return command("flavor create", v["name"]).opt("--vcpus", v["vcpus"], "--ram", v["ram"], "--disk", v["disk"]).
				flag("--private", v.Bool("private"))
		}),
		Submit: func(v Values) (Request, error) {
			return post("compute", "/flavors", "flavor", body{"name": v["name"], "vcpus": v.Int("vcpus"), "ram": v.Int("ram"),
				"disk": v.Int("disk"), "os-flavor-access:is_public": !v.Bool("private")}), nil
		},
	}
}

func serverGroupForm() *Form {
	return &Form{
		Title: "New server group",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "policy", Label: "Policy", Type: Select, Required: true, Default: "anti-affinity",
				Options: []string{"affinity", "anti-affinity", "soft-affinity", "soft-anti-affinity"}},
		},
		CLI: oneCommand(func(v Values, _ Namer) *Command {
			c := command("server group create", v["name"]).opt("--policy", v["policy"])
			if strings.HasPrefix(v["policy"], "soft-") {
				c.compute = "2.15"
			}
			return c
		}),
		Submit: func(v Values) (Request, error) {
			return post("compute", "/os-server-groups", "server_group", body{"name": v["name"], "policy": v["policy"]}), nil
		},
	}
}

func aggregateForm() *Form {
	return &Form{
		Title:  "New aggregate",
		Fields: []Field{{Key: "name", Label: "Name", Required: true}, {Key: "zone", Label: "Availability zone", Help: "Created with the aggregate if it is new."}},
		CLI: oneCommand(func(v Values, _ Namer) *Command {
			return command("aggregate create", v["name"]).opt("--zone", v["zone"])
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"]}
			set(b, v, "availability_zone", "zone")
			return post("compute", "/os-aggregates", "aggregate", b), nil
		},
	}
}

func aggregateHostForm(verb string) func(Object) *Form {
	return func(o Object) *Form {
		return &Form{
			Title:  strings.ToUpper(verb[:1]) + verb[1:] + " a host: " + o.Str("name"),
			Fields: []Field{{Key: "host", Label: "Host", Type: Select, Kind: "computehost", Required: true, Hint: computeHostHint}},
			CLI: oneCommand(func(v Values, n Namer) *Command {
				return command("aggregate "+verb+" host", n("aggregate", o.Str("id")), v["host"])
			}),
			Submit: func(v Values) (Request, error) {
				return post("compute", "/os-aggregates/"+o.Str("id")+"/action", verb+"_host", body{"host": v["host"]}), nil
			},
		}
	}
}

func serverResizeForm(o Object) *Form {
	flavor := pick("flavor", "Flavor", "flavor")
	flavor.Hint, flavor.Help = flavorHint, "The resize waits for a confirmation."
	return single("Resize "+o.Str("name"), []Field{flavor},
		func(v Values, n Namer) *Command {
			return command("server resize", n("server", o.Str("id"))).opt("--flavor", n("flavor", v["flavor"]))
		},
		func(v Values) Request { return serverAction("resize", body{"flavorRef": v["flavor"]})(o) })
}

// serverMoveForm moves a server to another host; api is the microversion that
// takes the name of the host.
func serverMoveForm(verb, action, api string) func(Object) *Form {
	return func(o Object) *Form {
		return single(verb+" "+o.Str("name"),
			[]Field{{Key: "host", Label: "To host", Type: Select, Kind: "computehost", Hint: computeHostHint, Help: "Empty: chosen by the scheduler."}},
			func(v Values, n Namer) *Command {
				verb := "server migrate"
				if action == "evacuate" {
					verb = "server evacuate"
				}
				c := command(verb, n("server", o.Str("id"))).flag("--live-migration", action == "os-migrateLive").opt("--host", v["host"])
				c.compute = api
				return c
			},
			func(v Values) Request {
				b := body{}
				set(b, v, "host", "host")
				switch {
				case action == "os-migrateLive":
					b["block_migration"] = "auto"
					if v["host"] == "" {
						b["host"] = nil
					}
				case action == "migrate" && v["host"] == "":
					b = nil
				}
				return post("compute", "/servers/"+o.Str("id")+"/action", action, b)
			})
	}
}

func serverStateForm(o Object) *Form {
	return single("Reset the state of "+o.Str("name"), []Field{choose("state", "State", "active", "error")},
		func(v Values, n Namer) *Command {
			return command("server set", n("server", o.Str("id"))).opt("--state", v["state"])
		},
		func(v Values) Request { return serverAction("os-resetState", body{"state": v["state"]})(o) })
}

func migrationPath(o Object) string {
	return "/servers/" + o.Str("instance_uuid") + "/migrations/" + o.Str("id")
}

func liveMigration(status ...string) func(Object) bool {
	in := statusIn(status...)
	return func(o Object) bool { return o.Str("migration_type") == "live-migration" && in(o) }
}

func private(public string) func(Object) bool {
	return func(o Object) bool { return o.Str(public) != "true" }
}

// accessActions give or remove the access of a project to a private flavor or
// volume type.
func accessActions(kind, svc, path, access, key string) []Action {
	form := func(verb, flag string) func(Object) *Form {
		return func(o Object) *Form {
			cmd := map[string]string{"flavor": "flavor", "volumetype": "volume type"}[kind]
			return single(strings.ToUpper(verb[:1])+verb[1:]+" the access of a project: "+o.Str("name"),
				[]Field{pick("project", "Project", "project")},
				func(v Values, n Namer) *Command {
					return command(cmd+" "+flag, n(kind, o.Str("id"))).opt("--project", n("project", v["project"]))
				},
				func(v Values) Request {
					return post(svc, path+o.Str("id")+"/action", verb+access, body{key: v["project"]})
				})
		}
	}
	public := map[string]string{"flavor": "os-flavor-access:is_public", "volumetype": "is_public"}[kind]
	return []Action{
		{Label: "give access to a project", Admin: true, Enabled: private(public), Form: form("add", "set")},
		{Label: "remove the access of a project", Admin: true, Enabled: private(public), Form: form("remove", "unset")},
	}
}

func projectIDs(list, key string) func(Object) string {
	return func(o Object) string {
		out := []string{"PROJECTS"}
		for _, a := range o.Objects(list) {
			out = append(out, a.Str(key))
		}
		return strings.Join(out, "\n")
	}
}

var propertiesField = Field{Key: "properties", Label: "Properties", Required: true, Validate: each(isKeyValue), Help: "Comma-separated key=value. The others are kept."}

func withProperties(c *Command, v Values) *Command {
	for _, p := range v.List("properties") {
		c.opt("--property", p)
	}
	return c
}

func flavorPropertiesForm(o Object) *Form {
	return single("Set properties of flavor "+o.Str("name"), []Field{propertiesField},
		func(v Values, n Namer) *Command {
			return withProperties(command("flavor set", n("flavor", o.Str("id"))), v)
		},
		func(v Values) Request {
			return post("compute", "/flavors/"+o.Str("id")+"/os-extra_specs", "extra_specs", v.Map("properties"))
		})
}

func aggregatePropertiesForm(o Object) *Form {
	return single("Set properties of aggregate "+o.Str("name"), []Field{propertiesField},
		func(v Values, n Namer) *Command {
			return withProperties(command("aggregate set", n("aggregate", o.Str("id"))), v)
		},
		func(v Values) Request {
			return post("compute", "/os-aggregates/"+o.Str("id")+"/action", "set_metadata", body{"metadata": v.Map("properties")})
		})
}
