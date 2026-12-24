package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fake struct {
	*httptest.Server
	auths int
	valid string
}

func newFake(t *testing.T) *fake {
	f := &fake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v3/auth/tokens" {
			f.auths++
			f.valid = "tok" + string(rune('0'+f.auths))
			w.Header().Set("X-Subject-Token", f.valid)
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(obj{"token": obj{"expires_at": time.Now().Add(time.Hour).Format(time.RFC3339),
				"catalog": []obj{{"type": "network", "endpoints": []obj{{"interface": "public", "region_id": "R", "url": f.URL}}}}}})
			return
		}
		if r.Header.Get("X-Auth-Token") != f.valid {
			w.WriteHeader(401)
			return
		}
		if r.URL.Query().Get("marker") == "" {
			json.NewEncoder(w).Encode(obj{"networks": []obj{{"id": "1"}},
				"networks_links": []obj{{"rel": "next", "href": "http://internal.invalid/v2.0/networks?marker=1"}}})
			return
		}
		json.NewEncoder(w).Encode(obj{"networks": []obj{{"id": "2"}}})
	}))
	t.Cleanup(f.Close)
	return f
}

func session(t *testing.T, f *fake, password string) *Session {
	s, err := New(&Config{AuthType: "password", Region: "R", Interface: "public", Verify: true,
		Auth: map[string]string{"auth_url": f.URL, "username": "u", "password": password}}, true)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func useFakeKeyring(t *testing.T) map[string][]byte {
	keys := map[string][]byte{}
	save, load := saveKey, loadKey
	saveKey = func(n string, d []byte, _ time.Duration) error { keys[n] = d; return nil }
	loadKey = func(n string) ([]byte, error) {
		if d, ok := keys[n]; ok {
			return d, nil
		}
		return nil, errors.New("no key")
	}
	t.Cleanup(func() { saveKey, loadKey = save, load })
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	return keys
}

func TestTokenCache(t *testing.T) {
	keys := useFakeKeyring(t)
	f := newFake(t)
	ctx := context.Background()
	if err := session(t, f, "p").Connect(ctx); err != nil {
		t.Fatal(err)
	}
	s := session(t, f, "p")
	if err := s.Connect(ctx); err != nil || !s.Cached() || f.auths != 1 {
		t.Fatalf("not cached: err %v, %d authentications", err, f.auths)
	}
	files, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_CACHE_HOME"), "ostui", "*"))
	if len(files) != 1 {
		t.Fatalf("cache files: %v", files)
	}
	data, _ := os.ReadFile(files[0])
	if st, _ := os.Stat(files[0]); strings.Contains(string(data), "tok1") || st.Mode().Perm() != 0o600 {
		t.Errorf("token on disk or bad mode %v", st.Mode())
	}
	if o := session(t, f, "other"); o.Connect(ctx) != nil || o.Cached() {
		t.Error("another password reused the token")
	}
	clear(keys)
	if o := session(t, f, "other"); o.Connect(ctx) != nil || o.Cached() {
		t.Error("cached without a keyring")
	}
}

func TestPagesAndReauth(t *testing.T) {
	useFakeKeyring(t)
	f := newFake(t)
	s := session(t, f, "p")
	if err := s.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.valid = "revoked"
	l, err := s.List(context.Background(), "network", "/networks", "networks", nil)
	if err != nil || len(l) != 2 || f.auths != 2 {
		t.Fatalf("err %v, %d items, %d authentications", err, len(l), f.auths)
	}
}

func TestLoadProfile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Chdir(dir)
	os.Mkdir(filepath.Join(dir, "openstack"), 0o755)
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, "openstack", name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("clouds.yaml", "clouds:\n  a: {profile: P, region_name: R1, auth: {username: u}}\n")
	write("clouds-public.yaml", "public-clouds:\n  P: {auth: {auth_url: 'http://k', tenant_id: 42}}\n")
	write("secure.yaml", "clouds:\n  a: {auth: {password: s}}\n")
	c, err := Load("a", "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Region != "R1" || c.Auth["project_id"] != "42" || c.Auth["password"] != "s" || c.Auth["username"] != "u" {
		t.Errorf("config: region %s, auth %v", c.Region, c.Auth)
	}
}

func TestPlugin(t *testing.T) {
	useFakeKeyring(t)
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	script := "#!/bin/sh\ncat >/dev/null\necho 'open this URL' >&2\n" +
		`echo '{"token":"T","body":{"token":{"catalog":[]}},"headers":{"X-Extra":"1"},"expires_at":"2099-01-01T00:00:00Z"}'` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "openstacg-auth-foo"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	s, _ := New(&Config{AuthType: "foo", Interface: "public", Auth: map[string]string{"auth_url": "http://k"}}, true)
	var notice string
	s.Notify = func(l string) { notice = l }
	if err := s.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if notice != "open this URL" || headers("compute", s.current())["X-Extra"] != "1" || s.Expires().Year() != 2099 {
		t.Errorf("notice %q, token %+v", notice, s.current().Headers)
	}
}
