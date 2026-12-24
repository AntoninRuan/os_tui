package resource

import (
	"errors"
	"net/url"
	"path"
	"strings"
)

// platformKinds are the resources of the smaller services.
func platformKinds() []*Kind {
	lastSegment := func(attr string) func(Object) string {
		return func(o Object) string { return path.Base(o.Str(attr)) }
	}
	return []*Kind{
		{
			Name: "container", Title: "Containers", Aliases: []string{"bucket", "swift"}, Group: "Object store",
			Service: "object-store", ListKey: "", IDKey: "name", Query: map[string][]string{"format": {"json"}},
			Columns: []Column{nameOf("container"), attr("OBJECTS", "count"), size("SIZE", "bytes"), age("last_modified")},
			Links:   []Link{{Label: "Objects", Kind: "object"}},
			Open:    "Objects",
			Create: func() *Form {
				return &Form{
					Title:  "New container",
					Fields: []Field{{Key: "name", Label: "Name", Required: true}},
					CLI:    oneCommand(func(v Values, _ Namer) *Command { return command("container create", v["name"]) }),
					Submit: func(v Values) (Request, error) {
						return Request{Method: "PUT", Service: "object-store", Path: "/" + url.PathEscape(v["name"])}, nil
					},
				}
			},
			Deletable: true,
		},
		{
			Name: "object", Title: "Objects", Group: "Object store",
			Service: "object-store", ListKey: "", IDKey: "name", Query: map[string][]string{"format": {"json"}},
			PathOf:    func(p Object) string { return "/" + url.PathEscape(p.Str("name")) },
			Columns:   []Column{nameOf("object"), size("SIZE", "bytes"), attr("TYPE", "content_type"), age("last_modified")},
			Deletable: true, Touches: []string{"container"},
		},
		{
			Name: "share", Title: "Shares", Aliases: []string{"nfs"}, Group: "Shares",
			Service: "share", Path: "/shares", ListPath: "/shares/detail", ListKey: "shares",
			AllProjects: map[string][]string{"all_tenants": {"1"}},
			Columns: []Column{
				nameOf("share"), status("status"), attr("SIZE GB", "size"), attr("PROTOCOL", "share_proto"), attr("TYPE", "share_type_name"),
				ref("NETWORK", "share_network_id", "sharenetwork"), age("created_at"),
			},
			Links:  []Link{{Label: "Snapshots", Kind: "sharesnapshot", Match: sameID("id", "share_id"), Prefill: prefill("share", "id")}},
			Create: shareForm, CreateKey: "share", Deletable: true,
			Actions: []Action{
				{Label: "reset the state", Admin: true, Batch: true, Form: func(o Object) *Form {
					return single("Reset the state of "+o.Str("name"), []Field{choose("state", "State", "available", "error")},
						func(v Values, n Namer) *Command {
							return command("share set", n("share", o.Str("id"))).opt("--status", v["state"])
						},
						func(v Values) Request {
							return post("share", "/shares/"+o.Str("id")+"/action", "reset_status", body{"status": v["state"]})
						})
				}},
				{Label: "force delete", Admin: true, Confirm: true, Danger: true, Request: func(o Object) Request {
					return post("share", "/shares/"+o.Str("id")+"/action", "force_delete", nil)
				}},
			},
		},
		{
			Name: "sharesnapshot", Title: "Share snapshots", Group: "Shares",
			Service: "share", Path: "/snapshots", ListPath: "/snapshots/detail", ListKey: "snapshots",
			Columns: []Column{nameOf("sharesnapshot"), status("status"), attr("SIZE GB", "size"), ref("SHARE", "share_id", "share"), age("created_at")},
			Links:   []Link{{Label: "Share", Kind: "share", Match: sameID("share_id", "id")}},
			Create: func() *Form {
				return &Form{
					Title: "New share snapshot",
					Fields: []Field{
						{Key: "name", Label: "Name", Required: true},
						{Key: "share", Label: "Share", Type: Select, Kind: "share", Required: true},
					},
					CLI: oneCommand(func(v Values, n Namer) *Command {
						return command("share snapshot create", n("share", v["share"])).opt("--name", v["name"])
					}),
					Submit: func(v Values) (Request, error) {
						return post("share", "/snapshots", "snapshot", body{"name": v["name"], "share_id": v["share"]}), nil
					},
				}
			},
			CreateKey: "snapshot", Deletable: true,
		},
		{
			Name: "sharenetwork", Title: "Share networks", Group: "Shares",
			Service: "share", Path: "/share-networks", ListPath: "/share-networks/detail", ListKey: "share_networks",
			Columns: []Column{
				nameOf("sharenetwork"), ref("NETWORK", "neutron_net_id", "network"), ref("SUBNET", "neutron_subnet_id", "subnet"),
				attr("CIDR", "cidr"), age("created_at"),
			},
			Links: []Link{{Label: "Shares", Kind: "share", Match: sameID("id", "share_network_id")}},
			Create: func() *Form {
				return &Form{
					Title: "New share network",
					Fields: []Field{
						{Key: "name", Label: "Name", Required: true},
						{Key: "network", Label: "Network", Type: Select, Kind: "network", Required: true},
						{Key: "subnet", Label: "Subnet", Type: Select, Kind: "subnet", Required: true, Hint: cidrHint},
					},
					CLI: oneCommand(func(v Values, n Namer) *Command {
						return command("share network create").opt("--name", v["name"], "--neutron-net-id", v["network"], "--neutron-subnet-id", v["subnet"])
					}),
					Submit: func(v Values) (Request, error) {
						return post("share", "/share-networks", "share_network",
							body{"name": v["name"], "neutron_net_id": v["network"], "neutron_subnet_id": v["subnet"]}), nil
					},
				}
			},
			CreateKey: "share_network", Deletable: true,
		},
		{
			Name: "sharetype", Title: "Share types", Hidden: true,
			Service: "share", Path: "/types", ListKey: "share_types",
		},
		{
			Name: "zone", Title: "DNS zones", Aliases: []string{"dns", "zones"}, Group: "DNS",
			Service: "dns", Path: "/zones", ListKey: "zones",
			Columns: []Column{nameOf("zone"), status("status"), attr("TYPE", "type"), attr("TTL", "ttl"), attr("SERIAL", "serial"), attr("EMAIL", "email")},
			Links:   []Link{{Label: "Record sets", Kind: "recordset", Match: sameID("id", "zone_id"), Prefill: prefill("zone", "id")}},
			Open:    "Record sets",
			Create: func() *Form {
				return &Form{
					Title: "New DNS zone",
					Fields: []Field{
						{Key: "name", Label: "Name", Required: true, Validate: isFQDN, Help: "With the final dot: example.com."},
						{Key: "email", Label: "Email", Required: true, Help: "Contact of the zone, for its SOA record."},
						{Key: "ttl", Label: "TTL", Validate: intBetween(1, 1<<31-1)},
					},
					CLI: oneCommand(func(v Values, _ Namer) *Command {
						return command("zone create", v["name"]).opt("--email", v["email"], "--ttl", v["ttl"])
					}),
					Submit: func(v Values) (Request, error) {
						b := body{"name": v["name"], "email": v["email"]}
						if v["ttl"] != "" {
							b["ttl"] = v.Int("ttl")
						}
						return flat("dns", "/zones", b), nil
					},
				}
			},
			CreateKey: ".", Deletable: true, Touches: []string{"recordset"},
		},
		{
			Name: "recordset", Title: "DNS records", Aliases: []string{"record", "records", "rr"}, Group: "DNS",
			Service: "dns", Path: "/recordsets", ListKey: "recordsets",
			ItemPath: func(o Object) string { return "/zones/" + o.Str("zone_id") + "/recordsets/" + o.Str("id") },
			Columns: []Column{
				nameOf("recordset"), status("status"), attr("TYPE", "type"), joined("RECORDS", "records"), attr("TTL", "ttl"), attr("ZONE", "zone_name"),
			},
			Links:  []Link{{Label: "Zone", Kind: "zone", Match: sameID("zone_id", "id")}},
			Create: recordsetForm, CreateKey: ".", Deletable: true,
		},
		{
			Name: "stack", Title: "Stacks", Aliases: []string{"heat"}, Group: "Orchestration",
			Service: "orchestration", Path: "/stacks", ListKey: "stacks", NameKey: "stack_name",
			ItemPath: stackPath,
			Columns:  []Column{nameOf("stack"), status("stack_status"), attr("REASON", "stack_status_reason"), age("creation_time")},
			Links:    []Link{{Label: "Resources", Kind: "stackresource"}},
			Open:     "Resources",
			Create: func() *Form {
				return &Form{
					Title: "New stack",
					Fields: []Field{
						{Key: "name", Label: "Name", Required: true},
						{Key: "template", Label: "Template file", Required: true},
						{Key: "parameters", Label: "Parameters", Validate: each(isKeyValue), Help: "Comma-separated key=value."},
					},
					CLI: oneCommand(func(v Values, _ Namer) *Command {
						c := command("stack create", v["name"]).opt("--template", v["template"])
						for _, p := range v.List("parameters") {
							c.opt("--parameter", p)
						}
						return c
					}),
					Submit: func(v Values) (Request, error) {
						t, err := readFile(v["template"])
						if err != nil {
							return Request{}, err
						}
						return flat("orchestration", "/stacks", body{"stack_name": v["name"], "template": string(t), "parameters": v.Map("parameters")}), nil
					},
				}
			},
			CreateKey: "stack", Deletable: true,
		},
		{
			Name: "stackresource", Title: "Stack resources", Group: "Orchestration",
			Service: "orchestration", ListKey: "resources", IDKey: "resource_name", NameKey: "resource_name",
			PathOf: func(p Object) string { return stackPath(p) + "/resources" },
			Columns: []Column{
				nameOf("stackresource"), status("resource_status"), attr("TYPE", "resource_type"), attr("ID", "physical_resource_id"),
				attr("REASON", "resource_status_reason"),
			},
		},
		{
			Name: "cluster", Title: "Clusters", Aliases: []string{"magnum", "k8s"}, Group: "Containers",
			Service: "container-infra", Path: "/clusters", ListKey: "clusters", IDKey: "uuid",
			Columns: []Column{
				nameOf("cluster"), status("status"), attr("MASTERS", "master_count"), attr("NODES", "node_count"),
				ref("TEMPLATE", "cluster_template_id", "clustertemplate"), attr("KEYPAIR", "keypair"),
			},
			Links:     []Link{{Label: "Stack", Kind: "stack", Match: sameID("stack_id", "id")}},
			Deletable: true,
		},
		{
			Name: "clustertemplate", Title: "Cluster templates", Group: "Containers",
			Service: "container-infra", Path: "/clustertemplates", ListKey: "clustertemplates", IDKey: "uuid",
			Columns:   []Column{nameOf("clustertemplate"), attr("COE", "coe"), attr("IMAGE", "image_id"), yesNo("PUBLIC", "public")},
			Links:     []Link{{Label: "Clusters", Kind: "cluster", Match: sameID("uuid", "cluster_template_id")}},
			Deletable: true,
		},
		{
			Name: "secret", Title: "Secrets", Aliases: []string{"barbican"}, Group: "Key manager",
			Service: "key-manager", Path: "/secrets", ListKey: "secrets", ID: lastSegment("secret_ref"),
			Query: map[string][]string{"limit": {"100"}},
			Columns: []Column{
				nameOf("secret"), status("status"), attr("TYPE", "secret_type"), attr("ALGORITHM", "algorithm"), attr("BITS", "bit_length"),
				attr("EXPIRES", "expiration"), age("created"),
			},
			Deletable: true,
		},
		{
			Name: "secretcontainer", Title: "Secret containers", Group: "Key manager",
			Service: "key-manager", Path: "/containers", ListKey: "containers", ID: lastSegment("container_ref"),
			Query: map[string][]string{"limit": {"100"}},
			Columns: []Column{
				nameOf("secretcontainer"), status("status"), attr("TYPE", "type"),
				{Title: "SECRETS", Value: func(o Object, _ Resolver) string {
					var out []any
					for _, r := range o.Objects("secret_refs") {
						out = append(out, r["name"])
					}
					return join(out)
				}},
				age("created"),
			},
			Links: []Link{{Label: "Secrets", Kind: "secret", Match: func(p, c Object) bool {
				for _, r := range p.Objects("secret_refs") {
					if path.Base(r.Str("secret_ref")) == path.Base(c.Str("secret_ref")) {
						return true
					}
				}
				return false
			}}},
			Deletable: true,
		},
		{
			Name: "node", Title: "Bare metal nodes", Aliases: []string{"nodes", "ironic", "bm"}, Group: "Bare metal", Admin: true,
			Service: "baremetal", Path: "/nodes", ListPath: "/nodes/detail", ListKey: "nodes", IDKey: "uuid",
			Columns: []Column{
				nameOf("node"), healthy("PROVISION", "provision_state"), healthy("POWER", "power_state"), yesNo("MAINTENANCE", "maintenance"),
				ref("SERVER", "instance_uuid", "server"), attr("DRIVER", "driver"), attr("CLASS", "resource_class"), detail("ERROR", "last_error"),
			},
			Links: []Link{
				{Label: "Ports", Kind: "nodeport", Match: sameID("uuid", "node_uuid")},
				{Label: "Server", Kind: "server", Match: sameID("instance_uuid", "id")},
			},
			Actions: []Action{
				{Key: "s", Label: "power on", Confirm: true, Request: nodePower("power on")},
				{Key: "S", Label: "power off", Confirm: true, Danger: true, Request: nodePower("power off")},
				{Key: "b", Label: "reboot", Confirm: true, Danger: true, Request: nodePower("rebooting")},
				{Label: "change the provision state", Batch: true, Form: nodeProvisionForm},
				{Label: "set maintenance", Batch: true, Enabled: func(o Object) bool { return o.Str("maintenance") != "true" }, Form: nodeMaintenanceForm},
				{Label: "unset maintenance", Enabled: func(o Object) bool { return o.Str("maintenance") == "true" }, Request: func(o Object) Request {
					return Request{Method: "DELETE", Service: "baremetal", Path: "/nodes/" + o.Str("uuid") + "/maintenance"}
				}},
			},
		},
		{
			Name: "nodeport", Title: "Bare metal ports", Group: "Bare metal", Admin: true,
			Service: "baremetal", Path: "/ports", ListPath: "/ports/detail", ListKey: "ports", IDKey: "uuid", NameKey: "address",
			Columns: []Column{nameOf("nodeport"), ref("NODE", "node_uuid", "node"), yesNo("PXE", "pxe_enabled"), attr("PHYSICAL NETWORK", "physical_network")},
			Links:   []Link{{Label: "Node", Kind: "node", Match: sameID("node_uuid", "uuid")}},
		},
		{
			Name: "provider", Title: "Resource providers", Aliases: []string{"rp", "placement"}, Group: "Placement", Admin: true,
			Service: "placement", Path: "/resource_providers", ListKey: "resource_providers", IDKey: "uuid",
			Columns: []Column{nameOf("provider"), attr("ID", "uuid"), attr("GENERATION", "generation"), ref("PARENT", "parent_provider_uuid", "provider")},
			Links:   []Link{{Label: "Hypervisor", Kind: "hypervisor", Match: sameID("uuid", "id")}},
			Actions: []Action{
				{Key: "i", Label: "show the inventory", Output: tableOf("inventories", "total", "reserved", "allocation_ratio", "max_unit"),
					Request: get("placement", func(o Object) string { return "/resource_providers/" + o.Str("uuid") + "/inventories" })},
				{Key: "u", Label: "show the usage", Output: tableOf("usages", "used"),
					Request: get("placement", func(o Object) string { return "/resource_providers/" + o.Str("uuid") + "/usages" })},
			},
		},
		{
			Name: "workflow", Title: "Workflows", Aliases: []string{"mistral", "wf"}, Group: "Workflow",
			Service: "workflow", Path: "/workflows", ListKey: "workflows",
			Columns:   []Column{nameOf("workflow"), attr("SCOPE", "scope"), attr("INPUT", "input"), age("created_at")},
			Links:     []Link{{Label: "Executions", Kind: "execution", Match: sameID("id", "workflow_id")}},
			Deletable: true,
		},
		{
			Name: "execution", Title: "Executions", Aliases: []string{"exec"}, Group: "Workflow",
			Service: "workflow", Path: "/executions", ListKey: "executions", NameKey: "workflow_name",
			Columns:   []Column{nameOf("execution"), attr("ID", "id"), healthy("STATE", "state"), attr("DESCRIPTION", "description"), age("created_at")},
			Links:     []Link{{Label: "Workflow", Kind: "workflow", Match: sameID("workflow_id", "id")}},
			Deletable: true,
		},
	}
}

