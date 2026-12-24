package resource

import (
	"fmt"
	"net/netip"
	"strings"
)

func networkKinds() []*Kind {
	return []*Kind{
		{
			Name: "network", Title: "Networks", Aliases: []string{"n", "net", "nets"}, Group: "Network",
			Service: "network", Path: "/networks", ListKey: "networks",
			Columns: []Column{
				nameOf("network"), status("status"),
				{Title: "SUBNETS", Ref: "subnet", Value: func(o Object, r Resolver) string {
					var out []string
					for _, id := range o.List("subnets") {
						if s, ok := r.Lookup("subnet", Text(id)); ok {
							out = append(out, s.Str("cidr"))
						} else {
							out = append(out, Text(id)[:min(8, len(Text(id)))])
						}
					}
					return strings.Join(out, " ")
				}},
				attr("MTU", "mtu"), yesNo("SHARED", "shared"), yesNo("EXTERNAL", "router:external"),
				attr("VLAN", "provider:segmentation_id"),
				detail("PROVIDER", "provider:network_type"),
				detail("PROJECT", "project_id"),
			},
			Open: "Subnets",
			Links: []Link{
				{Label: "Subnets", Kind: "subnet", Match: sameID("id", "network_id"), Prefill: prefill("network", "id")},
				{Label: "Ports", Kind: "port", Match: sameID("id", "network_id"), Prefill: prefill("network", "id")},
				{Label: "DHCP agents", Kind: "networkagent"},
			},
			Actions: []Action{{Label: "change external / shared", Admin: true, Form: networkFlagsForm}},
			Create:  networkForm, CreateKey: "network", Deletable: true, Touches: []string{"subnet"},
		},
		{
			Name: "subnet", Title: "Subnets", Aliases: []string{"sub", "subs"}, Group: "Network",
			Service: "network", Path: "/subnets", ListKey: "subnets",
			Columns: []Column{
				nameOf("subnet"), ref("NETWORK", "network_id", "network"), attr("CIDR", "cidr"),
				attr("GATEWAY", "gateway_ip"), yesNo("DHCP", "enable_dhcp"),
				{Title: "DNS", Value: func(o Object, _ Resolver) string { return join(o.List("dns_nameservers")) }},
				{Title: "POOLS", Value: func(o Object, _ Resolver) string {
					var out []string
					for _, p := range o.Objects("allocation_pools") {
						out = append(out, p.Str("start")+"-"+p.Str("end"))
					}
					return strings.Join(out, " ")
				}},
			},
			Open: "Ports",
			Links: []Link{
				{Label: "Network", Kind: "network", Match: sameID("network_id", "id")},
				{Label: "Ports", Kind: "port", Match: func(p, c Object) bool {
					for _, ip := range c.Objects("fixed_ips") {
						if ip.Str("subnet_id") == p.Str("id") {
							return true
						}
					}
					return false
				}, Prefill: prefill("network", "network_id")},
			},
			Create: subnetForm, CreateKey: "subnet", Deletable: true, Touches: []string{"network"},
		},
		{
			Name: "port", Title: "Ports", Aliases: []string{"p"}, Group: "Network",
			Service: "network", Path: "/ports", ListKey: "ports",
			Columns: []Column{
				nameOf("port"), status("status"),
				{Title: "FIXED IPS", Value: func(o Object, _ Resolver) string {
					var out []string
					for _, ip := range o.Objects("fixed_ips") {
						out = append(out, ip.Str("ip_address"))
					}
					return strings.Join(out, " ")
				}},
				ref("NETWORK", "network_id", "network"),
				{Title: "DEVICE", Ref: "server", Value: portDevice},
				attr("MAC", "mac_address"), detail("OWNER", "device_owner"),
				adminOnly(attr("HOST", "binding:host_id")), detail("BINDING", "binding:vif_type"),
			},
			Links: []Link{
				{Label: "Network", Kind: "network", Match: sameID("network_id", "id")},
				{Label: "Server", Kind: "server", Match: sameID("device_id", "id")},
				{Label: "Floating IPs", Kind: "floatingip", Match: sameID("id", "port_id"), Prefill: prefill("port", "id")},
				{Label: "Security groups", Kind: "secgroup", Match: func(p, c Object) bool {
					for _, id := range p.List("security_groups") {
						if Text(id) == c.Str("id") {
							return true
						}
					}
					return false
				}},
			},
			Actions: []Action{{Label: "bind to a host", Admin: true, Form: portHostForm}},
			Create:  portForm, CreateKey: "port", Deletable: true, Touches: []string{"server"},
		},
		{
			Name: "router", Title: "Routers", Aliases: []string{"r", "rt"}, Group: "Network",
			Service: "network", Path: "/routers", ListKey: "routers",
			Columns: []Column{
				nameOf("router"), status("status"),
				ref("GATEWAY", "external_gateway_info.network_id", "network"),
				{Title: "GATEWAY IPS", Value: func(o Object, _ Resolver) string {
					var out []string
					for _, ip := range o.Objects("external_gateway_info.external_fixed_ips") {
						out = append(out, ip.Str("ip_address"))
					}
					return strings.Join(out, " ")
				}},
				yesNo("SNAT", "external_gateway_info.enable_snat"), yesNo("ADMIN UP", "admin_state_up"),
			},
			Open:  "Ports",
			Links: []Link{{Label: "Ports", Kind: "port", Match: sameID("id", "device_id")}, {Label: "L3 agents", Kind: "routeragent"}},
			Actions: []Action{
				{Key: "i", Label: "add a subnet interface", Form: routerInterfaceForm("add")},
				{Key: "I", Label: "remove a subnet interface", Form: routerInterfaceForm("remove")},
				{Key: "w", Label: "set the gateway", Form: routerGatewayForm},
			},
			Create: routerForm, CreateKey: "router", Deletable: true, Touches: []string{"port"},
		},
		{
			Name: "floatingip", Title: "Floating IPs", Aliases: []string{"f", "fip", "fips"}, Group: "Network",
			Service: "network", Path: "/floatingips", ListKey: "floatingips", NameKey: "floating_ip_address",
			Columns: []Column{
				{Title: "ADDRESS", Value: func(o Object, _ Resolver) string { return o.Str("floating_ip_address") }},
				status("status"), attr("FIXED IP", "fixed_ip_address"),
				{Title: "PORT", Ref: "port", Value: func(o Object, r Resolver) string {
					if p, ok := r.Lookup("port", o.Str("port_id")); ok {
						if d := portDevice(p, r); d != "" {
							return d
						}
					}
					return Name(r, "port", o.Str("port_id"))
				}},
				ref("NETWORK", "floating_network_id", "network"),
				attr("DESCRIPTION", "description"),
			},
			Links: []Link{
				{Label: "Port", Kind: "port", Match: sameID("port_id", "id")},
				{Label: "Port forwardings", Kind: "portforwarding"},
			},
			Actions: []Action{
				{Key: "p", Label: "associate with a port", Form: floatingAssociateForm},
				{Key: "u", Label: "disassociate", Confirm: true, Enabled: func(o Object) bool { return o.Str("port_id") != "" },
					Request: func(o Object) Request { return floatingUpdate(o, nil) }},
			},
			Create: floatingForm, CreateKey: "floatingip", Deletable: true, Touches: []string{"server"},
		},
		{
			Name: "secgroup", Title: "Security groups", Aliases: []string{"sg", "secgroups"}, Group: "Network",
			Service: "network", Path: "/security-groups", ListKey: "security_groups",
			Columns: []Column{
				nameOf("secgroup"),
				{Title: "RULES", Value: func(o Object, _ Resolver) string { return fmt.Sprint(len(o.List("security_group_rules"))) }},
				attr("DESCRIPTION", "description"), detail("PROJECT", "project_id"),
			},
			Open: "Rules",
			Links: []Link{
				{Label: "Rules", Kind: "secrule", Match: sameID("id", "security_group_id"), Prefill: prefill("group", "id")},
			},
			Create: secgroupForm, CreateKey: "security_group", Deletable: true, Touches: []string{"secrule"},
		},
		{
			Name: "secrule", Title: "Security rules", Aliases: []string{"rule", "rules", "sgr"}, Group: "Network",
			Service: "network", Path: "/security-group-rules", ListKey: "security_group_rules",
			Columns: []Column{
				ref("GROUP", "security_group_id", "secgroup"), attr("DIRECTION", "direction"), attr("TYPE", "ethertype"),
				{Title: "PROTOCOL", Value: func(o Object, _ Resolver) string { return orAny(o.Str("protocol")) }},
				{Title: "PORTS", Value: func(o Object, _ Resolver) string {
					lo, hi := o.Str("port_range_min"), o.Str("port_range_max")
					if lo == hi {
						return orAny(lo)
					}
					return lo + "-" + hi
				}},
				{Title: "REMOTE", Value: func(o Object, r Resolver) string {
					if g := o.Str("remote_group_id"); g != "" {
						return "group " + Name(r, "secgroup", g)
					}
					return orAny(o.Str("remote_ip_prefix"))
				}},
				attr("DESCRIPTION", "description"),
			},
			Links:  []Link{{Label: "Security group", Kind: "secgroup", Match: sameID("security_group_id", "id")}},
			Create: secruleForm, CreateKey: "security_group_rule", Deletable: true, Touches: []string{"secgroup"},
		},
		{
			Name: "portforwarding", Title: "Port forwardings", Group: "Network",
			Service: "network", ListKey: "port_forwardings", NameKey: "external_port",
			PathOf: func(p Object) string { return "/floatingips/" + p.Str("id") + "/port_forwardings" },
			Columns: []Column{
				attr("EXTERNAL", "external_port"), attr("PROTOCOL", "protocol"), attr("INTERNAL IP", "internal_ip_address"),
				attr("INTERNAL", "internal_port"), ref("PORT", "internal_port_id", "port"),
			},
			CreateIn: portForwardingForm, CreateKey: "port_forwarding", Deletable: true,
		},
		{
			Name: "trunk", Title: "Trunks", Group: "Network",
			Service: "network", Path: "/trunks", ListKey: "trunks",
			Columns: []Column{
				nameOf("trunk"), status("status"), ref("PARENT PORT", "port_id", "port"),
				{Title: "SUBPORTS", Value: func(o Object, _ Resolver) string { return fmt.Sprint(len(o.List("sub_ports"))) }},
			},
			Links:  []Link{{Label: "Parent port", Kind: "port", Match: sameID("port_id", "id")}},
			Create: trunkForm, CreateKey: "trunk", Deletable: true, Touches: []string{"port"},
		},
		{
			Name: "subnetpool", Title: "Subnet pools", Aliases: []string{"pools"}, Group: "Network",
			Service: "network", Path: "/subnetpools", ListKey: "subnetpools",
			Columns: []Column{
				nameOf("subnetpool"), joined("PREFIXES", "prefixes"), attr("DEFAULT LENGTH", "default_prefixlen"), yesNo("SHARED", "shared"),
			},
			Links:  []Link{{Label: "Subnets", Kind: "subnet", Match: sameID("id", "subnetpool_id")}},
			Create: subnetPoolForm, CreateKey: "subnetpool", Deletable: true,
		},
		{
			Name: "addressscope", Title: "Address scopes", Aliases: []string{"scope"}, Group: "Network",
			Service: "network", Path: "/address-scopes", ListKey: "address_scopes",
			Columns: []Column{nameOf("addressscope"), attr("IP VERSION", "ip_version"), yesNo("SHARED", "shared")},
			Links:   []Link{{Label: "Subnet pools", Kind: "subnetpool", Match: sameID("id", "address_scope_id")}},
			Create:  addressScopeForm, CreateKey: "address_scope", Deletable: true,
		},
		{
			Name: "addressgroup", Title: "Address groups", Aliases: []string{"ag"}, Group: "Network",
			Service: "network", Path: "/address-groups", ListKey: "address_groups",
			Columns: []Column{nameOf("addressgroup"), joined("ADDRESSES", "addresses"), attr("DESCRIPTION", "description")},
			Create:  addressGroupForm, CreateKey: "address_group", Deletable: true,
		},
		{
			Name: "qos", Title: "QoS policies", Group: "Network",
			Service: "network", Path: "/qos/policies", ListKey: "policies",
			Columns: []Column{
				nameOf("qos"), yesNo("SHARED", "shared"),
				{Title: "RULES", Value: func(o Object, _ Resolver) string {
					var out []string
					for _, r := range o.Objects("rules") {
						d := r.Str("type")
						if v := r.Str("max_kbps"); v != "" {
							d += " " + v + "kbps " + r.Str("direction")
						}
						out = append(out, d)
					}
					return strings.Join(out, ", ")
				}},
			},
			Actions: []Action{{Key: "i", Label: "add a bandwidth limit", Form: qosLimitForm}},
			Create:  qosForm, CreateKey: "policy", Deletable: true,
		},
		{
			Name: "rbac", Title: "RBAC policies", Group: "Network",
			Service: "network", Path: "/rbac-policies", ListKey: "rbac_policies", NameKey: "id",
			Columns: []Column{
				nameOf("rbac"), attr("TYPE", "object_type"), attr("OBJECT", "object_id"), attr("ACTION", "action"),
				attr("TARGET PROJECT", "target_tenant"),
			},
			Links:  []Link{{Label: "Network", Kind: "network", Match: sameID("object_id", "id")}},
			Create: rbacForm, CreateKey: "rbac_policy", Deletable: true,
		},
		{
			Name: "agent", Title: "Network agents", Aliases: []string{"agents"}, Group: "Network", Admin: true,
			Service: "network", Path: "/agents", ListKey: "agents", NameKey: "host",
			Columns: []Column{
				attr("HOST", "host"), attr("TYPE", "agent_type"),
				alive,
				yesNo("ADMIN UP", "admin_state_up"), attr("ZONE", "availability_zone"), attr("BINARY", "binary"),
			},
			Links: []Link{
				{Label: "Routers (L3 agent)", Kind: "agentrouter"},
				{Label: "Networks (DHCP agent)", Kind: "agentnetwork"},
			},
			Actions: []Action{
				{Key: "e", Label: "enable", Request: agentSet(true), Enabled: func(o Object) bool { return o.Str("admin_state_up") != "true" }},
				{Key: "D", Label: "disable", Confirm: true, Request: agentSet(false), Enabled: func(o Object) bool { return o.Str("admin_state_up") == "true" }},
			},
			Deletable: true,
		},
		{
			Name: "agentrouter", Title: "Routers of an agent", Group: "Network", Admin: true,
			Service: "network", ListKey: "routers",
			PathOf:   func(p Object) string { return "/agents/" + p.Str("id") + "/l3-routers" },
			Columns:  []Column{nameOf("agentrouter"), status("status"), attr("ID", "id")},
			CreateIn: agentAddForm("l3", "router"), Deletable: true,
		},
		{
			Name: "agentnetwork", Title: "Networks of an agent", Group: "Network", Admin: true,
			Service: "network", ListKey: "networks",
			PathOf:   func(p Object) string { return "/agents/" + p.Str("id") + "/dhcp-networks" },
			Columns:  []Column{nameOf("agentnetwork"), status("status"), attr("ID", "id")},
			CreateIn: agentAddForm("dhcp", "network"), Deletable: true,
		},
		{
			Name: "routeragent", Title: "L3 agents of a router", Group: "Network", Admin: true,
			Service: "network", ListKey: "agents", NameKey: "host",
			PathOf:  func(p Object) string { return "/routers/" + p.Str("id") + "/l3-agents" },
			Columns: []Column{attr("HOST", "host"), alive, attr("HA STATE", "ha_state"), yesNo("ADMIN UP", "admin_state_up")},
		},
		{
			Name: "networkagent", Title: "DHCP agents of a network", Group: "Network", Admin: true,
			Service: "network", ListKey: "agents", NameKey: "host",
			PathOf:  func(p Object) string { return "/networks/" + p.Str("id") + "/dhcp-agents" },
			Columns: []Column{attr("HOST", "host"), alive, yesNo("ADMIN UP", "admin_state_up")},
		},
		{
			Name: "segment", Title: "Segments", Aliases: []string{"seg"}, Group: "Network", Admin: true,
			Service: "network", Path: "/segments", ListKey: "segments",
			Columns: []Column{
				nameOf("segment"), ref("NETWORK", "network_id", "network"), attr("TYPE", "network_type"),
				attr("PHYSICAL NETWORK", "physical_network"), attr("ID", "segmentation_id"),
			},
			Links:     []Link{{Label: "Network", Kind: "network", Match: sameID("network_id", "id")}},
			Deletable: true,
		},
	}
}

