package resource

import "strings"

func lbStatus() Column { return healthy("PROVISIONING", "provisioning_status") }
func lbHealth() Column { return healthy("OPERATING", "operating_status") }

func loadBalancerKinds() []*Kind {
	const svc, group = "load-balancer", "Load balancing"
	return []*Kind{
		{
			Name: "loadbalancer", Title: "Load balancers", Aliases: []string{"lb", "lbs"}, Group: group,
			Service: svc, Path: "/lbaas/loadbalancers", ListKey: "loadbalancers",
			Columns: []Column{
				nameOf("loadbalancer"), lbStatus(), lbHealth(), attr("VIP", "vip_address"), ref("NETWORK", "vip_network_id", "network"),
				attr("PROVIDER", "provider"), age("created_at"),
			},
			Links: []Link{
				{Label: "Listeners", Kind: "listener", Match: lists("loadbalancers"), Prefill: prefill("loadbalancer", "id")},
				{Label: "Pools", Kind: "pool", Match: lists("loadbalancers"), Prefill: prefill("loadbalancer", "id")},
				{Label: "VIP port", Kind: "port", Match: sameID("vip_port_id", "id")},
				{Label: "Floating IPs", Kind: "floatingip", Match: sameID("vip_port_id", "port_id"), Prefill: prefill("port", "vip_port_id")},
				{Label: "Amphorae", Kind: "amphora", Match: sameID("id", "loadbalancer_id")},
			},
			Open: "Listeners",
			Actions: []Action{
				{Key: "D", Label: "delete with its listeners and pools", Confirm: true, Danger: true,
					Request: func(o Object) Request {
						return Request{Method: "DELETE", Service: svc, Path: "/lbaas/loadbalancers/" + o.Str("id") + "?cascade=true"}
					}},
				{Key: "F", Label: "failover", Admin: true, Confirm: true, Danger: true,
					Request: func(o Object) Request {
						return Request{Method: "PUT", Service: svc, Path: "/lbaas/loadbalancers/" + o.Str("id") + "/failover"}
					}},
			},
			Create: loadBalancerForm, CreateKey: "loadbalancer", Deletable: true, Touches: []string{"listener", "pool", "port"},
		},
		{
			Name: "listener", Title: "Listeners", Aliases: []string{"lis"}, Group: group,
			Service: svc, Path: "/lbaas/listeners", ListKey: "listeners",
			Columns: []Column{
				nameOf("listener"), lbStatus(), lbHealth(), attr("PROTOCOL", "protocol"), attr("PORT", "protocol_port"),
				ref("DEFAULT POOL", "default_pool_id", "pool"),
			},
			Links: []Link{
				{Label: "Pools", Kind: "pool", Match: lists("listeners"), Prefill: prefill("listener", "id")},
				{Label: "L7 policies", Kind: "l7policy", Match: sameID("id", "listener_id"), Prefill: prefill("listener", "id")},
				{Label: "Load balancer", Kind: "loadbalancer", Match: listed("loadbalancers", "id")},
			},
			Open:   "Pools",
			Create: listenerForm, CreateKey: "listener", Deletable: true, Touches: []string{"loadbalancer", "pool"},
		},
		{
			Name: "pool", Title: "Pools", Group: group,
			Service: svc, Path: "/lbaas/pools", ListKey: "pools",
			Columns: []Column{
				nameOf("pool"), lbStatus(), lbHealth(), attr("PROTOCOL", "protocol"), attr("ALGORITHM", "lb_algorithm"),
				{Title: "MEMBERS", Value: func(o Object, _ Resolver) string { return Text(len(o.List("members"))) }},
			},
			Links: []Link{
				{Label: "Members", Kind: "member"},
				{Label: "Health monitor", Kind: "healthmonitor", Match: sameID("healthmonitor_id", "id"), Prefill: prefill("pool", "id")},
				{Label: "Listeners", Kind: "listener", Match: listed("listeners", "id")},
				{Label: "Load balancer", Kind: "loadbalancer", Match: listed("loadbalancers", "id")},
			},
			Open:   "Members",
			Create: poolForm, CreateKey: "pool", Deletable: true, Touches: []string{"loadbalancer", "listener"},
		},
		{
			Name: "member", Title: "Members", Group: group,
			Service: svc, ListKey: "members",
			PathOf: func(p Object) string { return "/lbaas/pools/" + p.Str("id") + "/members" },
			Columns: []Column{
				nameOf("member"), lbStatus(), lbHealth(), attr("ADDRESS", "address"), attr("PORT", "protocol_port"),
				attr("WEIGHT", "weight"), yesNo("BACKUP", "backup"),
			},
			CreateIn: memberForm, CreateKey: "member", Deletable: true, Touches: []string{"pool", "loadbalancer"},
		},
		{
			Name: "healthmonitor", Title: "Health monitors", Aliases: []string{"hm"}, Group: group,
			Service: svc, Path: "/lbaas/healthmonitors", ListKey: "healthmonitors",
			Columns: []Column{
				nameOf("healthmonitor"), lbStatus(), lbHealth(), attr("TYPE", "type"), attr("DELAY", "delay"), attr("TIMEOUT", "timeout"),
				attr("RETRIES", "max_retries"), attr("URL", "url_path"),
			},
			Links:  []Link{{Label: "Pool", Kind: "pool", Match: listed("pools", "id")}},
			Create: healthMonitorForm, CreateKey: "healthmonitor", Deletable: true, Touches: []string{"pool", "loadbalancer"},
		},
		{
			Name: "l7policy", Title: "L7 policies", Aliases: []string{"l7"}, Group: group,
			Service: svc, Path: "/lbaas/l7policies", ListKey: "l7policies",
			Columns: []Column{
				nameOf("l7policy"), lbStatus(), lbHealth(), ref("LISTENER", "listener_id", "listener"), attr("ACTION", "action"),
				attr("POSITION", "position"), ref("POOL", "redirect_pool_id", "pool"), attr("URL", "redirect_url"),
			},
			Links: []Link{
				{Label: "Rules", Kind: "l7rule"},
				{Label: "Listener", Kind: "listener", Match: sameID("listener_id", "id")},
			},
			Open:   "Rules",
			Create: l7PolicyForm, CreateKey: "l7policy", Deletable: true, Touches: []string{"listener", "loadbalancer"},
		},
		{
			Name: "l7rule", Title: "L7 rules", Group: group,
			Service: svc, ListKey: "rules",
			PathOf: func(p Object) string { return "/lbaas/l7policies/" + p.Str("id") + "/rules" },
			Columns: []Column{
				attr("TYPE", "type"), lbStatus(), attr("COMPARE", "compare_type"), attr("KEY", "key"), attr("VALUE", "value"), yesNo("INVERT", "invert"),
			},
			CreateIn: l7RuleForm, CreateKey: "rule", Deletable: true, Touches: []string{"l7policy"},
		},
		{
			Name: "amphora", Title: "Amphorae", Aliases: []string{"amp"}, Group: group, Admin: true,
			Service: svc, Path: "/octavia/amphorae", ListKey: "amphorae", NameKey: "id",
			Columns: []Column{
				nameOf("amphora"), status("status"), ref("LOAD BALANCER", "loadbalancer_id", "loadbalancer"), attr("ROLE", "role"),
				attr("MANAGEMENT IP", "lb_network_ip"), attr("HA IP", "ha_ip"), attr("ZONE", "cached_zone"),
			},
			Links: []Link{
				{Label: "Load balancer", Kind: "loadbalancer", Match: sameID("loadbalancer_id", "id")},
				{Label: "Server", Kind: "server", Match: sameID("compute_id", "id")},
			},
			Actions: []Action{{Key: "F", Label: "failover", Confirm: true, Danger: true, Request: func(o Object) Request {
				return Request{Method: "PUT", Service: svc, Path: "/octavia/amphorae/" + o.Str("id") + "/failover"}
			}}},
		},
	}
}

