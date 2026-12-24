// Package resource declares the OpenStack resource kinds: how to list, show,
// create and act on them. It knows nothing about the terminal.
package resource

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Object is a resource as returned by its API.
type Object map[string]any

func (o Object) Get(path string) any {
	var cur any = map[string]any(o)
	for _, k := range strings.Split(path, ".") {
		m, _ := cur.(map[string]any)
		cur = m[k]
	}
	return cur
}

func (o Object) Str(path string) string { return Text(o.Get(path)) }

func (o Object) List(path string) []any {
	l, _ := o.Get(path).([]any)
	return l
}

func (o Object) Objects(path string) []Object {
	var out []Object
	for _, v := range o.List(path) {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// Text renders a scalar, without the control characters that could drive the
// terminal.
func Text(v any) string {
	if v == nil {
		return ""
	}
	return Clean(fmt.Sprint(v))
}

func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			return ' '
		}
		return r
	}, ansi.Strip(s))
}

// Resolver looks up already loaded objects of other kinds.
type Resolver interface {
	Lookup(kind, id string) (Object, bool)
}

// Name is the display name of an object: its ID when it is not loaded.
func Name(r Resolver, kind, id string) string {
	if id == "" {
		return ""
	}
	if o, ok := r.Lookup(kind, id); ok {
		return ByName(kind).NameOf(o)
	}
	return id
}

type Column struct {
	Title string
	Value func(Object, Resolver) string
	// Sort overrides the displayed value as the sort key.
	Sort func(Object) string
	// Ref is the kind Value looks up; it gets loaded along.
	Ref string
	// Status colours the cell by the health of the value.
	Status bool
	// Detail hides the column from tables: it only shows in the describe view.
	Detail bool
}

// Link goes from an object to the related objects of another kind.
type Link struct {
	Label string
	Kind  string
	Match func(parent, child Object) bool
	// Prefill gives form values for a resource created from the linked list.
	Prefill func(parent Object) map[string]string
}

type Action struct {
	Key     string
	Label   string
	Confirm bool
	Danger  bool
	Enabled func(Object) bool
	Request func(Object) Request
	// Form asks for parameters first; Request is unused then.
	Form func(Object) *Form
	// Output turns the answer into text to show.
	Output func(Object) string
}

// Request is one API call. Next chains another one using the answer.
type Request struct {
	Method, Service, Path string
	Body                  map[string]any
	Next                  func(Object) *Request
}

type Kind struct {
	Name    string
	Title   string
	Aliases []string
	Group   string
	// Hidden kinds only feed the forms.
	Hidden bool

	Service string
	Path    string
	// ListPath is Path unless set, e.g. "/servers/detail".
	ListPath string
	ListKey  string
	Query    url.Values
	// AllProjects is the query listing the resources of every project.
	AllProjects url.Values
	// Unwrap is the key each listed item is nested under.
	Unwrap  string
	IDKey   string
	NameKey string

	Columns []Column
	Links   []Link
	// Open is the label of the link the enter key follows; empty: describe.
	Open    string
	Actions []Action
	Create  func() *Form
	// CreateKey is where the created object is in the answer.
	CreateKey string
	Deletable bool
	// Touches lists the kinds a change of this one also changes.
	Touches []string
}

func (k *Kind) IDOf(o Object) string {
	if k.IDKey != "" {
		return o.Str(k.IDKey)
	}
	return o.Str("id")
}

func (k *Kind) NameOf(o Object) string {
	if n := k.rawName(o); n != "" {
		return n
	}
	id := k.IDOf(o)
	return "(" + id[:min(8, len(id))] + ")"
}

func (k *Kind) rawName(o Object) string {
	key := k.NameKey
	if key == "" {
		key = "name"
	}
	return strings.TrimSpace(o.Str(key))
}

func (k *Kind) DeleteRequest(o Object) Request {
	return Request{Method: "DELETE", Service: k.Service, Path: k.Path + "/" + url.PathEscape(k.IDOf(o))}
}

// Refs lists the kinds needed to display this one.
func (k *Kind) Refs() []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range k.Columns {
		if c.Ref != "" && !seen[c.Ref] {
			seen[c.Ref] = true
			out = append(out, c.Ref)
		}
	}
	return out
}

// Kinds is in sidebar order.
var Kinds []*Kind

func init() {
	Kinds = append(Kinds, computeKinds()...)
	Kinds = append(Kinds, networkKinds()...)
	Kinds = append(Kinds, storageKinds()...)
}

func ByName(name string) *Kind {
	for _, k := range Kinds {
		if k.Name == name {
			return k
		}
	}
	return nil
}

// Find resolves what the user typed: a name, a title or an alias.
func Find(s string) *Kind {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, k := range Kinds {
		if k.Hidden {
			continue
		}
		for _, n := range append([]string{k.Name, strings.ToLower(k.Title)}, k.Aliases...) {
			if n == s {
				return k
			}
		}
	}
	return nil
}

// Column helpers.

func attr(title, path string) Column {
	return Column{Title: title, Value: func(o Object, _ Resolver) string { return o.Str(path) }}
}

func status(path string) Column {
	c := attr("STATUS", path)
	c.Status = true
	return c
}

func detail(title, path string) Column {
	c := attr(title, path)
	c.Detail = true
	return c
}

func ref(title, path, kind string) Column {
	return Column{Title: title, Ref: kind,
		Value: func(o Object, r Resolver) string { return Name(r, kind, o.Str(path)) }}
}

func name(kind func() *Kind) Column {
	return Column{Title: "NAME", Value: func(o Object, _ Resolver) string { return kind().NameOf(o) }}
}

func nameOf(kind string) Column {
	return name(func() *Kind { return ByName(kind) })
}

func yesNo(title, path string) Column {
	return Column{Title: title, Value: func(o Object, _ Resolver) string {
		if b, _ := o.Get(path).(bool); b || strings.EqualFold(o.Str(path), "true") {
			return "yes"
		}
		return "no"
	}}
}

func age(path string) Column {
	return Column{Title: "AGE",
		Value: func(o Object, _ Resolver) string { return Age(o.Str(path), time.Now()) },
		// Newest first, like the displayed duration.
		Sort: func(o Object) string {
			t, ok := parseTime(o.Str(path))
			if !ok {
				return ""
			}
			return fmt.Sprint(time.Now().Unix() - t.Unix())
		}}
}

func size(title, path string) Column {
	return Column{Title: title,
		Value: func(o Object, _ Resolver) string { return Bytes(o.Str(path)) },
		Sort:  func(o Object) string { return o.Str(path) }}
}

func parseTime(s string) (time.Time, bool) {
	for _, l := range []string{time.RFC3339, "2006-01-02T15:04:05.999999", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func Age(s string, now time.Time) string {
	t, ok := parseTime(s)
	if !ok {
		return s
	}
	d := now.Sub(t)
	switch {
	case d < 0:
		return "0s"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func Bytes(s string) string {
	f, err := json.Number(s).Float64()
	if err != nil {
		return s
	}
	for _, u := range []string{"B", "KiB", "MiB", "GiB"} {
		if f < 1024 {
			return fmt.Sprintf("%.4g %s", f, u)
		}
		f /= 1024
	}
	return fmt.Sprintf("%.4g TiB", f)
}

func sameID(parentPath, childPath string) func(p, c Object) bool {
	return func(p, c Object) bool {
		v := p.Str(parentPath)
		return v != "" && v == c.Str(childPath)
	}
}

func mebibytes(s string) string {
	f, err := json.Number(s).Float64()
	if err != nil {
		return s
	}
	return Bytes(fmt.Sprint(int64(f * (1 << 20))))
}