func orAny(s string) string {
	if s == "" {
		return "any"
	}
	return s
}

func join(l []any) string {
	var out []string
	for _, v := range l {
		out = append(out, Text(v))
	}
	return strings.Join(out, " ")
}

func prefill(field, path string) func(Object) map[string]string {
	return func(o Object) map[string]string { return map[string]string{field: o.Str(path)} }
}

func portDevice(o Object, r Resolver) string {
	id := o.Str("device_id")
	if s, ok := r.Lookup("server", id); ok {
		return ByName("server").NameOf(s)
	}
	if owner := o.Str("device_owner"); owner != "" {
		return owner
	}
	return id
}

func isExternal(o Object) bool { return o.Str("router:external") == "true" }

func cidrHint(o Object) string { return o.Str("cidr") }

func portHint(o Object) string {
	var ips []string
	for _, ip := range o.Objects("fixed_ips") {
		ips = append(ips, ip.Str("ip_address"))
	}
	return strings.Join(ips, " ") + " " + o.Str("device_owner")
}

func subnetFields(required bool, visible func(Values) bool) []Field {
	return []Field{
		{Key: "cidr", Label: "CIDR", Required: required, Validate: isCIDR, Help: "e.g. 192.168.10.0/24 or fd00:10::/64"},
		{Key: "gateway", Label: "Gateway", Visible: visible, Help: "Empty: the first address. none: no gateway.",
			Validate: func(s string) error {
				if s == "none" {
					return nil
				}
				return isIP(s)
			}},
		{Key: "dhcp", Label: "DHCP", Type: Bool, Default: "true", Visible: visible},
		{Key: "dns", Label: "DNS servers", Visible: visible, Validate: each(isIP), Help: "Comma-separated addresses."},
		{Key: "pools", Label: "Allocation pools", Visible: visible, Validate: each(isPool),
			Help: "Comma-separated first-last ranges. Empty: the whole subnet."},
	}
}

