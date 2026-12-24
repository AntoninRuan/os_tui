package resource

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

type FieldType int

const (
	Input FieldType = iota
	Bool
	Select
	Multi
)

type Field struct {
	Key, Label, Help string
	Type             FieldType
	Required         bool
	// Admin fields are shown to administrators only.
	Admin bool
	// Secret fields are masked.
	Secret  bool
	Default string
	// Kind feeds a Select or Multi with the objects of a kind; Options with
	// fixed values.
	Kind    string
	Options []string
	Filter  func(Object) bool
	// Hint is shown next to each choice.
	Hint     func(Object) string
	Visible  func(Values) bool
	Validate func(string) error
}

type Form struct {
	Title  string
	Fields []Field
	Submit func(Values) (Request, error)
	// CLI gives the equivalent openstack commands.
	CLI func(Values, Namer) []*Command
}

// Values are the form values by field key; a Multi is comma-separated.
type Values map[string]string

func (v Values) Bool(k string) bool { return v[k] == "true" }

func (v Values) List(k string) []string {
	var out []string
	for _, s := range strings.Split(v[k], ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (v Values) Int(k string) int {
	n, _ := strconv.Atoi(v[k])
	return n
}

// Check validates the visible fields and returns the errors by key.
func (f *Form) Check(v Values) map[string]error {
	errs := map[string]error{}
	for _, fd := range f.Fields {
		if fd.Visible != nil && !fd.Visible(v) {
			continue
		}
		val := strings.TrimSpace(v[fd.Key])
		switch {
		case val == "" && fd.Required:
			errs[fd.Key] = fmt.Errorf("required")
		case val != "" && fd.Validate != nil:
			if err := fd.Validate(val); err != nil {
				errs[fd.Key] = err
			}
		}
	}
	return errs
}

// Build validates and submits. Hidden fields are dropped first.
func (f *Form) Build(v Values) (Request, map[string]error, error) {
	if errs := f.Check(v); len(errs) > 0 {
		return Request{}, errs, nil
	}
	r, err := f.Submit(f.visible(v))
	return r, nil, err
}

// Commands gives the CLI equivalent of valid values.
func (f *Form) Commands(v Values, n Namer) []*Command { return f.CLI(f.visible(v), n) }

func (f *Form) visible(v Values) Values {
	clean := Values{}
	for _, fd := range f.Fields {
		if fd.Visible == nil || fd.Visible(v) {
			clean[fd.Key] = strings.TrimSpace(v[fd.Key])
		}
	}
	return clean
}

func intBetween(lo, hi int) func(string) error {
	return func(s string) error {
		if n, err := strconv.Atoi(s); err != nil || n < lo || n > hi {
			return fmt.Errorf("expected a number between %d and %d", lo, hi)
		}
		return nil
	}
}

func isCIDR(s string) error {
	p, err := netip.ParsePrefix(s)
	if err != nil {
		return fmt.Errorf("expected a CIDR like 10.0.0.0/24")
	}
	if p != p.Masked() {
		return fmt.Errorf("host bits are set: did you mean %s?", p.Masked())
	}
	return nil
}

func isIP(s string) error {
	if _, err := netip.ParseAddr(s); err != nil {
		return fmt.Errorf("expected an IP address")
	}
	return nil
}

func each(check func(string) error) func(string) error {
	return func(s string) error {
		for _, v := range (Values{"": s}).List("") {
			if err := check(v); err != nil {
				return fmt.Errorf("%s: %w", v, err)
			}
		}
		return nil
	}
}

func isPool(s string) error {
	a, b, ok := strings.Cut(s, "-")
	if !ok || isIP(strings.TrimSpace(a)) != nil || isIP(strings.TrimSpace(b)) != nil {
		return fmt.Errorf("expected first-last addresses")
	}
	return nil
}

func when(key, value string) func(Values) bool {
	return func(v Values) bool { return v[key] == value }
}

func nonEmpty(key string) func(Values) bool {
	return func(v Values) bool { return strings.TrimSpace(v[key]) != "" }
}

// set copies the non-empty values into a request body: keys are pairs of body
// key and form key.
func set(body map[string]any, v Values, keys ...string) {
	for i := 0; i+1 < len(keys); i += 2 {
		if v[keys[i+1]] != "" {
			body[keys[i]] = v[keys[i+1]]
		}
	}
}

func post(svc, path, key string, body map[string]any) Request {
	return Request{Method: "POST", Service: svc, Path: path, Body: map[string]any{key: body}}
}

// Map reads comma-separated key=value pairs.
func (v Values) Map(k string) map[string]any {
	out := map[string]any{}
	for _, p := range v.List(k) {
		a, b, _ := strings.Cut(p, "=")
		out[strings.TrimSpace(a)] = strings.TrimSpace(b)
	}
	return out
}

func isKeyValue(s string) error {
	if k, _, ok := strings.Cut(s, "="); !ok || strings.TrimSpace(k) == "" {
		return fmt.Errorf("expected key=value")
	}
	return nil
}

// flat is a creation whose body is not nested under a key.
func flat(svc, path string, b body) Request {
	return Request{Method: "POST", Service: svc, Path: path, Body: b}
}

// ownerField lets an administrator create a resource for another project.
var ownerField = Field{Key: "project", Label: "Project", Type: Select, Kind: "project", Admin: true,
	Help: "Admin: owner of the resource. Empty: the current project."}

// single is a form sending one request, with one equivalent command.
func single(title string, fields []Field, cli func(Values, Namer) *Command, submit func(Values) Request) *Form {
	return &Form{Title: title, Fields: fields, CLI: oneCommand(cli),
		Submit: func(v Values) (Request, error) { return submit(v), nil }}
}

func choose(key, label string, options ...string) Field {
	return Field{Key: key, Label: label, Type: Select, Options: options, Required: true}
}

func pick(key, label, kind string) Field {
	return Field{Key: key, Label: label, Type: Select, Kind: kind, Required: true}
}
