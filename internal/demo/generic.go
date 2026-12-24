package demo

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"ostui/internal/cloud"
	"ostui/internal/resource"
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
	project := func(id, name string) m { return m{"id": id, "name": name, "domain_id": "default", "enabled": true} }
	for path, l := range map[string][]m{
		"identity/domains":  {{"id": "default", "name": "Default", "enabled": true}},
		"identity/projects": {project("demo", "demo"), project("p-ops", "ops")},
		"identity/users":    {{"id": "demo", "name": "demo", "domain_id": "default", "enabled": true}},
		"identity/roles":    {{"id": "r-admin", "name": "admin"}, {"id": "r-member", "name": "member"}},
		"identity/role_assignments": {{"role": m{"id": "r-admin", "name": "admin"}, "user": m{"id": "demo", "name": "demo"},
			"scope": m{"project": m{"id": "demo", "name": "demo"}}}},
	} {
		s.items[path] = l
	}
}