func subnetBody(v Values, name, network string) body {
	b := body{"name": name, "network_id": network, "cidr": v["cidr"], "ip_version": 4, "enable_dhcp": v.Bool("dhcp")}
	if p, err := netip.ParsePrefix(v["cidr"]); err == nil && p.Addr().Is6() {
		b["ip_version"] = 6
	}
	switch v["gateway"] {
	case "":
	case "none":
		b["gateway_ip"] = nil
	default:
		b["gateway_ip"] = v["gateway"]
	}
	if l := v.List("dns"); l != nil {
		b["dns_nameservers"] = l
	}
	var pools []any
	for _, p := range v.List("pools") {
		a, z, _ := strings.Cut(p, "-")
		pools = append(pools, body{"start": strings.TrimSpace(a), "end": strings.TrimSpace(z)})
	}
	if pools != nil {
		b["allocation_pools"] = pools
	}
	set(b, v, "project_id", "project")
	return b
}

func networkForm() *Form {
	fields := []Field{
		{Key: "name", Label: "Name", Required: true},
		{Key: "mtu", Label: "MTU", Validate: intBetween(68, 65535), Help: "Empty: the default of the cloud."},
		{Key: "provider", Label: "Provider type", Help: "Admin or vRack only: vlan, vxlan, vrack... Empty: the default of the cloud."},
		{Key: "physical", Label: "Physical network", Visible: nonEmpty("provider")},
		{Key: "segment", Label: "Segmentation ID", Visible: nonEmpty("provider"), Validate: intBetween(0, 1<<24), Help: "VLAN or VXLAN ID."},
		{Key: "external", Label: "External", Type: Bool, Help: "Admin only."},
		{Key: "shared", Label: "Shared", Type: Bool, Help: "Admin only."},
		ownerField,
	}
	subnet := subnetFields(false, nonEmpty("cidr"))
	subnet[0].Label, subnet[0].Help = "Subnet CIDR", "Also create a subnet. Empty: none."
	return &Form{
		Title: "New network", Fields: append(fields, subnet...),
		CLI: networkCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"]}
			if v["mtu"] != "" {
				b["mtu"] = v.Int("mtu")
			}
			set(b, v, "provider:network_type", "provider", "provider:physical_network", "physical")
			if v["segment"] != "" {
				b["provider:segmentation_id"] = v.Int("segment")
			}
			if v.Bool("external") {
				b["router:external"] = true
			}
			if v.Bool("shared") {
				b["shared"] = true
			}
			set(b, v, "project_id", "project")
			r := post("network", "/networks", "network", b)
			if v["cidr"] != "" {
				r.Next = func(o Object) *Request {
					s := post("network", "/subnets", "subnet", subnetBody(v, v["name"]+"-subnet", o.Str("network.id")))
					return &s
				}
			}
			return r, nil
		},
	}
}