func loadBalancerForm() *Form {
	return &Form{
		Title: "New load balancer",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "subnet", Label: "VIP subnet", Type: Select, Kind: "subnet", Required: true, Hint: cidrHint},
			{Key: "address", Label: "VIP address", Validate: isIP, Help: "Empty: allocated in the subnet."},
			{Key: "provider", Label: "Provider", Help: "Empty: the default of the cloud."},
			{Key: "flavor", Label: "Flavor ID", Help: "Empty: the default flavor."},
			ownerField,
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("loadbalancer create").opt("--name", v["name"], "--vip-subnet-id", n("subnet", v["subnet"]), "--vip-address", v["address"],
				"--provider", v["provider"], "--flavor", v["flavor"], "--project", n("project", v["project"]))
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "vip_subnet_id": v["subnet"]}
			set(b, v, "vip_address", "address", "provider", "provider", "flavor_id", "flavor", "project_id", "project")
			return post("load-balancer", "/lbaas/loadbalancers", "loadbalancer", b), nil
		},
	}
}

func listenerForm() *Form {
	return &Form{
		Title: "New listener",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "loadbalancer", Label: "Load balancer", Type: Select, Kind: "loadbalancer", Required: true},
			{Key: "protocol", Label: "Protocol", Type: Select, Default: "HTTP", Required: true,
				Options: []string{"HTTP", "HTTPS", "TCP", "UDP", "SCTP", "TERMINATED_HTTPS"}},
			{Key: "port", Label: "Port", Required: true, Default: "80", Validate: intBetween(1, 65535)},
			{Key: "tls", Label: "TLS container ref", Required: true, Visible: when("protocol", "TERMINATED_HTTPS"),
				Help: "URL of the Barbican secret or container with the certificate."},
			{Key: "pool", Label: "Default pool", Type: Select, Kind: "pool"},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("loadbalancer listener create", n("loadbalancer", v["loadbalancer"])).opt("--name", v["name"], "--protocol", v["protocol"],
				"--protocol-port", v["port"], "--default-tls-container-ref", v["tls"], "--default-pool", n("pool", v["pool"]))
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "loadbalancer_id": v["loadbalancer"], "protocol": v["protocol"], "protocol_port": v.Int("port")}
			set(b, v, "default_pool_id", "pool", "default_tls_container_ref", "tls")
			return post("load-balancer", "/lbaas/listeners", "listener", b), nil
		},
	}
}

