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
			},
			Create: networkForm, CreateKey: "network", Deletable: true, Touches: []string{"subnet"},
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
			Create: portForm, CreateKey: "port", Deletable: true, Touches: []string{"server"},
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
			Links: []Link{{Label: "Ports", Kind: "port", Match: sameID("id", "device_id")}},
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
			Links: []Link{{Label: "Port", Kind: "port", Match: sameID("port_id", "id")}},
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
		Fields: append([]Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "network", Label: "Network", Type: Select, Kind: "network", Required: true},
		}, subnetFields(true, nil)...),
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
			{Key: "groups", Label: "Security groups", Type: Multi, Kind: "secgroup", Help: "Empty: the project's default group."},
		},
		CLI: portCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"network_id": v["network"]}
			set(b, v, "name", "name")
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
		},
		CLI: routerCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"]}
			if v["gateway"] != "" {
				b["external_gateway_info"] = body{"network_id": v["gateway"]}
			}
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
			{Key: "description", Label: "Description"},
		},
		CLI: floatingCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"floating_network_id": v["network"]}
			set(b, v, "port_id", "port", "description", "description")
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
		Fields: []Field{{Key: "name", Label: "Name", Required: true}, {Key: "description", Label: "Description"}},
		CLI:    secgroupCLI,
		Submit: func(v Values) (Request, error) {
			return post("network", "/security-groups", "security_group", body{"name": v["name"], "description": v["description"]}), nil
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