func subnetForm() *Form {
	return &Form{
		Title: "New subnet",
		Fields: append(append([]Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "network", Label: "Network", Type: Select, Kind: "network", Required: true},
		}, subnetFields(true, nil)...), ownerField),
		CLI: subnetCLI,
		Submit: func(v Values) (Request, error) {
			return post("network", "/subnets", "subnet", subnetBody(v, v["name"], v["network"])), nil
		},
	}
}

func portForm() *Form {
	return &Form{
		Title: "New port",
		Fields: []Field{
			{Key: "name", Label: "Name"},
			{Key: "network", Label: "Network", Type: Select, Kind: "network", Required: true},
			{Key: "ip", Label: "Fixed IP", Validate: isIP, Help: "Empty: allocated by Neutron."},
			{Key: "host", Label: "Host binding", Type: Select, Kind: "computehost", Admin: true, Help: "Admin: binding:host_id."},
			{Key: "device", Label: "Device owner", Admin: true, Help: "Admin: such as network:dhcp."},
			ownerField,
			{Key: "groups", Label: "Security groups", Type: Multi, Kind: "secgroup", Help: "Empty: the project's default group."},
		},
		CLI: portCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"network_id": v["network"]}
			set(b, v, "name", "name", "binding:host_id", "host", "device_owner", "device", "project_id", "project")
			if v["ip"] != "" {
				b["fixed_ips"] = []any{body{"ip_address": v["ip"]}}
			}
			if l := v.List("groups"); l != nil {
				b["security_groups"] = l
			}
			return post("network", "/ports", "port", b), nil
		},
	}
}