func nodePower(target string) func(Object) Request {
	return func(o Object) Request {
		return Request{Method: "PUT", Service: "baremetal", Path: "/nodes/" + o.Str("uuid") + "/states/power", Body: body{"target": target}}
	}
}

func stackPath(o Object) string {
	return "/stacks/" + url.PathEscape(o.Str("stack_name")) + "/" + url.PathEscape(o.Str("id"))
}

func isFQDN(s string) error {
	if !strings.HasSuffix(s, ".") {
		return errors.New("the final dot is missing")
	}
	return nil
}

func recordsetForm() *Form {
	return &Form{
		Title: "New DNS record",
		Fields: []Field{
			{Key: "zone", Label: "Zone", Type: Select, Kind: "zone", Required: true},
			{Key: "name", Label: "Name", Required: true, Validate: isFQDN, Help: "Fully qualified, with the final dot: www.example.com."},
			{Key: "type", Label: "Type", Type: Select, Options: []string{"A", "AAAA", "CNAME", "MX", "TXT", "SRV", "NS", "PTR", "CAA"}, Default: "A", Required: true},
			{Key: "records", Label: "Records", Required: true, Help: "Comma-separated values."},
			{Key: "ttl", Label: "TTL", Validate: intBetween(1, 1<<31-1), Help: "Empty: the TTL of the zone."},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			c := command("recordset create", n("zone", v["zone"]), v["name"]).opt("--type", v["type"])
			for _, r := range v.List("records") {
				c.opt("--record", r)
			}
			return c.opt("--ttl", v["ttl"])
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "type": v["type"], "records": v.List("records")}
			if v["ttl"] != "" {
				b["ttl"] = v.Int("ttl")
			}
			return flat("dns", "/zones/"+v["zone"]+"/recordsets", b), nil
		},
	}
}

