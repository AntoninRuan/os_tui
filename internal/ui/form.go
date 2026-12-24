package ui

import (
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/AntoninRuan/os_tui/internal/resource"
)

type formScreen struct {
	form    *resource.Form
	kind    *resource.Kind
	inputs  map[string]*input
	cursor  int
	offset  int
	errs    map[string]error
	err     error
	dirty   bool
	sending bool
	// insert is the vim mode; it only matters on text fields.
	insert bool
	submit func(*Model, resource.Values) tea.Cmd
}

func newForm(k *resource.Kind, f *resource.Form, prefill map[string]string) *formScreen {
	s := &formScreen{form: f, kind: k, inputs: map[string]*input{}, insert: true}
	for _, fd := range f.Fields {
		v := fd.Default
		if p, ok := prefill[fd.Key]; ok {
			v = p
		}
		if fd.Type == resource.Bool && v == "" {
			v = "false"
		}
		in := newInput(v)
		in.secret = fd.Secret
		s.inputs[fd.Key] = &in
	}
	return s
}

func (m *Model) openForm(f *formScreen) tea.Cmd {
	f.form.Fields = slices.DeleteFunc(f.form.Fields, func(fd resource.Field) bool { return fd.Admin && !m.admin() })
	m.stack = append(m.stack, f)
	var kinds []string
	for _, fd := range f.form.Fields {
		if fd.Kind != "" && !slices.Contains(kinds, fd.Kind) {
			kinds = append(kinds, fd.Kind)
		}
	}
	return m.loadOlder(30*time.Second, kinds...)
}

func (m *Model) openCreate(l *listScreen) tea.Cmd {
	var form *resource.Form
	switch {
	case l.kind.CreateIn != nil && l.scope != nil:
		form = l.kind.CreateIn(l.scope.obj)
	case l.kind.Create != nil:
		form = l.kind.Create()
	default:
		m.logErr("%s cannot be created from here", strings.ToLower(l.kind.Title))
		return nil
	}
	if !m.connected || m.refuseReadOnly() {
		return nil
	}
	var prefill map[string]string
	if l.scope != nil && l.scope.link.Prefill != nil {
		prefill = l.scope.link.Prefill(l.scope.obj)
	}
	f := newForm(l.kind, form, prefill)
	f.submit = func(m *Model, v resource.Values) tea.Cmd {
		label := "create " + l.kind.Name
		if v["name"] != "" {
			label += " " + v["name"]
		}
		return f.run(m, v, task{label: label, kind: l.kind, createKey: l.kind.CreateKey})
	}
	return m.openForm(f)
}

// run builds the request of the form and sends it as t.
func (f *formScreen) run(m *Model, v resource.Values, t task) tea.Cmd {
	req, errs, err := f.form.Build(v)
	f.errs, f.err = errs, err
	if len(errs) > 0 || err != nil {
		f.focusError()
		return nil
	}
	t.req, t.form = req, f
	cmd := m.do(t)
	f.sending = cmd != nil
	return cmd
}

func (f *formScreen) focusError() {
	for i, fd := range f.fields() {
		if f.errs[fd.Key] != nil {
			f.cursor = i
			return
		}
	}
}

func (f *formScreen) values() resource.Values {
	v := resource.Values{}
	for k, in := range f.inputs {
		v[k] = in.String()
	}
	return v
}

func (f *formScreen) fields() []resource.Field {
	v := f.values()
	var out []resource.Field
	for _, fd := range f.form.Fields {
		if fd.Visible == nil || fd.Visible(v) {
			out = append(out, fd)
		}
	}
	return out
}

func (f *formScreen) ctx() keyContext {
	fields := f.fields()
	if f.insert && fields[clamp(f.cursor, 0, len(fields)-1)].Type == resource.Input {
		return ctxFormInsert
	}
	return ctxForm
}

func (f *formScreen) capturing() bool     { return true }
func (f *formScreen) title(*Model) string { return f.form.Title }

func (f *formScreen) set(key, value string) {
	in := newInput(value)
	in.secret = f.inputs[key].secret
	f.inputs[key] = &in
	f.dirty = true
	delete(f.errs, key)
}

func (f *formScreen) handle(m *Model, k tea.KeyMsg) (tea.Cmd, bool) {
	fields := f.fields()
	f.cursor = clamp(f.cursor, 0, len(fields)-1)
	fd := fields[f.cursor]
	ctx := f.ctx()
	c := lookup(ctx, k)
	// Letters move in normal mode: they must not type in the next text field.
	if ctx == ctxForm && k.Type == tea.KeyRunes && c != none {
		f.insert = false
	}
	switch c {
	case cmdNormal:
		f.insert = false
	case cmdTop:
		f.cursor = 0
	case cmdBottom:
		f.cursor = len(fields) - 1
	case cmdNext:
		f.cursor = (f.cursor + 1) % len(fields)
	case cmdPrev:
		f.cursor = (f.cursor + len(fields) - 1) % len(fields)
	case cmdClear:
		if fd.Type != resource.Bool {
			f.set(fd.Key, "")
		}
	case cmdOpen:
		switch fd.Type {
		case resource.Select, resource.Multi:
			f.choose(m, fd)
		case resource.Bool:
			f.toggle(fd)
		default:
			f.insert = true
		}
	case cmdPreview:
		f.preview(m)
	case cmdSubmit:
		if f.sending {
			return nil, true
		}
		if f.errs = f.form.Check(f.values()); len(f.errs) > 0 {
			f.focusError()
			return nil, true
		}
		return f.submit(m, f.values()), true
	case cmdBack:
		if !f.dirty {
			return m.back(), true
		}
		m.modals = append(m.modals, &confirmScreen{heading: "Discard this form?", yes: func(m *Model) tea.Cmd { return m.back() }})
	default:
		if ctx == ctxFormInsert {
			before := f.inputs[fd.Key].String()
			f.inputs[fd.Key].edit(k)
			if f.inputs[fd.Key].String() != before {
				f.dirty = true
				delete(f.errs, fd.Key)
			}
		}
	}
	return nil, true
}