func routerForm() *Form {
	return &Form{
		Title: "New router",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "gateway", Label: "External network", Type: Select, Kind: "network", Filter: isExternal},
			{Key: "distributed", Label: "Distributed", Type: Select, Options: []string{"true", "false"}, Admin: true, Help: "Admin. Empty: the default of the cloud."},
			{Key: "ha", Label: "Highly available", Type: Select, Options: []string{"true", "false"}, Admin: true, Help: "Admin. Empty: the default of the cloud."},
			ownerField,
		},
		CLI: routerCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"]}
			if v["gateway"] != "" {
				b["external_gateway_info"] = body{"network_id": v["gateway"]}
			}
			for _, k := range []string{"distributed", "ha"} {
				if v[k] != "" {
					b[k] = v.Bool(k)
				}
			}
			set(b, v, "project_id", "project")
			return post("network", "/routers", "router", b), nil
		},
	}
}

func routerInterfaceForm(verb string) func(Object) *Form {
	return func(o Object) *Form {
		return &Form{
			Title:  strings.ToUpper(verb[:1]) + verb[1:] + " an interface of router " + o.Str("name"),
			Fields: []Field{{Key: "subnet", Label: "Subnet", Type: Select, Kind: "subnet", Required: true, Hint: cidrHint}},
			CLI: oneCommand(func(v Values, n Namer) *Command {
				return command("router "+verb+" subnet", n("router", o.Str("id")), n("subnet", v["subnet"]))
			}),
			Submit: func(v Values) (Request, error) {
				return Request{Method: "PUT", Service: "network",
					Path: "/routers/" + o.Str("id") + "/" + verb + "_router_interface", Body: body{"subnet_id": v["subnet"]}}, nil
			},
		}
	}
}

