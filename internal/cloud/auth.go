package cloud

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type obj = map[string]any

// Connect gets a token, from the cache when it holds a valid one.
func (s *Session) Connect(ctx context.Context) error {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if s.UseCache {
		if t, ok := s.loadToken(); ok {
			s.setToken(t)
			return nil
		}
	}
	return s.authenticate(ctx)
}

// reauth replaces a refused token, unless another request already did.
func (s *Session) reauth(ctx context.Context, refused string) error {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if s.current().ID != refused {
		return nil
	}
	return s.authenticate(ctx)
}

func (s *Session) authenticate(ctx context.Context) error {
	t, err := s.fetchToken(ctx)
	if err != nil {
		return &AuthError{err}
	}
	s.setToken(t)
	if s.UseCache {
		s.saveToken(t)
	}
	return nil
}

func (s *Session) fetchToken(ctx context.Context) (token, error) {
	a := s.Cfg.Auth
	var identity obj
	scoped := true
	switch s.Cfg.AuthType {
	case "password", "v3password":
		if a["password"] == "" {
			return token{}, ErrPasswordRequired
		}
		u := s.user()
		u["password"] = a["password"]
		identity = obj{"methods": []string{"password"}, "password": obj{"user": u}}
	case "token", "v3token":
		identity = obj{"methods": []string{"token"}, "token": obj{"id": a["token"]}}
	case "v3totp":
		u := s.user()
		u["passcode"] = a["passcode"]
		identity = obj{"methods": []string{"totp"}, "totp": obj{"user": u}}
	case "v3applicationcredential":
		ac := obj{"secret": a["application_credential_secret"]}
		if a["application_credential_id"] != "" {
			ac["id"] = a["application_credential_id"]
		} else {
			ac["name"], ac["user"] = a["application_credential_name"], s.user()
		}
		identity = obj{"methods": []string{"application_credential"}, "application_credential": ac}
		scoped = false
	default:
		return s.plugin(ctx)
	}
	auth := obj{"identity": identity}
	if sc := s.scope(); scoped && sc != nil {
		auth["scope"] = sc
	}
	m, hdr, err := s.send(ctx, "POST", v3(a["auth_url"])+"/auth/tokens", obj{"auth": auth}, nil)
	if err != nil {
		return token{}, err
	}
	return newToken(hdr.Get("X-Subject-Token"), m)
}

func newToken(id string, m obj) (token, error) {
	body := sub(m, "token")
	if id == "" || body == nil {
		return token{}, fmt.Errorf("unexpected answer: no token in it")
	}
	exp, _ := time.Parse(time.RFC3339, str(body["expires_at"]))
	return token{ID: id, Body: body, Expires: exp}, nil
}

func v3(u string) string {
	u = strings.TrimSuffix(strings.TrimRight(u, "/"), "/v2.0")
	if strings.HasSuffix(u, "/v3") {
		return u
	}
	return u + "/v3"
}

func (s *Session) domain(prefix string) obj {
	if v := s.Cfg.Auth[prefix+"domain_id"]; v != "" {
		return obj{"id": v}
	}
	if v := s.Cfg.Auth[prefix+"domain_name"]; v != "" {
		return obj{"name": v}
	}
	return nil
}

func (s *Session) user() obj {
	a := s.Cfg.Auth
	if a["user_id"] != "" {
		return obj{"id": a["user_id"]}
	}
	u := obj{"name": a["username"]}
	if d := s.domain("user_"); d != nil {
		u["domain"] = d
	}
	return u
}

func (s *Session) scope() obj {
	a := s.Cfg.Auth
	switch {
	case a["system_scope"] != "":
		return obj{"system": obj{a["system_scope"]: true}}
	case a["trust_id"] != "":
		return obj{"OS-TRUST:trust": obj{"id": a["trust_id"]}}
	case a["project_id"] != "":
		return obj{"project": obj{"id": a["project_id"]}}
	case a["project_name"] != "":
		p := obj{"name": a["project_name"]}
		if d := s.domain("project_"); d != nil {
			p["domain"] = d
		}
		return obj{"project": p}
	}
	if d := s.domain(""); d != nil {
		return obj{"domain": d}
	}
	return nil
}

var pluginName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// plugin gets the token from an openstacg auth plugin: a program named
// openstacg-auth-<type> that reads the cloud as JSON and prints a token.
func (s *Session) plugin(ctx context.Context) (token, error) {
	c := s.Cfg
	if !pluginName.MatchString(c.AuthType) {
		return token{}, fmt.Errorf("invalid auth type %q", c.AuthType)
	}
	name := "openstacg-auth-" + c.AuthType
	path, err := exec.LookPath(name)
	if err != nil {
		return token{}, fmt.Errorf("auth type %q needs the %s program in PATH", c.AuthType, name)
	}
	in, err := json.Marshal(obj{
		"auth_type": c.AuthType, "auth": c.Auth, "region_name": c.Region, "interface": c.Interface,
		"verify": c.Verify, "cacert": c.CACert, "cert": c.Cert, "key": c.Key,
	})
	if err != nil {
		return token{}, err
	}
	cmd := exec.CommandContext(ctx, path)
	pr, pw := io.Pipe()
	var out bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(in), &out, pw
	done := make(chan struct{})
	last := ""
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		for sc.Scan() {
			if l := strings.TrimSpace(sc.Text()); l != "" {
				last = l
				s.Notify(l)
			}
		}
		io.Copy(io.Discard, pr)
	}()
	err = cmd.Run()
	pw.Close()
	<-done
	if err != nil {
		return token{}, fmt.Errorf("%s: %w: %s", name, err, last)
	}
	var o struct {
		Token     string            `json:"token"`
		Body      obj               `json:"body"`
		Headers   map[string]string `json:"headers"`
		ExpiresAt string            `json:"expires_at"`
	}
	if err := json.Unmarshal(out.Bytes(), &o); err != nil {
		return token{}, fmt.Errorf("%s: invalid output", name)
	}
	if o.Body["token"] == nil {
		o.Body = obj{"token": o.Body}
	}
	t, err := newToken(o.Token, o.Body)
	if err != nil {
		return token{}, fmt.Errorf("%s: %w", name, err)
	}
	t.Headers = o.Headers
	if e, err := time.Parse(time.RFC3339, o.ExpiresAt); err == nil && (t.Expires.IsZero() || e.Before(t.Expires)) {
		t.Expires = e
	}
	return t, nil
}
