package fakecloud

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/AntoninRuan/os_tui/internal/cloud"
	"github.com/AntoninRuan/os_tui/internal/resource"
)

// catalog returns the services, as type and path of the versioned endpoint.
func catalog() [][2]string {
	seen := map[string]bool{}
	var out [][2]string
	for _, k := range resource.Kinds {
		t := cloud.CatalogType(k.Service)
		if seen[t] {
			continue
		}
		seen[t] = true
		version := "/v1"
		switch k.Service {
		case "compute":
			version = "/v2.1"
		case "network", "load-balancer":
			version = "/v2.0"
		case "image", "dns", "workflow", "share":
			version = "/v2"
		case "volume", "identity":
			version = "/v3"
		}
		out = append(out, [2]string{t, version})
	}
	return out
}

// generic serves the kinds without a specific behaviour from their
// declaration: list, create, delete, and an empty answer to the rest.
func (s *Server) generic(w http.ResponseWriter, r *http.Request, svc, path string, in m) {
	if path == "/" {
		path = ""
	}
	path = strings.TrimSuffix(path, "/detail")
	k := kindOf(svc, path)
	key := svc + path
	switch {
	case r.Method == "GET" && k != nil:
		l := s.items[key]
		if l == nil {
			l = []m{}
		}
		if k.ListKey == "" {
			reply(w, 200, l)
			return
		}
		reply(w, 200, m{k.ListKey: l})
	case r.Method == "GET" && strings.HasPrefix(path, "/os-quota-sets/"):
		reply(w, 200, m{"quota_set": m{"id": "demo", "instances": m{"in_use": 6, "limit": 20}, "cores": m{"in_use": 14, "limit": 40}}})
	case r.Method == "GET":
		fail(w, 404, "The resource could not be found.")
	case r.Method == "POST" && k != nil:
		o, _ := in[k.CreateKey].(m)
		if k.CreateKey == "." {
			o = in
		}
		if o == nil {
			fail(w, 400, "Invalid request body.")
			return
		}
		now := time.Now().UTC().Format(time.RFC3339)
		defaults(o, m{"id": newID(), "created_at": now, "status": "ACTIVE", "provisioning_status": "ACTIVE", "operating_status": "ONLINE"})
		switch k.Name {
		case "stack":
			defaults(o, m{"stack_status": "CREATE_COMPLETE", "creation_time": now})
		case "appcred":
			o["secret"] = "demo-secret"
		case "transfer":
			o["auth_key"] = "demo-key"
		case "recordset":
			key, o["zone_id"] = svc+"/recordsets", strings.Split(path, "/")[2]
		}
		s.items[key] = append(s.items[key], o)
		if k.CreateKey == "." {
			reply(w, 201, o)
			return
		}
		reply(w, 201, m{k.CreateKey: o})
	case r.Method == "DELETE":
		id, _ := url.PathUnescape(path[strings.LastIndex(path, "/")+1:])
		found := false
		for c, l := range s.items {
			if strings.HasPrefix(c, svc) {
				s.items[c] = slices.DeleteFunc(l, func(o m) bool {
					hit := o["id"] == id || o["uuid"] == id || o["id"] == nil && o["name"] == id
					found = found || hit
					return hit
				})
			}
		}
		if !found {
			fail(w, 404, "%s could not be found.", id)
			return
		}
		reply(w, 204, nil)
	case r.Method == "PUT" && svc == "object-store":
		name, _ := url.PathUnescape(strings.TrimPrefix(path, "/"))
		s.items[svc] = append(s.items[svc], m{"name": name, "count": 0, "bytes": 0})
		reply(w, 201, nil)
	default:
		reply(w, 202, nil)
	}
}

// kindOf finds the kind listed at a path, "*" standing for any parent.
func kindOf(svc, path string) *resource.Kind {
	any_ := resource.Object{"id": "*", "name": "*", "stack_name": "*"}
	for _, k := range resource.Kinds {
		if cloud.CatalogType(k.Service) != svc {
			continue
		}
		pattern := strings.ReplaceAll(k.Path, "{user}", "demo")
		if k.PathOf != nil {
			pattern, _ = url.PathUnescape(k.PathOf(any_))
		}
		if matchPath(pattern, path) {
			return k
		}
		if k.Name == "recordset" && matchPath("/zones/*/recordsets", path) {
			return k
		}
	}
	return nil
}

func matchPath(pattern, path string) bool {
	a, b := strings.Split(pattern, "/"), strings.Split(path, "/")
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] && a[i] != "*" {
			return false
		}
	}
	return true
}

