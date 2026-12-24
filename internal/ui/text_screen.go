package ui

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"gopkg.in/yaml.v3"

	"github.com/AntoninRuan/os_tui/internal/resource"
)

// textScreen shows scrollable text: a described object, an action's output or
// the activity history.
type textScreen struct {
	heading string
	content func(m *Model) []string

	// Set when an object is described.
	kind *resource.Kind
	obj  resource.Object
	yaml bool
	gone bool
	// reload runs the action again to update its output.
	reload *task
	// copyText is what the copy key takes when no object is described.
	copyText string

	offset, page, total int
	tail                bool
	search              input
	searching           bool
	hits                []int
}

// newDescribe shows an object of the collection key, and follows its changes.
func newDescribe(k *resource.Kind, o resource.Object, key string, yaml bool) *textScreen {
	t := &textScreen{heading: k.NameOf(o), kind: k, obj: o, yaml: yaml}
	t.content = func(m *Model) []string {
		if cur, ok := m.Lookup(key, k.IDOf(o)); ok {
			t.obj, t.gone = cur, false
		} else if c := m.coll(key); !c.at.IsZero() && c.err == nil {
			t.gone = true
		}
		if t.yaml {
			return yamlLines(t.obj)
		}
		return describe(m, k, t.obj)
	}
	return t
}

// shows names the kinds a described object depends on.
func (t *textScreen) shows(m *Model) []string {
	out := []string{t.kind.Name}
	for _, l := range m.links(t.kind) {
		out = append(out, l.Kind)
	}
	return out
}

func (m *Model) openDescribe(k *resource.Kind, o resource.Object, yaml bool) tea.Cmd {
	key := k.Name
	if l := m.list(); l != nil && l.kind == k {
		key = l.key()
	}
	t := newDescribe(k, o, key, yaml)
	m.stack = append(m.stack, t)
	return tea.Batch(m.show(), m.loadOlder(refsMaxAge, t.shows(m)...))
}

func newOutput(heading, text string) *textScreen {
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		lines = append(lines, resource.Clean(strings.ReplaceAll(l, "\t", "    ")))
	}
	return &textScreen{heading: heading, content: func(*Model) []string { return lines }, tail: true}
}

func newActivity() *textScreen {
	return &textScreen{heading: "Activity", tail: true, content: func(m *Model) []string {
		var out []string
		for _, e := range m.logs {
			out = append(out, e.wrap(m.w-sidebarWidth-8)...)
		}
		return out
	}}
}

func describe(m *Model, k *resource.Kind, o resource.Object) []string {
	line := func(label, value string) string { return "  " + keyStyle.Render(pad(label, 14)) + " " + value }
	out := []string{line("ID", k.IDOf(o))}
	for _, c := range k.Columns {
		v := c.Value(o, m)
		if v == "" {
			continue
		}
		if c.Status {
			h := healthOf(v)
			v = h.style().Render(h.glyph() + " " + v)
		}
		out = append(out, line(c.Title, v))
	}
	if links := m.links(k); len(links) > 0 {
		out = append(out, "", headStyle.Render("  RELATED")+dimStyle.Render("  (f)"))
		for _, ln := range links {
			child := resource.ByName(ln.Kind)
			c := m.coll(child.Key(o))
			if child.PathOf != nil && c.at.IsZero() {
				out = append(out, line(ln.Label, dimStyle.Render("press f to list")))
				continue
			}
			if c.at.IsZero() {
				out = append(out, line(ln.Label, dimStyle.Render("loading…")))
				continue
			}
			var names []string
			for _, x := range c.items {
				if ln.Match == nil || ln.Match(o, x) {
					names = append(names, resource.ByName(ln.Kind).NameOf(x))
				}
			}
			out = append(out, line(ln.Label, dimStyle.Render(fmt.Sprintf("%d  ", len(names)))+strings.Join(names, " ")))
		}
	}
	out = append(out, "", headStyle.Render("  ATTRIBUTES"))
	for _, l := range yamlLines(o) {
		out = append(out, "  "+l)
	}
	return out
}

var yamlKey = regexp.MustCompile(`^(\s*(?:- )*)([^\s'"][^\s]*|"[^"]*"|'[^']*'):( .*)?$`)

func yamlLines(o resource.Object) []string {
	shown := maps.Clone(o)
	delete(shown, resource.CollectionPath)
	data, err := yaml.Marshal(numbers(map[string]any(shown)))
	if err != nil {
		return []string{badStyle.Render(err.Error())}
	}
	var out []string
	for _, l := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		l = resource.Clean(l)
		if p := yamlKey.FindStringSubmatch(l); p != nil {
			l = p[1] + keyStyle.Render(p[2]) + ":" + p[3]
		}
		out = append(out, l)
	}
	return out
}

// numbers turns the json.Number of an object into YAML numbers.
func numbers(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[k] = numbers(x)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = numbers(x)
		}
		return out
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n
		}
		if f, err := v.Float64(); err == nil && !math.IsInf(f, 0) {
			return f
		}
		return v.String()
	}
	return v
}

