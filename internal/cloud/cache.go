package cloud

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The token lives in the kernel keyring only (memory, dropped by the kernel on
// expiry). Its body, i.e. the catalog, is too big for it and goes to a file.
// Without a keyring there is no cache: the token is never written to disk.

// Replaced by the tests.
var saveKey, loadKey = keyringSave, keyringLoad

type secretPart struct {
	Token   string            `json:"token"`
	Headers map[string]string `json:"headers,omitempty"`
}

type filePart struct {
	Check   string    `json:"check"`
	Expires time.Time `json:"expires"`
	Body    obj       `json:"body"`
}

func cacheDir() (string, error) {
	d, err := os.UserCacheDir()
	return filepath.Join(d, "ostui"), err
}

func isSecret(key string) bool {
	for _, w := range []string{"secret", "password", "passcode", "token"} {
		if strings.Contains(key, w) {
			return true
		}
	}
	return false
}

// cacheName identifies the user and scope. Secrets stay out of it: they could
// be guessed from the hash.
func (s *Session) cacheName() string {
	var keys []string
	for k := range s.Cfg.Auth {
		if !isSecret(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00", s.Cfg.AuthType)
	for _, k := range keys {
		fmt.Fprintf(h, "%s=%s\x00", k, s.Cfg.Auth[k])
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// secretCheck ties the cached token to the secrets it was obtained with, so
// that changing a password invalidates it. Keyed by the token, it leaks nothing.
func (s *Session) secretCheck(tok string) string {
	h := hmac.New(sha256.New, []byte(tok))
	for _, k := range []string{"password", "passcode", "application_credential_secret", "token"} {
		fmt.Fprintf(h, "%s\x00", s.Cfg.Auth[k])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Session) loadToken() (token, bool) {
	dir, err := cacheDir()
	if err != nil {
		return token{}, false
	}
	name := s.cacheName()
	data, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return token{}, false
	}
	var f filePart
	if json.Unmarshal(data, &f) != nil || time.Until(f.Expires) < 2*time.Minute {
		return token{}, false
	}
	raw, err := loadKey("ostui:" + name)
	if err != nil {
		return token{}, false
	}
	var sec secretPart
	if json.Unmarshal(raw, &sec) != nil || sec.Token == "" {
		return token{}, false
	}
	prompted := s.Cfg.AuthType == "password" && s.Cfg.Auth["password"] == ""
	if !prompted && !hmac.Equal([]byte(f.Check), []byte(s.secretCheck(sec.Token))) {
		return token{}, false
	}
	return token{ID: sec.Token, Headers: sec.Headers, Body: f.Body, Expires: f.Expires, Cached: true}, true
}

func (s *Session) saveToken(t token) {
	dir, err := cacheDir()
	ttl := time.Until(t.Expires)
	if err != nil || ttl <= 0 {
		return
	}
	sec, err := json.Marshal(secretPart{t.ID, t.Headers})
	if err != nil {
		return
	}
	data, err := json.Marshal(filePart{s.secretCheck(t.ID), t.Expires, t.Body})
	if err != nil {
		return
	}
	name := s.cacheName()
	if saveKey("ostui:"+name, sec, ttl) != nil || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(data)
	if tmp.Close() == nil && werr == nil {
		os.Rename(tmp.Name(), filepath.Join(dir, name+".json"))
	}
}