func routerGatewayForm(o Object) *Form {
	return &Form{
		Title: "Gateway of router " + o.Str("name"),
		Fields: []Field{{Key: "network", Label: "External network", Type: Select, Kind: "network", Filter: isExternal,
			Default: o.Str("external_gateway_info.network_id"), Help: "Empty: remove the gateway."}},
		CLI: routerGatewayCLI(o),
		Submit: func(v Values) (Request, error) {
			gw := body{}
			set(gw, v, "network_id", "network")
			return Request{Method: "PUT", Service: "network", Path: "/routers/" + o.Str("id"),
				Body: body{"router": body{"external_gateway_info": gw}}}, nil
		},
	}
}

func floatingForm() *Form {
	return &Form{
		Title: "New floating IP",
		Fields: []Field{
			{Key: "network", Label: "External network", Type: Select, Kind: "network", Required: true, Filter: isExternal},
			{Key: "port", Label: "Port", Type: Select, Kind: "port", Hint: portHint, Help: "Empty: associate it later."},
			{Key: "address", Label: "Address", Admin: true, Validate: isIP, Help: "Admin: a specific address."},
			ownerField,
			{Key: "description", Label: "Description"},
		},
		CLI: floatingCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"floating_network_id": v["network"]}
			set(b, v, "port_id", "port", "description", "description", "floating_ip_address", "address", "project_id", "project")
			return post("network", "/floatingips", "floatingip", b), nil
		},
	}
}

func floatingUpdate(o Object, port any) Request {
	return Request{Method: "PUT", Service: "network", Path: "/floatingips/" + o.Str("id"),
		Body: body{"floatingip": body{"port_id": port}}}
}

func floatingAssociateForm(o Object) *Form {
	return &Form{
		Title:  "Associate " + o.Str("floating_ip_address"),
		Fields: []Field{{Key: "port", Label: "Port", Type: Select, Kind: "port", Required: true, Hint: portHint}},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("floating ip set", o.Str("floating_ip_address")).opt("--port", n("port", v["port"]))
		}),
		Submit: func(v Values) (Request, error) { return floatingUpdate(o, v["port"]), nil },
	}
}

func secgroupForm() *Form {
	return &Form{
		Title:  "New security group",
		Fields: []Field{{Key: "name", Label: "Name", Required: true}, {Key: "description", Label: "Description"}, ownerField},
		CLI:    secgroupCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "description": v["description"]}
			set(b, v, "project_id", "project")
			return post("network", "/security-groups", "security_group", b), nil
		},
	}
}

func secruleForm() *Form {
	hasPorts := func(v Values) bool { return v["protocol"] == "tcp" || v["protocol"] == "udp" }
	return &Form{
		Title: "New security rule",
		Fields: []Field{
			{Key: "group", Label: "Security group", Type: Select, Kind: "secgroup", Required: true},
			{Key: "direction", Label: "Direction", Type: Select, Options: []string{"ingress", "egress"}, Default: "ingress", Required: true},
			{Key: "ethertype", Label: "Ethertype", Type: Select, Options: []string{"IPv4", "IPv6"}, Default: "IPv4", Required: true},
			{Key: "protocol", Label: "Protocol", Type: Select, Options: []string{"any", "tcp", "udp", "icmp"}, Default: "tcp", Required: true},
			{Key: "ports", Label: "Ports", Visible: hasPorts, Help: "22 or 8000-8080. Empty: all of them.",
				Validate: func(s string) error { _, _, err := portRange(s); return err }},
			{Key: "remote", Label: "Remote CIDR", Validate: isCIDR, Visible: func(v Values) bool { return v["remotegroup"] == "" },
				Help: "Empty: any address."},
			{Key: "remotegroup", Label: "Remote group", Type: Select, Kind: "secgroup", Help: "Instead of a CIDR."},
			{Key: "description", Label: "Description"},
		},
		CLI: secruleCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"security_group_id": v["group"], "direction": v["direction"], "ethertype": v["ethertype"]}
			if v["protocol"] != "any" {
				b["protocol"] = v["protocol"]
			}
			if v["ports"] != "" {
				lo, hi, err := portRange(v["ports"])
				if err != nil {
					return Request{}, err
				}
				b["port_range_min"], b["port_range_max"] = lo, hi
			}
			set(b, v, "remote_ip_prefix", "remote", "remote_group_id", "remotegroup", "description", "description")
			return post("network", "/security-group-rules", "security_group_rule", b), nil
		},
	}
}

