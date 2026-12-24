// Package fakecloud is a small in-memory OpenStack: enough of Keystone, Nova,
// Neutron, Cinder and Glance to test the TUI without a cloud.
package fakecloud

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/AntoninRuan/os_tui/internal/cloud"
)

type m = map[string]any

type Server struct {
	*httptest.Server
	mu    sync.Mutex
	items map[string][]m
	// Delay is how long a resource stays in a transitional state.
	Delay time.Duration
	// Writes records the mutating calls.
	Writes []string
	// Roles are those of the token.
	Roles []m
}

type collection struct {
	list, item string
	transition [2]string
}

var collections = map[string]collection{
	"servers":              {"servers", "server", [2]string{"BUILD", "ACTIVE"}},
	"flavors":              {"flavors", "flavor", [2]string{}},
	"os-keypairs":          {"keypairs", "keypair", [2]string{}},
	"networks":             {"networks", "network", [2]string{}},
	"subnets":              {"subnets", "subnet", [2]string{}},
	"ports":                {"ports", "port", [2]string{}},
	"routers":              {"routers", "router", [2]string{}},
	"floatingips":          {"floatingips", "floatingip", [2]string{}},
	"security-groups":      {"security_groups", "security_group", [2]string{}},
	"security-group-rules": {"security_group_rules", "security_group_rule", [2]string{}},
	"volumes":              {"volumes", "volume", [2]string{"creating", "available"}},
	"snapshots":            {"snapshots", "snapshot", [2]string{"creating", "available"}},
	"types":                {"volume_types", "volume_type", [2]string{}},
	"images":               {"images", "image", [2]string{}},
}

