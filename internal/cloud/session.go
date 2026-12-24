package cloud

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Session struct {
	Cfg      *Config
	UseCache bool
	// Notify receives what an auth plugin prints on stderr.
	Notify func(string)

	http   *http.Client
	authMu sync.Mutex

	mu  sync.RWMutex
	tok token
}

// token is a Keystone token with its catalog. Headers are extra headers an
// auth plugin wants on every request.
type token struct {
	ID      string
	Body    map[string]any
	Headers map[string]string
	Expires time.Time
	Cached  bool
}

type HTTPError struct {
	Status    int
	Message   string
	RequestID string
}

func (e *HTTPError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.Status)
	}
	msg = fmt.Sprintf("%s (HTTP %d)", msg, e.Status)
	if e.RequestID != "" {
		msg += " [" + e.RequestID + "]"
	}
	return msg
}

// AuthError tells that no token could be obtained: retrying is pointless (and
// may open a browser again) until the user acts.
type AuthError struct{ Err error }

func (e *AuthError) Error() string { return "authentication failed: " + e.Err.Error() }
func (e *AuthError) Unwrap() error { return e.Err }

var ErrPasswordRequired = errors.New("password required")

func New(cfg *Config, useCache bool) (*Session, error) {
	tc := &tls.Config{InsecureSkipVerify: !cfg.Verify}
	if cfg.CACert != "" {
		pem, err := os.ReadFile(cfg.CACert)
		if err != nil {
			return nil, err
		}
		tc.RootCAs = x509.NewCertPool()
		if !tc.RootCAs.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("%s: no certificate found", cfg.CACert)
		}
	}
	if cfg.Cert != "" {
		key := cfg.Key
		if key == "" {
			key = cfg.Cert
		}
		cert, err := tls.LoadX509KeyPair(cfg.Cert, key)
		if err != nil {
			return nil, err
		}
		tc.Certificates = []tls.Certificate{cert}
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = tc
	return &Session{
		Cfg: cfg, UseCache: useCache, Notify: func(string) {},
		http: &http.Client{Transport: tr, Timeout: 60 * time.Second},
	}, nil
}

func (s *Session) current() token {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tok
}

func (s *Session) setToken(t token) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tok = t
}

func (s *Session) field(keys ...string) string {
	var cur any = s.current().Body
	for _, k := range keys {
		m, _ := cur.(map[string]any)
		cur = m[k]
	}
	return str(cur)
}

func (s *Session) Project() string {
	if n := s.field("project", "name"); n != "" {
		return n
	}
	return s.field("project", "id")
}
func (s *Session) ProjectID() string  { return s.field("project", "id") }
func (s *Session) UserID() string     { return s.field("user", "id") }
func (s *Session) User() string       { return s.field("user", "name") }
func (s *Session) Expires() time.Time { return s.current().Expires }
func (s *Session) Cached() bool       { return s.current().Cached }

// List fetches every page of a collection.
func (s *Session) List(ctx context.Context, svc, path, key string, q url.Values) ([]map[string]any, error) {
	var out []map[string]any
	seen := map[string]bool{}
	for {
		page, err := s.Call(ctx, "GET", svc, path, q, nil)
		if err != nil {
			return nil, err
		}
		items, _ := page[key].([]any)
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				out = append(out, m)
			}
		}
		next := nextLink(page, key)
		if next == "" || len(items) == 0 || seen[next] {
			return out, nil
		}
		seen[next] = true
		// Only the query is taken: the link may name an internal host.
		u, err := url.Parse(next)
		if err != nil {
			return nil, err
		}
		q = u.Query()
	}
}

func nextLink(page map[string]any, key string) string {
	if n, ok := page["next"].(string); ok {
		return n
	}
	if l, ok := page["links"].(map[string]any); ok {
		return str(l["next"])
	}
	links, _ := page[key+"_links"].([]any)
	for _, l := range links {
		if m, _ := l.(map[string]any); m["rel"] == "next" {
			return str(m["href"])
		}
	}
	return ""
}

// Call sends a JSON request, or uploads an *os.File, authenticating again once
// if the token is refused. {user} and {project} in the path are replaced.
func (s *Session) Call(ctx context.Context, method, svc, path string, q url.Values, body any) (map[string]any, error) {
	used := s.current()
	base, err := s.Endpoint(svc)
	if err != nil {
		return nil, err
	}
	u := base + strings.NewReplacer("{user}", s.UserID(), "{project}", s.ProjectID()).Replace(path)
	if e := q.Encode(); e != "" {
		u += "?" + e
	}
	out, _, err := s.send(ctx, method, u, body, headers(svc, used))
	var he *HTTPError
	if errors.As(err, &he) && he.Status == http.StatusUnauthorized {
		if f, ok := body.(*os.File); ok {
			// The transport closed it.
			if body, err = os.Open(f.Name()); err != nil {
				return nil, err
			}
		}
		if err := s.reauth(ctx, used.ID); err != nil {
			return nil, err
		}
		out, _, err = s.send(ctx, method, u, body, headers(svc, s.current()))
	}
	return out, err
}