func portRange(s string) (lo, hi int, err error) {
	a, b, ok := strings.Cut(s, "-")
	if !ok {
		b = a
	}
	v := Values{"a": strings.TrimSpace(a), "b": strings.TrimSpace(b)}
	check := intBetween(1, 65535)
	if check(v["a"]) != nil || check(v["b"]) != nil || v.Int("a") > v.Int("b") {
		return 0, 0, fmt.Errorf("expected a port or a range like 8000-8080")
	}
	return v.Int("a"), v.Int("b"), nil
}

func agentSet(up bool) func(Object) Request {
	return func(o Object) Request {
		return Request{Method: "PUT", Service: "network", Path: "/agents/" + o.Str("id"), Body: body{"agent": body{"admin_state_up": up}}}
	}
}

func portForwardingForm(p Object) *Form {
	port := intBetween(1, 65535)
	return &Form{
		Title: "New port forwarding on " + p.Str("floating_ip_address"),
		Fields: []Field{
			{Key: "external", Label: "External port", Required: true, Validate: port},
			{Key: "protocol", Label: "Protocol", Type: Select, Options: []string{"tcp", "udp"}, Default: "tcp", Required: true},
			{Key: "port", Label: "Port", Type: Select, Kind: "port", Required: true, Hint: portHint},
			{Key: "ip", Label: "Internal IP", Required: true, Validate: isIP, Help: "One of the addresses of the port."},
			{Key: "internal", Label: "Internal port", Required: true, Validate: port},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("floating ip port forwarding create", p.Str("floating_ip_address")).opt("--port", n("port", v["port"]),
				"--internal-ip-address", v["ip"], "--internal-protocol-port", v["internal"], "--external-protocol-port", v["external"], "--protocol", v["protocol"])
		}),
		Submit: func(v Values) (Request, error) {
			return post("network", "/floatingips/"+p.Str("id")+"/port_forwardings", "port_forwarding", body{"internal_port_id": v["port"],
				"internal_ip_address": v["ip"], "internal_port": v.Int("internal"), "external_port": v.Int("external"), "protocol": v["protocol"]}), nil
		},
	}
}

func trunkForm() *Form {
	return &Form{
		Title: "New trunk",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "port", Label: "Parent port", Type: Select, Kind: "port", Required: true, Hint: portHint},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("network trunk create", v["name"]).opt("--parent-port", n("port", v["port"]))
		}),
		Submit: func(v Values) (Request, error) {
			return post("network", "/trunks", "trunk", body{"name": v["name"], "port_id": v["port"]}), nil
		},
	}
}

func subnetPoolForm() *Form {
	return &Form{
		Title: "New subnet pool",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "prefixes", Label: "Prefixes", Required: true, Validate: each(isCIDR), Help: "Comma-separated CIDRs."},
			{Key: "length", Label: "Default length", Validate: intBetween(1, 128), Help: "Prefix length of the subnets, when not given."},
			{Key: "scope", Label: "Address scope", Type: Select, Kind: "addressscope"},
			{Key: "shared", Label: "Shared", Type: Bool, Admin: true},
			ownerField,
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			c := command("subnet pool create", v["name"])
			for _, p := range v.List("prefixes") {
				c.opt("--pool-prefix", p)
			}
			return c.opt("--default-prefix-length", v["length"], "--address-scope", n("addressscope", v["scope"])).
				flag("--share", v.Bool("shared")).opt("--project", n("project", v["project"]))
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "prefixes": v.List("prefixes")}
			if v["length"] != "" {
				b["default_prefixlen"] = v.Int("length")
			}
			if v.Bool("shared") {
				b["shared"] = true
			}
			set(b, v, "address_scope_id", "scope", "project_id", "project")
			return post("network", "/subnetpools", "subnetpool", b), nil
		},
	}
}

func addressScopeForm() *Form {
	return &Form{
		Title: "New address scope",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "version", Label: "IP version", Type: Select, Options: []string{"4", "6"}, Default: "4", Required: true},
			{Key: "shared", Label: "Shared", Type: Bool, Admin: true},
		},
		CLI: oneCommand(func(v Values, _ Namer) *Command {
			return command("address scope create", v["name"]).opt("--ip-version", v["version"]).flag("--share", v.Bool("shared"))
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "ip_version": v.Int("version")}
			if v.Bool("shared") {
				b["shared"] = true
			}
			return post("network", "/address-scopes", "address_scope", b), nil
		},
	}
}