func poolForm() *Form {
	return &Form{
		Title: "New pool",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "listener", Label: "Listener", Type: Select, Kind: "listener", Help: "Makes it the default pool of this listener."},
			{Key: "loadbalancer", Label: "Load balancer", Type: Select, Kind: "loadbalancer", Required: true,
				Visible: func(v Values) bool { return v["listener"] == "" }},
			{Key: "protocol", Label: "Protocol", Type: Select, Default: "HTTP", Required: true,
				Options: []string{"HTTP", "HTTPS", "PROXY", "PROXYV2", "TCP", "UDP", "SCTP"}},
			{Key: "algorithm", Label: "Algorithm", Type: Select, Default: "ROUND_ROBIN", Required: true,
				Options: []string{"ROUND_ROBIN", "LEAST_CONNECTIONS", "SOURCE_IP", "SOURCE_IP_PORT"}},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("loadbalancer pool create").opt("--name", v["name"], "--listener", n("listener", v["listener"]),
				"--loadbalancer", n("loadbalancer", v["loadbalancer"]), "--protocol", v["protocol"], "--lb-algorithm", v["algorithm"])
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "protocol": v["protocol"], "lb_algorithm": v["algorithm"]}
			set(b, v, "listener_id", "listener", "loadbalancer_id", "loadbalancer")
			return post("load-balancer", "/lbaas/pools", "pool", b), nil
		},
	}
}

func memberForm(p Object) *Form {
	return &Form{
		Title: "New member of pool " + p.Str("name"),
		Fields: []Field{
			{Key: "name", Label: "Name"},
			{Key: "address", Label: "Address", Required: true, Validate: isIP},
			{Key: "port", Label: "Port", Required: true, Default: "80", Validate: intBetween(1, 65535)},
			{Key: "subnet", Label: "Subnet", Type: Select, Kind: "subnet", Hint: cidrHint, Help: "Empty: the VIP subnet."},
			{Key: "weight", Label: "Weight", Default: "1", Required: true, Validate: intBetween(0, 256)},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("loadbalancer member create", n("pool", p.Str("id"))).opt("--name", v["name"], "--address", v["address"],
				"--protocol-port", v["port"], "--subnet-id", n("subnet", v["subnet"]), "--weight", v["weight"])
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"address": v["address"], "protocol_port": v.Int("port"), "weight": v.Int("weight")}
			set(b, v, "name", "name", "subnet_id", "subnet")
			return post("load-balancer", "/lbaas/pools/"+p.Str("id")+"/members", "member", b), nil
		},
	}
}

