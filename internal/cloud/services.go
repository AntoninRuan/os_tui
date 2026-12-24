package cloud

import (
	"regexp"
	"slices"
)

type service struct {
	// types are the catalog types, by preference.
	types []string
	// version matches a versioned URL; suffix is added to the others.
	version *regexp.Regexp
	suffix  string
	headers map[string]string
}

func versioned(re, suffix string) service {
	return service{version: regexp.MustCompile(re), suffix: suffix}
}

func (s service) as(types ...string) service { s.types = types; return s }

func (s service) with(headers map[string]string) service { s.headers = headers; return s }

const apiVersion = "OpenStack-API-Version"

var services = map[string]service{
	"compute":         versioned(`/v2(\.1)?(/[^/]+)?$`, "/v2.1").as("compute").with(map[string]string{apiVersion: "compute latest"}),
	"network":         versioned(`/v2\.0$`, "/v2.0").as("network"),
	"image":           versioned(`/v2(\.\d+)?$`, "/v2").as("image"),
	"volume":          versioned(`/v3(/[^/]+)?$`, "/v3").as("volumev3", "block-storage", "block-store", "volume").with(map[string]string{apiVersion: "volume latest"}),
	"identity":        versioned(`/v3$`, "/v3").as("identity"),
	"load-balancer":   versioned(`/v2(\.0)?$`, "/v2.0").as("load-balancer"),
	"dns":             versioned(`/v2$`, "/v2").as("dns"),
	"key-manager":     versioned(`/v1$`, "/v1").as("key-manager"),
	"orchestration":   versioned(`.`, "").as("orchestration"),
	"object-store":    versioned(`.`, "").as("object-store"),
	"container-infra": versioned(`/v1$`, "/v1").as("container-infra", "container-infrastructure-management"),
	"placement":       versioned(`.`, "").as("placement").with(map[string]string{apiVersion: "placement latest"}),
	"workflow":        versioned(`/v2$`, "/v2").as("workflowv2", "workflow"),
	"baremetal": versioned(`/v1$`, "/v1").as("baremetal").with(map[string]string{
		apiVersion: "baremetal latest", "X-OpenStack-Ironic-API-Version": "latest"}),
	// Manila has no "latest": this one dates back to Pike.
	"share": versioned(`/v2(/[^/]+)?$`, "/v2").as("sharev2", "shared-file-system").with(map[string]string{
		"X-OpenStack-Manila-API-Version": "2.40"}),
}

// CatalogType is the preferred catalog type of a service.
func CatalogType(svc string) string { return services[svc].types[0] }

// HasService tells whether the catalog has an endpoint for a service in the
// current region.
func (s *Session) HasService(svc string) bool {
	_, err := s.Endpoint(svc)
	return err == nil
}

// Admin tells whether the token has the admin role.
func (s *Session) Admin() bool {
	roles, _ := s.current().Body["roles"].([]any)
	return slices.ContainsFunc(roles, func(r any) bool {
		m, _ := r.(map[string]any)
		return m["name"] == "admin"
	})
}