func (f *formScreen) toggle(fd resource.Field) {
	f.set(fd.Key, map[string]string{"true": "false", "false": "true"}[f.inputs[fd.Key].String()])
}

func (f *formScreen) choose(m *Model, fd resource.Field) {
	items := fixed(fd.Options)
	if fd.Kind != "" {
		items = func(m *Model) ([]choice, string) {
			k := resource.ByName(fd.Kind)
			c := m.coll(fd.Kind)
			var out []choice
			for _, o := range c.items {
				if fd.Filter != nil && !fd.Filter(o) {
					continue
				}
				ch := choice{id: k.IDOf(o), label: k.NameOf(o)}
				if fd.Hint != nil {
					ch.hint = fd.Hint(o)
				}
				out = append(out, ch)
			}
			slices.SortStableFunc(out, func(a, b choice) int { return compare(a.label, b.label) })
			switch {
			case c.err != nil:
				return out, c.err.Error()
			case c.at.IsZero():
				return out, "loading…"
			}
			return out, ""
		}
	}
	p := newPicker(fd.Label, items, func(m *Model, ids []string) tea.Cmd {
		f.set(fd.Key, strings.Join(ids, ","))
		return nil
	})
	p.free = fd.Kind != ""
	cur := f.values().List(fd.Key)
	if fd.Type == resource.Multi {
		p.multi, p.marks = true, cur
	} else if len(cur) > 0 {
		p.want = cur[0]
	}
	m.modals = append(m.modals, p)
}

func (f *formScreen) preview(m *Model) {
	if f.form.CLI == nil {
		return
	}
	if f.errs = f.form.Check(f.values()); len(f.errs) > 0 {
		f.focusError()
		return
	}
	var global, cmds []string
	if n := m.sess.Cfg.Name; n != "" {
		global = append(global, "--os-cloud", n)
	}
	if r := m.sess.Cfg.Region; r != "" {
		global = append(global, "--os-region-name", r)
	}
	name := func(kind, id string) string { return resource.ByName(kind).CLIName(id, m.coll(kind).items) }
	for _, c := range f.form.Commands(f.values(), name) {
		cmds = append(cmds, c.Render(global...))
	}
	text := strings.Join(cmds, "\n")
	out := newOutput("CLI", text)
	out.tail, out.copyText = false, text
	m.stack = append(m.stack, out)
}

func (f *formScreen) display(m *Model, fd resource.Field, w int, focused bool) string {
	in := f.inputs[fd.Key]
	switch fd.Type {
	case resource.Bool:
		if in.String() == "true" {
			return glyphs.on + " yes"
		}
		return glyphs.off + " no"
	case resource.Select, resource.Multi:
		var names []string
		for _, id := range f.values().List(fd.Key) {
			if fd.Kind != "" {
				id = resource.Name(m, fd.Kind, id)
			}
			names = append(names, id)
		}
		v := strings.Join(names, ", ")
		if v == "" {
			v = dimStyle.Render("choose…")
		}
		return truncate(v, w-2) + dimStyle.Render(" "+glyphs.choose)
	}
	if focused {
		return in.view(w)
	}
	shown := *in
	shown.cursor = len(shown.text)
	if shown.secret {
		return strings.Repeat("•", len(shown.text))
	}
	return truncate(in.String(), w)
}

func (f *formScreen) view(m *Model, w, h int) string {
	fields := f.fields()
	f.cursor = clamp(f.cursor, 0, len(fields)-1)
	mode := "  normal"
	if f.ctx() == ctxFormInsert {
		mode = "  insert"
	}
	lines := []string{truncate(titleStyle.Render(" "+m.breadcrumb())+dimStyle.Render(mode), w), ""}
	page := max(1, h-5)
	f.offset = scrollTo(f.cursor, f.offset, page, len(fields))
	valueW := max(10, w-labelWidth-6)
	for i := f.offset; i < min(len(fields), f.offset+page); i++ {
		fd := fields[i]
		label := pad(fd.Label, labelWidth)
		req := " "
		if fd.Required {
			req = badStyle.Render(glyphs.required)
		}
		pointer := "  "
		if i == f.cursor {
			pointer, label = keyStyle.Render("▸ "), keyStyle.Render(label)
		}
		v := f.display(m, fd, valueW, i == f.cursor && f.ctx() == ctxFormInsert)
		if err := f.errs[fd.Key]; err != nil {
			v = truncate(v, max(8, valueW-lipgloss.Width(err.Error())-3)) + badStyle.Render("  "+glyphs.bad+" "+err.Error())
		}
		lines = append(lines, truncate(" "+pointer+req+label+" "+v, w))
	}
	bottom := dimStyle.Render("   " + fields[f.cursor].Help)
	switch {
	case f.sending:
		bottom = busyStyle.Render("   " + glyphs.busy + " sending…")
	case f.err != nil:
		bottom = badStyle.Render("   " + glyphs.bad + " " + resource.Clean(f.err.Error()))
	}
	wrapped := strings.Split(lipgloss.NewStyle().Width(w-2).Render(bottom), "\n")
	return fit(append(append(lines, ""), wrapped...), h)
}