func healthMonitorForm() *Form {
	http := func(v Values) bool { return strings.HasPrefix(v["type"], "HTTP") }
	seconds := intBetween(1, 1<<20)
	return &Form{
		Title: "New health monitor",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "pool", Label: "Pool", Type: Select, Kind: "pool", Required: true},
			{Key: "type", Label: "Type", Type: Select, Default: "HTTP", Required: true,
				Options: []string{"HTTP", "HTTPS", "PING", "TCP", "TLS-HELLO", "UDP-CONNECT", "SCTP"}},
			{Key: "delay", Label: "Delay (s)", Default: "5", Required: true, Validate: seconds},
			{Key: "timeout", Label: "Timeout (s)", Default: "3", Required: true, Validate: seconds, Help: "Must be lower than the delay."},
			{Key: "retries", Label: "Retries", Default: "3", Required: true, Validate: intBetween(1, 10)},
			{Key: "url", Label: "URL path", Default: "/", Visible: http},
			{Key: "codes", Label: "Expected codes", Default: "200", Visible: http, Help: "200, 200,202 or 200-204."},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("loadbalancer healthmonitor create", n("pool", v["pool"])).opt("--name", v["name"], "--type", v["type"], "--delay", v["delay"],
				"--timeout", v["timeout"], "--max-retries", v["retries"], "--url-path", v["url"], "--expected-codes", v["codes"])
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "pool_id": v["pool"], "type": v["type"], "delay": v.Int("delay"), "timeout": v.Int("timeout"),
				"max_retries": v.Int("retries")}
			set(b, v, "url_path", "url", "expected_codes", "codes")
			return post("load-balancer", "/lbaas/healthmonitors", "healthmonitor", b), nil
		},
	}
}

func l7PolicyForm() *Form {
	return &Form{
		Title: "New L7 policy",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "listener", Label: "Listener", Type: Select, Kind: "listener", Required: true},
			{Key: "action", Label: "Action", Type: Select, Default: "REDIRECT_TO_POOL", Required: true,
				Options: []string{"REDIRECT_TO_POOL", "REDIRECT_TO_URL", "REJECT"}},
			{Key: "pool", Label: "Pool", Type: Select, Kind: "pool", Required: true, Visible: when("action", "REDIRECT_TO_POOL")},
			{Key: "url", Label: "URL", Required: true, Visible: when("action", "REDIRECT_TO_URL")},
			{Key: "position", Label: "Position", Validate: intBetween(1, 1<<30), Help: "Empty: last."},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("loadbalancer l7policy create", n("listener", v["listener"])).opt("--name", v["name"], "--action", v["action"],
				"--redirect-pool", n("pool", v["pool"]), "--redirect-url", v["url"], "--position", v["position"])
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "listener_id": v["listener"], "action": v["action"]}
			set(b, v, "redirect_pool_id", "pool", "redirect_url", "url")
			if v["position"] != "" {
				b["position"] = v.Int("position")
			}
			return post("load-balancer", "/lbaas/l7policies", "l7policy", b), nil
		},
	}
}

func l7RuleForm(p Object) *Form {
	return &Form{
		Title: "New rule of L7 policy " + p.Str("name"),
		Fields: []Field{
			{Key: "type", Label: "Type", Type: Select, Default: "PATH", Required: true,
				Options: []string{"PATH", "HOST_NAME", "HEADER", "COOKIE", "FILE_TYPE"}},
			{Key: "compare", Label: "Compare", Type: Select, Default: "STARTS_WITH", Required: true,
				Options: []string{"STARTS_WITH", "ENDS_WITH", "CONTAINS", "EQUAL_TO", "REGEX"}},
			{Key: "key", Label: "Key", Required: true, Help: "Name of the header or cookie.",
				Visible: func(v Values) bool { return v["type"] == "HEADER" || v["type"] == "COOKIE" }},
			{Key: "value", Label: "Value", Required: true},
			{Key: "invert", Label: "Invert", Type: Bool},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("loadbalancer l7rule create", n("l7policy", p.Str("id"))).opt("--type", v["type"], "--compare-type", v["compare"],
				"--key", v["key"], "--value", v["value"]).flag("--invert", v.Bool("invert"))
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"type": v["type"], "compare_type": v["compare"], "value": v["value"], "invert": v.Bool("invert")}
			set(b, v, "key", "key")
			return post("load-balancer", "/lbaas/l7policies/"+p.Str("id")+"/rules", "rule", b), nil
		},
	}
}