func newID() string {
	h := fmt.Sprintf("%016x%016x", rand.Uint64(), rand.Uint64())
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func Start() *Server {
	s := &Server{items: map[string][]m{}, Delay: 5 * time.Second, Roles: []m{{"name": "admin"}}}
	s.seed()
	s.seedGeneric()
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

func (s *Server) Config(region string) *cloud.Config {
	if region == "" {
		region = "DEMO1"
	}
	return &cloud.Config{
		Name: "demo", AuthType: "password", Region: region, Interface: "public", Verify: true,
		Auth: map[string]string{"auth_url": s.URL + "/v3", "username": "demo", "password": "demo", "project_name": "demo"},
	}
}

func (s *Server) find(coll, id string) m {
	for _, o := range s.items[coll] {
		if o["id"] == id {
			return o
		}
	}
	return nil
}

func (s *Server) put(coll string, o m) m {
	if o["id"] == nil {
		o["id"] = newID()
	}
	s.items[coll] = append(s.items[coll], o)
	return o
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if v != nil {
		json.NewEncoder(w).Encode(v)
	}
}

func fail(w http.ResponseWriter, code int, format string, args ...any) {
	reply(w, code, m{"error": m{"message": fmt.Sprintf(format, args...), "code": code}})
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.URL.Path == "/v3/auth/tokens" {
		s.token(w)
		return
	}
	if r.Header.Get("X-Auth-Token") != "demo-token" {
		fail(w, 401, "The request you have made requires authentication.")
		return
	}
	in := m{}
	if r.Body != nil {
		json.NewDecoder(r.Body).Decode(&in)
	}
	all := strings.Split(strings.Trim(r.URL.EscapedPath(), "/"), "/")
	parts := all[2:]
	if len(parts) == 0 {
		parts = []string{""}
	}
	if r.Method != "GET" {
		s.Writes = append(s.Writes, r.Method+" /"+strings.Join(parts, "/"))
	}
	s.settle()
	if parts[0] == "os-availability-zone" {
		reply(w, 200, m{"availabilityZoneInfo": []m{{"zoneName": "az-a"}, {"zoneName": "az-b"}}})
		return
	}
	if parts[0] == "limits" || parts[0] == "quotas" {
		reply(w, 200, s.quotas())
		return
	}
	c, ok := collections[parts[0]]
	if core := slices.Contains([]string{"compute", "network", "image", "volumev3"}, all[0]); !ok || !core {
		s.generic(w, r, all[0], "/"+strings.Join(parts, "/"), in)
		return
	}
	coll := parts[0]
	switch {
	case r.Method == "GET" && (len(parts) == 1 || parts[1] == "detail"):
		s.list(w, coll, c)
	case r.Method == "POST" && len(parts) == 1:
		body, _ := in[c.item].(m)
		if coll == "images" {
			body = in
			defaults(body, m{"status": "active", "size": 1 << 30, "created_at": time.Now().UTC().Format(time.RFC3339)})
		}
		if msg := s.create(coll, body); msg != "" {
			fail(w, 400, "%s", msg)
			return
		}
		if coll == "images" {
			reply(w, 201, body)
			return
		}
		reply(w, 201, m{c.item: body})
	case len(parts) >= 2:
		o := s.find(coll, parts[1])
		if o == nil {
			fail(w, 404, "%s %s could not be found.", c.item, parts[1])
			return
		}
		s.item(w, r, coll, c, o, parts[2:], in)
	default:
		fail(w, 405, "Method not allowed.")
	}
}

func (s *Server) quotas() m {
	cores, ram, gb := 0, 0, 0
	for _, o := range s.items["servers"] {
		if f, ok := o["flavor"].(m); ok {
			cores, ram = cores+f["vcpus"].(int), ram+f["ram"].(int)
		}
	}
	for _, o := range s.items["volumes"] {
		switch n := o["size"].(type) {
		case int:
			gb += n
		case float64:
			gb += int(n)
		}
	}
	quota := m{}
	for key, coll := range map[string]string{"network": "networks", "subnet": "subnets", "port": "ports", "router": "routers",
		"floatingip": "floatingips", "security_group": "security-groups"} {
		quota[key] = m{"used": len(s.items[coll]), "limit": 10, "reserved": 0}
	}
	quota["port"].(m)["limit"] = -1
	return m{"quota": quota, "limits": m{"absolute": m{
		"totalInstancesUsed": len(s.items["servers"]), "maxTotalInstances": 20, "totalCoresUsed": cores, "maxTotalCores": 20,
		"totalRAMUsed": ram, "maxTotalRAMSize": 80 << 10, "totalVolumesUsed": len(s.items["volumes"]), "maxTotalVolumes": 20,
		"totalGigabytesUsed": gb, "maxTotalVolumeGigabytes": 1000, "totalSnapshotsUsed": len(s.items["snapshots"]), "maxTotalSnapshots": 20,
	}}}
}

func (s *Server) token(w http.ResponseWriter) {
	var entries []m
	for _, svc := range catalog() {
		var eps []m
		for _, region := range []string{"DEMO1", "DEMO2"} {
			eps = append(eps, m{"interface": "public", "region_id": region, "url": s.URL + "/" + svc[0] + svc[1]})
		}
		entries = append(entries, m{"type": svc[0], "endpoints": eps})
	}
	w.Header().Set("X-Subject-Token", "demo-token")
	reply(w, 201, m{"token": m{
		"expires_at": time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339),
		"user":       m{"id": "demo", "name": "demo"}, "project": m{"id": "demo", "name": "demo"}, "catalog": entries,
		"roles": s.Roles,
	}})
}

// settle ends the transitional states that lasted long enough.
func (s *Server) settle() {
	now := time.Now()
	for coll, l := range s.items {
		s.items[coll] = slices.DeleteFunc(l, func(o m) bool {
			at, ok := o["_at"].(time.Time)
			if !ok || now.Before(at) {
				return false
			}
			delete(o, "_at")
			if o["_next"] == "deleted" {
				if coll == "servers" {
					s.releaseServer(o["id"])
				}
				return true
			}
			o["status"] = o["_next"]
			delete(o, "_next")
			delete(o, "OS-EXT-STS:task_state")
			return false
		})
	}
}

func (s *Server) releaseServer(id any) {
	s.items["ports"] = slices.DeleteFunc(s.items["ports"], func(p m) bool { return p["device_id"] == id })
	for _, v := range s.items["volumes"] {
		if l, _ := v["attachments"].([]any); len(l) > 0 && l[0].(m)["server_id"] == id {
			v["attachments"], v["status"] = []any{}, "available"
		}
	}
}

func (s *Server) later(o m, now, next string) {
	if now != "" {
		o["status"] = now
	}
	o["_next"], o["_at"] = next, time.Now().Add(s.Delay)
}

func (s *Server) list(w http.ResponseWriter, coll string, c collection) {
	out := []m{}
	for _, o := range s.items[coll] {
		v := m{}
		for k, x := range o {
			if !strings.HasPrefix(k, "_") {
				v[k] = x
			}
		}
		switch coll {
		case "os-keypairs":
			delete(v, "id")
			v = m{"keypair": v}
		case "networks":
			v["subnets"] = s.ids("subnets", "network_id", o["id"])
		case "security-groups":
			v["security_group_rules"] = s.ids("security-group-rules", "security_group_id", o["id"])
		case "servers":
			v["addresses"] = s.addresses(o["id"])
		}
		out = append(out, v)
	}
	reply(w, 200, m{c.list: out})
}

func (s *Server) ids(coll, key string, id any) []any {
	out := []any{}
	for _, o := range s.items[coll] {
		if o[key] == id {
			out = append(out, o["id"])
		}
	}
	return out
}

func (s *Server) addresses(id any) m {
	out := m{}
	for _, p := range s.items["ports"] {
		if p["device_id"] != id {
			continue
		}
		name := s.find("networks", p["network_id"].(string))["name"].(string)
		l, _ := out[name].([]any)
		for _, ip := range p["fixed_ips"].([]any) {
			l = append(l, m{"addr": ip.(m)["ip_address"], "OS-EXT-IPS:type": "fixed"})
		}
		for _, f := range s.items["floatingips"] {
			if f["port_id"] == p["id"] {
				l = append(l, m{"addr": f["floating_ip_address"], "OS-EXT-IPS:type": "floating"})
			}
		}
		out[name] = l
	}
	return out
}

func (s *Server) create(coll string, o m) string {
	if o == nil {
		return "Invalid request body."
	}
	now := time.Now().UTC().Format(time.RFC3339)
	switch coll {
	case "servers":
		if o["flavorRef"] == nil || o["networks"] == nil {
			return "Invalid input: 'flavorRef' and 'networks' are required properties."
		}
		o["id"], o["created"] = newID(), now
		o["OS-EXT-STS:task_state"], o["OS-EXT-AZ:availability_zone"] = "spawning", "az-a"
		if z := o["availability_zone"]; z != nil {
			o["OS-EXT-AZ:availability_zone"] = z
		}
		host := "cmp-1"
		for _, h := range s.items["compute/os-services"] {
			if o["host"] == h["host"] {
				host = fmt.Sprint(o["host"])
			}
		}
		placeOn(o, host)
		if f := s.find("flavors", o["flavorRef"].(string)); f != nil {
			o["flavor"] = m{"original_name": f["name"], "vcpus": f["vcpus"], "ram": f["ram"], "disk": f["disk"]}
		}
		o["image"] = ""
		if i := o["imageRef"]; i != nil {
			o["image"] = m{"id": i}
		}
		for _, n := range o["networks"].([]any) {
			id, _ := n.(m)["uuid"].(string)
			if s.find("networks", id) == nil {
				return "Network " + id + " could not be found."
			}
			s.put("ports", s.port(m{"network_id": id, "device_id": o["id"], "device_owner": "compute:az-a", "status": "ACTIVE"}))
		}
	case "networks":
		defaults(o, m{"status": "ACTIVE", "admin_state_up": true, "mtu": 1500, "shared": false, "router:external": false})
	case "subnets":
		p, err := netip.ParsePrefix(fmt.Sprint(o["cidr"]))
		if err != nil || s.find("networks", fmt.Sprint(o["network_id"])) == nil {
			return "Invalid input for operation: bad CIDR or network."
		}
		defaults(o, m{"gateway_ip": p.Addr().Next().String(), "enable_dhcp": true, "dns_nameservers": []any{}})
	case "ports":
		s.port(o)
	case "routers":
		defaults(o, m{"status": "ACTIVE", "admin_state_up": true})
	case "floatingips":
		o["floating_ip_address"] = fmt.Sprintf("203.0.113.%d", 10+len(s.items["floatingips"]))
		s.bind(o)
	case "volumes", "snapshots":
		defaults(o, m{"created_at": now, "volume_type": "classic", "bootable": "false", "attachments": []any{}})
	case "os-keypairs":
		o["id"], o["fingerprint"] = o["name"], "SHA256:demo"
	}
	s.put(coll, o)
	if t := collections[coll].transition; t[0] != "" {
		s.later(o, t[0], t[1])
	}
	return ""
}

func (s *Server) bind(f m) {
	f["status"], f["fixed_ip_address"] = "DOWN", nil
	id, _ := f["port_id"].(string)
	if p := s.find("ports", id); p != nil {
		f["status"], f["fixed_ip_address"] = "ACTIVE", p["fixed_ips"].([]any)[0].(m)["ip_address"]
	}
}

func (s *Server) port(o m) m {
	defaults(o, m{"name": "", "status": "DOWN", "device_id": "", "device_owner": "", "security_groups": []any{},
		"mac_address": fmt.Sprintf("fa:16:3e:%02x:%02x:%02x", rand.IntN(256), rand.IntN(256), rand.IntN(256))})
	if l, _ := o["fixed_ips"].([]any); len(l) > 0 {
		return o
	}
	ips := []any{}
	for _, sn := range s.items["subnets"] {
		if sn["network_id"] == o["network_id"] {
			a := netip.MustParsePrefix(sn["cidr"].(string)).Addr()
			for range 10 + len(s.items["ports"]) {
				a = a.Next()
			}
			ips = append(ips, m{"ip_address": a.String(), "subnet_id": sn["id"]})
			break
		}
	}
	if len(ips) == 0 {
		ips = append(ips, m{"ip_address": "192.0.2.10"})
	}
	o["fixed_ips"] = ips
	return o
}

func defaults(o, d m) {
	for k, v := range d {
		if o[k] == nil {
			o[k] = v
		}
	}
}

func (s *Server) item(w http.ResponseWriter, r *http.Request, coll string, c collection, o m, rest []string, in m) {
	sub := strings.Join(rest, "/")
	switch {
	case r.Method == "GET":
		reply(w, 200, m{c.item: o})
	case r.Method == "DELETE" && strings.HasPrefix(sub, "os-volume_attachments/"):
		v := s.find("volumes", rest[1])
		v["attachments"], v["status"] = []any{}, "available"
		reply(w, 202, nil)
	case r.Method == "DELETE":
		s.remove(w, coll, c, o)
	case sub == "os-volume_attachments":
		v := s.find("volumes", fmt.Sprint(in["volumeAttachment"].(m)["volumeId"]))
		v["attachments"], v["status"] = []any{m{"server_id": o["id"], "device": "/dev/sdb"}}, "in-use"
		reply(w, 200, m{})
	case sub == "remote-consoles":
		reply(w, 200, m{"remote_console": m{"url": "https://console.example.test/vnc_auto.html?token=demo"}})
	case sub == "action":
		s.action(w, o, in)
	case strings.HasSuffix(sub, "router_interface"):
		s.routerInterface(w, o, sub, in)
	case r.Method == "PUT":
		body, _ := in[c.item].(m)
		for k, v := range body {
			o[k] = v
		}
		if coll == "floatingips" {
			s.bind(o)
		}
		reply(w, 200, m{c.item: o})
	default:
		fail(w, 404, "The resource could not be found.")
	}
}

func (s *Server) routerInterface(w http.ResponseWriter, o m, sub string, in m) {
	sn := s.find("subnets", fmt.Sprint(in["subnet_id"]))
	if sn == nil {
		fail(w, 404, "Subnet could not be found.")
		return
	}
	if strings.HasPrefix(sub, "add") {
		s.put("ports", s.port(m{"network_id": sn["network_id"], "device_id": o["id"], "device_owner": "network:router_interface",
			"status": "ACTIVE", "fixed_ips": []any{m{"ip_address": sn["gateway_ip"], "subnet_id": sn["id"]}}}))
	} else {
		s.items["ports"] = slices.DeleteFunc(s.items["ports"], func(p m) bool {
			return p["device_id"] == o["id"] && p["network_id"] == sn["network_id"]
		})
	}
	reply(w, 200, m{})
}

func (s *Server) remove(w http.ResponseWriter, coll string, c collection, o m) {
	id := o["id"].(string)
	switch coll {
	case "networks":
		if len(s.ids("ports", "network_id", id)) > 0 {
			reply(w, 409, m{"NeutronError": m{"type": "NetworkInUse", "message": "Unable to complete operation on network " + id +
				". There are one or more ports still in use on the network."}})
			return
		}
		s.items["subnets"] = slices.DeleteFunc(s.items["subnets"], func(x m) bool { return x["network_id"] == id })
	case "security-groups":
		s.items["security-group-rules"] = slices.DeleteFunc(s.items["security-group-rules"], func(x m) bool { return x["security_group_id"] == id })
	case "servers":
		o["OS-EXT-STS:task_state"] = "deleting"
		s.later(o, "", "deleted")
		reply(w, 204, nil)
		return
	case "volumes":
		if o["status"] == "in-use" {
			fail(w, 400, "Invalid volume: Volume status must be available or error, but current status is: in-use.")
			return
		}
		s.later(o, "deleting", "deleted")
		reply(w, 202, nil)
		return
	}
	s.items[coll] = slices.DeleteFunc(s.items[coll], func(x m) bool { return x["id"] == id })
	reply(w, 204, nil)
}

func placeOn(server m, host string) {
	server["OS-EXT-SRV-ATTR:host"], server["OS-EXT-SRV-ATTR:hypervisor_hostname"] = host, host+".demo"
}

func (s *Server) action(w http.ResponseWriter, o, in m) {
	for name, arg := range in {
		switch name {
		case "os-start":
			o["OS-EXT-STS:task_state"] = "powering-on"
			s.later(o, "", "ACTIVE")
		case "os-stop":
			o["OS-EXT-STS:task_state"] = "powering-off"
			s.later(o, "", "SHUTOFF")
		case "reboot":
			s.later(o, "REBOOT", "ACTIVE")
		case "os-migrateLive", "migrate", "evacuate":
			to := "cmp-2"
			if o["OS-EXT-SRV-ATTR:host"] == to {
				to = "cmp-1"
			}
			if a, _ := arg.(m); a["host"] != nil {
				to = fmt.Sprint(a["host"])
			}
			placeOn(o, to)
			if name == "migrate" {
				s.later(o, "RESIZE", "VERIFY_RESIZE")
			} else {
				s.later(o, "MIGRATING", "ACTIVE")
			}
		case "resize":
			s.later(o, "RESIZE", "VERIFY_RESIZE")
		case "confirmResize", "revertResize":
			o["status"] = "ACTIVE"
		case "os-resetState":
			o["status"] = strings.ToUpper(fmt.Sprint(arg.(m)["state"]))
		case "os-reset_status":
			o["status"] = arg.(m)["status"]
		case "lock", "unlock":
			o["locked"] = name == "lock"
		case "os-extend":
			o["size"] = arg.(m)["new_size"]
		case "createImage":
			s.put("images", m{"name": arg.(m)["name"], "status": "active", "visibility": "private", "size": 2 << 30,
				"disk_format": "raw", "min_disk": 10, "created_at": time.Now().UTC().Format(time.RFC3339)})
		case "os-getConsoleOutput":
			var b strings.Builder
			for i := range 60 {
				fmt.Fprintf(&b, "[%5d.%06d] \x1b[32mdemo\x1b[0m: boot message %d\n", i/7, i*1000, i)
			}
			fmt.Fprintf(&b, "\nUbuntu 24.04 LTS %v ttyS0\n\nlogin: ", o["name"])
			reply(w, 200, m{"output": b.String()})
			return
		}
	}
	reply(w, 202, nil)
}

func (s *Server) seed() {
	ago := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }
	day := 24 * time.Hour
	var flavors, images []string
	for _, f := range []struct {
		name           string
		cpu, ram, disk int
	}{{"b3-8", 2, 8192, 50}, {"b3-16", 4, 16384, 100}, {"c3-4", 2, 4096, 50}, {"d2-2", 1, 2048, 25}} {
		o := s.put("flavors", m{"name": f.name, "vcpus": f.cpu, "ram": f.ram, "disk": f.disk, "os-flavor-access:is_public": true})
		flavors = append(flavors, o["id"].(string))
	}
	for i, n := range []string{"Ubuntu 24.04", "Debian 13", "Rocky Linux 9", "AlmaLinux 10"} {
		o := s.put("images", m{"name": n, "status": "active", "visibility": "public", "size": (600 + i*350) << 20, "disk_format": "qcow2",
			"min_disk": 0, "created_at": ago(time.Duration(20*(i+1)) * day)})
		images = append(images, o["id"].(string))
	}
	s.put("types", m{"name": "classic"})
	s.put("types", m{"name": "high-speed"})
	s.create("os-keypairs", m{"name": "laptop", "type": "ssh"})

	net_ := func(name, cidr string, extra m) string {
		o := m{"name": name}
		for k, v := range extra {
			o[k] = v
		}
		s.create("networks", o)
		id := o["id"].(string)
		s.create("subnets", m{"name": name + "-v4", "network_id": id, "cidr": cidr, "ip_version": 4,
			"dns_nameservers": []any{"213.186.33.99"}})
		return id
	}
	ext := net_("Ext-Net", "203.0.113.0/24", m{"router:external": true, "shared": true})
	front := net_("frontend", "10.0.10.0/24", m{"provider:segmentation_id": 110})
	back := net_("backend", "10.0.20.0/24", m{"provider:segmentation_id": 120, "mtu": 9000})

	r := m{"name": "edge", "external_gateway_info": m{"network_id": ext, "enable_snat": true,
		"external_fixed_ips": []any{m{"ip_address": "203.0.113.2"}}}}
	s.create("routers", r)
	s.put("ports", s.port(m{"network_id": front, "device_id": r["id"], "device_owner": "network:router_interface", "status": "ACTIVE",
		"fixed_ips": []any{m{"ip_address": "10.0.10.1", "subnet_id": s.ids("subnets", "network_id", front)[0]}}}))

	for _, g := range []struct{ name, desc string }{{"default", "Default security group"}, {"web", "HTTP and HTTPS"}} {
		o := s.put("security-groups", m{"name": g.name, "description": g.desc})
		for _, p := range []int{22, 80, 443} {
			if g.name == "default" && p != 22 {
				continue
			}
			s.put("security-group-rules", m{"security_group_id": o["id"], "direction": "ingress", "ethertype": "IPv4", "protocol": "tcp",
				"port_range_min": p, "port_range_max": p, "remote_ip_prefix": "0.0.0.0/0"})
		}
	}

	for i, sv := range []struct{ name, status, net string }{
		{"web-1", "ACTIVE", front}, {"web-2", "ACTIVE", front}, {"web-3", "SHUTOFF", front},
		{"db-1", "ACTIVE", back}, {"db-2", "ERROR", back}, {"bastion", "ACTIVE", front},
	} {
		o := m{"name": sv.name, "flavorRef": flavors[i%len(flavors)], "imageRef": images[i%len(images)], "key_name": "laptop",
			"networks": []any{m{"uuid": sv.net}}}
		s.create("servers", o)
		delete(o, "_at")
		delete(o, "_next")
		delete(o, "OS-EXT-STS:task_state")
		o["status"], o["created"] = sv.status, ago(time.Duration(i*i+1)*17*time.Hour)
		if sv.status == "ERROR" {
			o["fault"] = m{"code": 500, "message": "No valid host was found. There are not enough hosts available."}
		}
		if sv.name == "db-1" {
			s.put("volumes", m{"name": "db-data", "status": "in-use", "size": 200, "volume_type": "high-speed", "bootable": "false",
				"availability_zone": "az-a", "created_at": ago(9 * day), "attachments": []any{m{"server_id": o["id"], "device": "/dev/sdb"}}})
		}
		if sv.name == "bastion" {
			s.create("floatingips", m{"floating_network_id": ext, "port_id": s.ids("ports", "device_id", o["id"])[0], "description": "ssh entry"})
		}
	}
	s.create("floatingips", m{"floating_network_id": ext, "description": "spare"})
	v := s.put("volumes", m{"name": "scratch", "status": "available", "size": 50, "volume_type": "classic", "bootable": "false",
		"availability_zone": "az-b", "created_at": ago(3 * day), "attachments": []any{}})
	s.put("snapshots", m{"name": "scratch-before-upgrade", "status": "available", "size": 50, "volume_id": v["id"], "created_at": ago(day)})
}