func (t *textScreen) ctx() keyContext {
	if t.searching {
		return ctxInput
	}
	return ctxText
}

func (t *textScreen) capturing() bool     { return t.searching }
func (t *textScreen) title(*Model) string { return t.heading }

func (t *textScreen) handle(m *Model, k tea.KeyMsg) (tea.Cmd, bool) {
	if t.searching {
		switch lookup(ctxInput, k) {
		case cmdOpen:
			t.searching = false
			t.nextHit(0, 1)
		case cmdBack:
			t.searching, t.search = false, input{}
		default:
			t.search.edit(k)
		}
		return nil, true
	}
	if t.reload != nil && lookup(ctxGlobal, k) == cmdRefresh {
		again := *t.reload
		again.replace = t
		return m.do(again), true
	}
	c := lookup(ctxText, k)
	if to, ok := motion(c, t.offset, t.page, t.total); ok {
		last := max(0, t.total-t.page)
		t.offset = min(to, last)
		t.tail = t.tail && t.offset == last
		return nil, true
	}
	switch c {
	case cmdFilter:
		t.searching, t.tail, t.search = true, false, input{}
	case cmdNextMatch:
		t.nextHit(1, 1)
	case cmdPrevMatch:
		t.nextHit(-1, -1)
	case cmdBack:
		if len(t.search.text) > 0 {
			t.search = input{}
			return nil, true
		}
		return m.back(), true
	case cmdYAML:
		if t.kind != nil {
			t.yaml, t.offset = !t.yaml, 0
		}
	case cmdCopy:
		if t.kind != nil {
			m.copy(t.kind.IDOf(t.obj))
		} else if t.copyText != "" {
			m.copy(t.copyText)
		}
	case cmdActions:
		if t.kind != nil {
			return m.openActions(t.kind, []resource.Object{t.obj}), true
		}
	case cmdLinks:
		if t.kind != nil {
			return m.openLinks(t.kind, t.obj), true
		}
	default:
		return nil, false
	}
	return nil, true
}

// nextHit moves to the closest match from the current line plus from.
func (t *textScreen) nextHit(from, dir int) {
	best := -1
	for _, h := range t.hits {
		if dir > 0 && h >= t.offset+from && best < 0 {
			best = h
		}
		if dir < 0 && h <= t.offset+from {
			best = h
		}
	}
	if best >= 0 {
		t.offset = best
		t.tail = false
	}
}

func (t *textScreen) view(m *Model, w, h int) string {
	title := titleStyle.Render(" " + m.breadcrumb())
	if t.yaml {
		title += dimStyle.Render("  yaml")
	}
	if t.searching {
		title += dimStyle.Render("  search: ") + t.search.view(30)
	}
	var body []string
	text := t.content(m)
	if t.gone {
		title += badStyle.Render("  ✘ deleted")
	}
	for _, l := range text {
		body = append(body, strings.Split(ansi.Hardwrap(l, max(1, w-2), true), "\n")...)
	}
	term := strings.ToLower(t.search.String())
	t.hits = nil
	for i, l := range body {
		if term != "" && strings.Contains(strings.ToLower(ansi.Strip(l)), term) {
			t.hits = append(t.hits, i)
		}
	}
	if term != "" && !t.searching {
		title += dimStyle.Render("  search: ") + busyStyle.Render(fmt.Sprintf("%s (%d)", t.search.String(), len(t.hits)))
	}
	t.page, t.total = max(1, h-1), len(body)
	last := max(0, t.total-t.page)
	if t.tail {
		t.offset = last
	}
	t.offset = clamp(t.offset, 0, last)
	bar := scrollbar(t.page, t.total, t.offset)
	lines := []string{truncate(title, w)}
	for i := t.offset; i < min(t.total, t.offset+t.page); i++ {
		lines = append(lines, pad(" "+highlight(body[i], term), w-1)+bar[i-t.offset])
	}
	return fit(lines, h)
}

func highlight(l, term string) string {
	if term == "" {
		return l
	}
	plain := ansi.Strip(l)
	low := strings.ToLower(plain)
	if len(low) != len(plain) || !strings.Contains(low, term) {
		return l
	}
	var b strings.Builder
	for {
		i := strings.Index(low, term)
		if i < 0 {
			return b.String() + plain
		}
		b.WriteString(plain[:i] + matchStyle.Render(plain[i:i+len(term)]))
		plain, low = plain[i+len(term):], low[i+len(term):]
	}
}

func (e logEntry) wrap(w int) []string {
	style := lipgloss.NewStyle()
	if e.err {
		style = badStyle
	}
	var out []string
	for i, l := range strings.Split(ansi.Wrap(e.text, max(10, w-11), ""), "\n") {
		stamp := strings.Repeat(" ", 8)
		if i == 0 {
			stamp = e.at.Format("15:04:05")
		}
		out = append(out, " "+dimStyle.Render(stamp)+" "+style.Render(l))
	}
	return out
}
