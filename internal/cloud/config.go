// Package cloud loads clouds.yaml, authenticates against Keystone and calls
// the OpenStack APIs.
package cloud

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Name      string
	AuthType  string
	Auth      map[string]string
	Region    string
	Interface string
	Verify    bool
	CACert    string
	Cert      string
	Key       string
	Endpoints map[string]string
}

var authKeys = []string{
	"auth_url", "username", "user_id", "password", "project_name", "project_id",
	"tenant_name", "tenant_id",
	"user_domain_name", "user_domain_id", "project_domain_name", "project_domain_id",
	"domain_name", "domain_id", "token", "endpoint", "system_scope", "trust_id",
	"application_credential_id", "application_credential_name", "application_credential_secret",
	"passcode",
}

type tree = map[string]any

func configDirs() []string {
	dirs := []string{"."}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		dirs = append(dirs, filepath.Join(x, "openstack"))
	} else if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".config", "openstack"))
	}
	return append(dirs, "/etc/openstack")
}

func loadFile(base, env string) (tree, error) {
	var paths []string
	if p := os.Getenv(env); env != "" && p != "" {
		paths = append(paths, p)
	}
	for _, d := range configDirs() {
		paths = append(paths, filepath.Join(d, base+".yaml"), filepath.Join(d, base+".yml"))
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var t tree
		if err := yaml.Unmarshal(data, &t); err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		return t, nil
	}
	return tree{}, nil
}

func sub(t tree, key string) tree {
	m, _ := t[key].(tree)
	return m
}

func merge(dst, src tree) tree {
	for k, v := range src {
		if sv, ok := v.(tree); ok {
			dv := tree{}
			merge(dv, sub(dst, k))
			dst[k] = merge(dv, sv)
			continue
		}
		dst[k] = v
	}
	return dst
}

func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// Clouds lists the cloud names of clouds.yaml.
func Clouds() ([]string, error) {
	t, err := loadFile("clouds", "OS_CLIENT_CONFIG_FILE")
	if err != nil {
		return nil, err
	}
	var names []string
	for n := range sub(t, "clouds") {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}

// Load resolves a cloud of clouds.yaml, or the OS_* environment when name is
// empty. region overrides the configured one.
func Load(name, region string) (*Config, error) {
	cfg := tree{}
	if name == "" {
		auth := tree{}
		for _, k := range authKeys {
			if v := os.Getenv("OS_" + strings.ToUpper(k)); v != "" {
				auth[k] = v
			}
		}
		cfg["auth"] = auth
		for _, k := range []string{"auth_type", "interface", "cacert", "cert", "key", "insecure"} {
			if v := os.Getenv("OS_" + strings.ToUpper(k)); v != "" {
				cfg[k] = v
			}
		}
	} else {
		clouds, err := loadFile("clouds", "OS_CLIENT_CONFIG_FILE")
		if err != nil {
			return nil, err
		}
		c := sub(sub(clouds, "clouds"), name)
		if c == nil {
			return nil, fmt.Errorf("cloud %q not found in clouds.yaml", name)
		}
		profile := str(c["profile"])
		if profile == "" {
			profile = str(c["cloud"])
		}
		if profile != "" {
			public, err := loadFile("clouds-public", "")
			if err != nil {
				return nil, err
			}
			merge(cfg, sub(sub(public, "public-clouds"), profile))
		}
		merge(cfg, c)
		secure, err := loadFile("secure", "OS_CLIENT_SECURE_FILE")
		if err != nil {
			return nil, err
		}
		merge(cfg, sub(sub(secure, "clouds"), name))
	}
	return resolve(name, region, cfg)
}

func resolve(name, region string, cfg tree) (*Config, error) {
	c := &Config{
		Name: name, Auth: map[string]string{}, Endpoints: map[string]string{}, Verify: true,
		AuthType: str(cfg["auth_type"]), Region: region,
		CACert: expandHome(str(cfg["cacert"])), Cert: expandHome(str(cfg["cert"])), Key: expandHome(str(cfg["key"])),
	}
	for _, k := range authKeys {
		if v := str(cfg[k]); v != "" {
			c.Auth[k] = v
		}
	}
	for k, v := range sub(cfg, "auth") {
		c.Auth[k] = str(v)
	}
	for old, k := range map[string]string{"tenant_name": "project_name", "tenant_id": "project_id"} {
		if c.Auth[k] == "" && c.Auth[old] != "" {
			c.Auth[k] = c.Auth[old]
		}
	}
	if c.Region == "" {
		c.Region = str(cfg["region_name"])
	}
	if c.Region == "" {
		c.Region = os.Getenv("OS_REGION_NAME")
	}
	c.Interface = strings.TrimSuffix(strings.ToLower(str(cfg["interface"])), "url")
	if c.Interface == "" {
		c.Interface = "public"
	}
	falsy := []string{"false", "no", "off", "0"}
	truthy := []string{"true", "yes", "on", "1"}
	if slices.Contains(falsy, strings.ToLower(str(cfg["verify"]))) ||
		slices.Contains(truthy, strings.ToLower(str(cfg["insecure"]))) {
		c.Verify = false
	}
	for k, v := range cfg {
		if s, ok := strings.CutSuffix(k, "_endpoint_override"); ok {
			c.Endpoints[s] = str(v)
		}
	}
	if c.AuthType == "" {
		switch {
		case c.Auth["application_credential_secret"] != "":
			c.AuthType = "v3applicationcredential"
		case c.Auth["token"] != "" && c.Auth["username"] == "":
			c.AuthType = "token"
		default:
			c.AuthType = "password"
		}
	}
	switch c.AuthType {
	case "password", "v3password", "v3totp":
		def := str(cfg["default_domain"])
		if def == "" {
			def = "default"
		}
		for _, p := range []string{"user", "project"} {
			if c.Auth[p+"_domain_id"] == "" && c.Auth[p+"_domain_name"] == "" {
				c.Auth[p+"_domain_id"] = def
			}
		}
	}
	if c.Auth["auth_url"] == "" {
		return nil, fmt.Errorf("cloud %q: no auth_url configured", name)
	}
	return c, nil
}

func expandHome(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return p
}