func headers(svc string, t token) map[string]string {
	h := map[string]string{}
	for k, v := range t.Headers {
		h[k] = v
	}
	h["X-Auth-Token"] = t.ID
	for k, v := range services[svc].headers {
		h[k] = v
	}
	return h
}

func (s *Session) send(ctx context.Context, method, u string, body any, hdr map[string]string) (map[string]any, http.Header, error) {
	var rd io.Reader
	client, contentType := s.http, "application/json"
	if f, ok := body.(*os.File); ok {
		// An upload may last: no timeout.
		c := *s.http
		c.Timeout = 0
		rd, client, contentType = f, &c, "application/octet-stream"
	} else if body != nil {
		if _, ok := body.([]map[string]any); ok {
			contentType = "application/openstack-images-v2.1-json-patch"
		}
		data, err := json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "ostui")
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusMultipleChoices {
		return nil, nil, &HTTPError{Status: resp.StatusCode, Message: errorMessage(data),
			RequestID: resp.Header.Get("X-Openstack-Request-Id")}
	}
	var v any
	if len(bytes.TrimSpace(data)) > 0 && strings.Contains(resp.Header.Get("Content-Type"), "json") {
		d := json.NewDecoder(bytes.NewReader(data))
		d.UseNumber()
		if err := d.Decode(&v); err != nil {
			return nil, nil, fmt.Errorf("%s %s: %w", method, req.URL.Path, err)
		}
	}
	switch v := v.(type) {
	case map[string]any:
		return v, resp.Header, nil
	case []any:
		// Swift lists are bare arrays.
		return map[string]any{"": v}, resp.Header, nil
	}
	return map[string]any{}, resp.Header, nil
}

var tags = regexp.MustCompile(`<[^>]*>`)

// errorMessage finds the message in the error bodies of the services: at the
// root, in {"errors": [{}]} or {"<fault>": {}}, or in HTML.
func errorMessage(data []byte) string {
	var m map[string]any
	if json.Unmarshal(data, &m) == nil {
		if errs, ok := m["errors"].([]any); ok && len(errs) > 0 {
			if e, ok := errs[0].(map[string]any); ok {
				m = e
			}
		}
		for _, k := range []string{"message", "detail", "description", "faultstring", "explanation"} {
			if msg, ok := m[k].(string); ok && msg != "" {
				return oneLine(msg)
			}
		}
		for _, v := range m {
			if f, ok := v.(map[string]any); ok && str(f["message"]) != "" {
				return oneLine(str(f["message"]))
			}
		}
	}
	msg := oneLine(string(data))
	if len(msg) > 300 {
		msg = msg[:300] + "…"
	}
	return msg
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(tags.ReplaceAllString(s, " ")), " ")
}

// eachEndpoint walks the catalog endpoints of a service on the configured
// interface, until f returns false.
func (s *Session) eachEndpoint(svc string, f func(region, url string) bool) {
	catalog, _ := s.current().Body["catalog"].([]any)
	for _, typ := range services[svc].types {
		for _, e := range catalog {
			entry, _ := e.(map[string]any)
			if entry["type"] != typ {
				continue
			}
			eps, _ := entry["endpoints"].([]any)
			for _, e := range eps {
				ep, _ := e.(map[string]any)
				if str(ep["interface"]) != s.Cfg.Interface {
					continue
				}
				region := str(ep["region_id"])
				if region == "" {
					region = str(ep["region"])
				}
				if !f(region, str(ep["url"])) {
					return
				}
			}
		}
	}
}

// Regions lists the regions with a compute or network endpoint.
func (s *Session) Regions() []string {
	seen := map[string]bool{}
	var out []string
	for _, svc := range []string{"compute", "network"} {
		s.eachEndpoint(svc, func(region, _ string) bool {
			if !seen[region] {
				seen[region] = true
				out = append(out, region)
			}
			return true
		})
	}
	sort.Strings(out)
	return out
}

// Endpoint returns the versioned base URL of a service in the current region.
func (s *Session) Endpoint(svc string) (string, error) {
	u := s.Cfg.Endpoints[svc]
	if u == "" {
		s.eachEndpoint(svc, func(region, url string) bool {
			if s.Cfg.Region == "" || region == s.Cfg.Region {
				u = url
			}
			return u == ""
		})
	}
	if u == "" {
		where := ""
		if s.Cfg.Region != "" {
			where = " in region " + s.Cfg.Region
		}
		return "", fmt.Errorf("no %s %s endpoint%s", s.Cfg.Interface, svc, where)
	}
	u = strings.TrimRight(u, "/")
	if v := services[svc]; !v.version.MatchString(u) {
		u += v.suffix
	}
	return u, nil
}

// WithRegion returns a session on another region with the same token.
func (s *Session) WithRegion(region string) *Session {
	cfg := *s.Cfg
	cfg.Region = region
	return &Session{Cfg: &cfg, UseCache: s.UseCache, Notify: s.Notify, http: s.http, tok: s.current()}
}