func addressGroupForm() *Form {
	return &Form{
		Title: "New address group",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "addresses", Label: "Addresses", Required: true, Validate: each(isCIDR), Help: "Comma-separated CIDRs."},
		},
		CLI: oneCommand(func(v Values, _ Namer) *Command {
			c := command("address group create", v["name"])
			for _, a := range v.List("addresses") {
				c.opt("--address", a)
			}
			return c
		}),
		Submit: func(v Values) (Request, error) {
			return post("network", "/address-groups", "address_group", body{"name": v["name"], "addresses": v.List("addresses")}), nil
		},
	}
}

func qosForm() *Form {
	return &Form{
		Title:  "New QoS policy",
		Fields: []Field{{Key: "name", Label: "Name", Required: true}, {Key: "shared", Label: "Shared", Type: Bool}},
		CLI: oneCommand(func(v Values, _ Namer) *Command {
			return command("network qos policy create", v["name"]).flag("--share", v.Bool("shared"))
		}),
		Submit: func(v Values) (Request, error) {
			return post("network", "/qos/policies", "policy", body{"name": v["name"], "shared": v.Bool("shared")}), nil
		},
	}
}

func qosLimitForm(o Object) *Form {
	return &Form{
		Title: "Bandwidth limit of " + o.Str("name"),
		Fields: []Field{
			{Key: "kbps", Label: "Limit (kbps)", Required: true, Validate: intBetween(1, 1<<31-1)},
			{Key: "direction", Label: "Direction", Type: Select, Options: []string{"egress", "ingress"}, Default: "egress", Required: true},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("network qos rule create", n("qos", o.Str("id"))).opt("--type", "bandwidth-limit", "--max-kbps", v["kbps"]).
				flag("--"+v["direction"], true)
		}),
		Submit: func(v Values) (Request, error) {
			return post("network", "/qos/policies/"+o.Str("id")+"/bandwidth_limit_rules", "bandwidth_limit_rule",
				body{"max_kbps": v.Int("kbps"), "direction": v["direction"]}), nil
		},
	}
}

func rbacForm() *Form {
	return &Form{
		Title: "Share a network",
		Fields: []Field{
			{Key: "network", Label: "Network", Type: Select, Kind: "network", Required: true},
			{Key: "action", Label: "Action", Type: Select, Options: []string{"access_as_shared", "access_as_external"}, Default: "access_as_shared", Required: true},
			{Key: "target", Label: "Target project ID", Required: true, Help: "* for every project (admin)."},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			c := command("network rbac create", n("network", v["network"])).opt("--type", "network", "--action", v["action"])
			if v["target"] == "*" {
				return c.flag("--target-all-projects", true)
			}
			return c.opt("--target-project", v["target"])
		}),
		Submit: func(v Values) (Request, error) {
			return post("network", "/rbac-policies", "rbac_policy", body{"object_type": "network", "object_id": v["network"],
				"action": v["action"], "target_tenant": v["target"]}), nil
		},
	}
}

var alive = Column{Title: "ALIVE", Status: true, Value: func(o Object, _ Resolver) string {
	if o.Str("alive") == "true" {
		return "alive"
	}
	return "dead"
}}

// agentAddForm schedules a router or a network on an agent.
func agentAddForm(agent, kind string) func(Object) *Form {
	return func(p Object) *Form {
		return single("Add a "+kind+" to the agent of "+p.Str("host"), []Field{pick("target", strings.ToUpper(kind[:1])+kind[1:], kind)},
			func(v Values, n Namer) *Command {
				return command("network agent add "+kind, p.Str("id"), n(kind, v["target"])).flag("--"+agent, true)
			},
			func(v Values) Request {
				return flat("network", "/agents/"+p.Str("id")+"/"+agent+"-"+kind+"s", body{kind + "_id": v["target"]})
			})
	}
}

func networkFlagsForm(o Object) *Form {
	external := choose("external", "External", "true", "false")
	external.Default = o.Str("router:external")
	shared := choose("shared", "Shared", "true", "false")
	shared.Default = o.Str("shared")
	return single("External / shared: "+o.Str("name"), []Field{external, shared},
		func(v Values, n Namer) *Command {
			return command("network set", n("network", o.Str("id"))).
				flag("--external", v.Bool("external")).flag("--internal", !v.Bool("external")).
				flag("--share", v.Bool("shared")).flag("--no-share", !v.Bool("shared"))
		},
		func(v Values) Request {
			return Request{Method: "PUT", Service: "network", Path: "/networks/" + o.Str("id"),
				Body: body{"network": body{"router:external": v.Bool("external"), "shared": v.Bool("shared")}}}
		})
}

func portHostForm(o Object) *Form {
	host := pick("host", "Host", "computehost")
	host.Hint = computeHostHint
	return single("Bind port "+ByName("port").NameOf(o)+" to a host", []Field{host},
		func(v Values, n Namer) *Command {
			return command("port set", n("port", o.Str("id"))).opt("--host", v["host"])
		},
		func(v Values) Request {
			return Request{Method: "PUT", Service: "network", Path: "/ports/" + o.Str("id"), Body: body{"port": body{"binding:host_id": v["host"]}}}
		})
}