func (s *Server) seedGeneric() {
	now := time.Now().Add(-50 * time.Hour).UTC().Format(time.RFC3339)
	for i, o := range s.items["servers"] {
		placeOn(o, []string{"cmp-1", "cmp-1", "cmp-2"}[i%3])
	}
	id := func(coll string, i int) any { return s.items[coll][i]["id"] }
	lb, listener, pool := newID(), newID(), newID()
	ok := m{"provisioning_status": "ACTIVE", "operating_status": "ONLINE", "created_at": now}
	with := func(o m) m { defaults(o, ok); return o }
	project := func(id, name string) m { return m{"id": id, "name": name, "domain_id": "default", "enabled": true} }
	for path, l := range map[string][]m{
		"compute/os-services": {
			{"id": newID(), "host": "cmp-1", "binary": "nova-compute", "zone": "az-a", "status": "enabled", "state": "up", "updated_at": now},
			{"id": newID(), "host": "cmp-2", "binary": "nova-compute", "zone": "az-b", "status": "disabled", "state": "down",
				"disabled_reason": "disk swap", "updated_at": now},
		},
		"compute/os-hypervisors": {
			{"id": newID(), "hypervisor_hostname": "cmp-1.demo", "state": "up", "status": "enabled", "hypervisor_type": "QEMU", "host_ip": "10.1.0.1"},
			{"id": newID(), "hypervisor_hostname": "cmp-2.demo", "state": "down", "status": "disabled", "hypervisor_type": "QEMU", "host_ip": "10.1.0.2"},
		},
		"compute/os-aggregates":    {{"id": 1, "name": "general", "availability_zone": "az-a", "hosts": []any{"cmp-1", "cmp-2"}, "metadata": m{"ssd": "true"}}},
		"compute/os-server-groups": {{"id": newID(), "name": "web", "policy": "anti-affinity", "members": []any{id("servers", 0), id("servers", 1)}}},
		"volumev3/scheduler-stats/get_pools": {
			{"name": "ceph@ssd#ssd", "capabilities": m{"volume_backend_name": "ssd", "total_capacity_gb": 9000, "free_capacity_gb": 4200}},
			{"name": "ceph@hdd#hdd", "capabilities": m{"volume_backend_name": "hdd", "total_capacity_gb": 50000, "free_capacity_gb": 31000}},
		},
		"network/agents": {
			{"id": newID(), "host": "net-1", "agent_type": "L3 agent", "alive": true, "admin_state_up": true, "binary": "neutron-l3-agent"},
			{"id": newID(), "host": "net-2", "agent_type": "DHCP agent", "alive": false, "admin_state_up": true, "binary": "neutron-dhcp-agent"},
		},
		"load-balancer/lbaas/loadbalancers": {with(m{"id": lb, "name": "front", "vip_address": "10.0.10.50", "vip_network_id": id("networks", 1), "provider": "amphora"})},
		"load-balancer/lbaas/listeners": {with(m{"id": listener, "name": "http", "protocol": "HTTP", "protocol_port": 80, "default_pool_id": pool,
			"loadbalancers": []any{m{"id": lb}}})},
		"load-balancer/lbaas/pools": {with(m{"id": pool, "name": "web", "protocol": "HTTP", "lb_algorithm": "ROUND_ROBIN", "operating_status": "DEGRADED",
			"loadbalancers": []any{m{"id": lb}}, "listeners": []any{m{"id": listener}}, "members": []any{m{"id": "1"}, m{"id": "2"}}})},
		"load-balancer/lbaas/pools/" + pool + "/members": {
			with(m{"id": newID(), "name": "web-1", "address": "10.0.10.11", "protocol_port": 80, "weight": 1}),
			with(m{"id": newID(), "name": "web-3", "address": "10.0.10.13", "protocol_port": 80, "weight": 1, "operating_status": "ERROR"}),
		},
		"identity/domains":  {{"id": "default", "name": "Default", "enabled": true}},
		"identity/projects": {project("demo", "demo"), project("p-ops", "ops")},
		"identity/users":    {{"id": "demo", "name": "demo", "domain_id": "default", "enabled": true}},
		"identity/roles":    {{"id": "r-admin", "name": "admin"}, {"id": "r-member", "name": "member"}},
		"identity/role_assignments": {{"role": m{"id": "r-admin", "name": "admin"}, "user": m{"id": "demo", "name": "demo"},
			"scope": m{"project": m{"id": "demo", "name": "demo"}}}},
		"dns/zones": {{"id": "z1", "name": "example.com.", "status": "ACTIVE", "type": "PRIMARY", "ttl": 3600, "email": "admin@example.com"}},
		"dns/recordsets": {{"id": newID(), "zone_id": "z1", "zone_name": "example.com.", "name": "www.example.com.", "status": "ACTIVE", "type": "A",
			"records": []any{"203.0.113.10"}, "ttl": 300}},
		"object-store":                                {{"name": "logs", "count": 2, "bytes": 5 << 20, "last_modified": now}},
		"object-store/logs":                           {{"name": "2026/12/app.log", "bytes": 4 << 20, "content_type": "text/plain", "last_modified": now}, {"name": "old.log", "bytes": 1 << 20}},
		"orchestration/stacks":                        {{"id": "st1", "stack_name": "platform", "stack_status": "CREATE_COMPLETE", "creation_time": now}},
		"orchestration/stacks/platform/st1/resources": {{"resource_name": "net", "resource_type": "OS::Neutron::Net", "resource_status": "CREATE_COMPLETE"}},
		"key-manager/secrets":                         {{"secret_ref": "http://demo/v1/secrets/s-1", "id": "s-1", "name": "tls-cert", "status": "ACTIVE", "secret_type": "opaque", "created": now}},
		"baremetal/nodes":                             {{"uuid": "n-1", "name": "rack1-u10", "provision_state": "active", "power_state": "power on", "maintenance": false, "driver": "ipmi"}},
	} {
		s.items[path] = l
	}
}