func shareForm() *Form {
	return &Form{
		Title: "New share",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "size", Label: "Size (GB)", Required: true, Default: "10", Validate: intBetween(1, 1<<20)},
			{Key: "protocol", Label: "Protocol", Type: Select, Options: []string{"NFS", "CIFS", "CephFS"}, Default: "NFS", Required: true},
			{Key: "type", Label: "Type", Type: Select, Kind: "sharetype", Help: "Empty: the default type."},
			{Key: "network", Label: "Share network", Type: Select, Kind: "sharenetwork"},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("share create", v["protocol"], v["size"]).opt("--name", v["name"], "--share-type", n("sharetype", v["type"]),
				"--share-network", n("sharenetwork", v["network"]))
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "size": v.Int("size"), "share_proto": v["protocol"]}
			set(b, v, "share_type", "type", "share_network_id", "network")
			return post("share", "/shares", "share", b), nil
		},
	}
}

func nodeProvisionForm(o Object) *Form {
	return single("Provision state of "+o.Str("name"), []Field{choose("target", "Action", "manage", "provide", "inspect", "abort")},
		func(v Values, _ Namer) *Command { return command("baremetal node "+v["target"], o.Str("uuid")) },
		func(v Values) Request {
			return Request{Method: "PUT", Service: "baremetal", Path: "/nodes/" + o.Str("uuid") + "/states/provision", Body: body{"target": v["target"]}}
		})
}

func nodeMaintenanceForm(o Object) *Form {
	return single("Maintenance of "+o.Str("name"), []Field{{Key: "reason", Label: "Reason"}},
		func(v Values, _ Namer) *Command {
			return command("baremetal node maintenance set", o.Str("uuid")).opt("--reason", v["reason"])
		},
		func(v Values) Request {
			return Request{Method: "PUT", Service: "baremetal", Path: "/nodes/" + o.Str("uuid") + "/maintenance", Body: body{"reason": v["reason"]}}
		})
}
