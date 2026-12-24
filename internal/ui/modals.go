package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/AntoninRuan/os_tui/internal/resource"
)

type choice struct{ id, label, hint string }

// pickerScreen chooses one item, or several when multi is set. marks keeps the
// marking order: the first network of a server is its first interface.
type pickerScreen struct {
	heading string
	// items returns the choices and a message about them (loading, error).
	items  func(*Model) ([]choice, string)
	done   func(*Model, []string) tea.Cmd
	multi  bool
	marks  []string
	filter input
	cursor int
	offset int
	page   int
	want   string
	// typing is the vim insert mode: keys go to the filter.
	typing bool
	// free accepts the typed text when nothing matches it: the list may be
	// forbidden, or incomplete.
	free bool
}

func newPicker(heading string, items func(*Model) ([]choice, string), done func(*Model, []string) tea.Cmd) *pickerScreen {
	return &pickerScreen{heading: heading, items: items, done: done, page: 10}
}

func fixed(values []string) func(*Model) ([]choice, string) {
	return func(*Model) ([]choice, string) {
		var out []choice
		for _, v := range values {
			out = append(out, choice{id: v, label: v})
		}
		return out, ""
	}
}

func (p *pickerScreen) ctx() keyContext {
	if p.typing {
		return ctxPickerInsert
	}
	return ctxPicker
}

func (p *pickerScreen) capturing() bool     { return true }
func (p *pickerScreen) title(*Model) string { return p.heading }

func (p *pickerScreen) visible(m *Model) ([]choice, string) {
	all, note := p.items(m)
	terms := strings.Fields(strings.ToLower(p.filter.String()))
	out := slices.DeleteFunc(all, func(c choice) bool {
		return !matches(strings.ToLower(c.label+" "+c.hint+" "+c.id), terms)
	})
	if typed := strings.TrimSpace(p.filter.String()); p.free && len(out) == 0 && typed != "" {
		out = append(out, choice{id: typed, label: typed, hint: "as typed"})
	}
	if i := slices.IndexFunc(out, func(c choice) bool { return c.id == p.want }); p.want != "" && i >= 0 {
		p.cursor, p.want = i, ""
	}
	p.cursor = clamp(p.cursor, 0, max(0, len(out)-1))
	return out, note
}

func (p *pickerScreen) handle(m *Model, k tea.KeyMsg) (tea.Cmd, bool) {
	items, _ := p.visible(m)
	c := lookup(p.ctx(), k)
	if to, ok := motion(c, p.cursor, p.page, len(items)); ok {
		p.cursor = to
		return nil, true
	}
	switch c {
	case cmdInsert:
		p.typing = true
	case cmdNormal:
		p.typing = false
	case cmdToggle:
		if p.multi && len(items) > 0 {
			id := items[p.cursor].id
			if i := slices.Index(p.marks, id); i >= 0 {
				p.marks = slices.Delete(p.marks, i, i+1)
			} else {
				p.marks = append(p.marks, id)
			}
			p.cursor = min(len(items)-1, p.cursor+1)
		}
	case cmdBack:
		m.closeModal()
	case cmdOpen:
		ids := p.marks
		if len(ids) == 0 {
			if len(items) == 0 {
				return nil, true
			}
			ids = []string{items[p.cursor].id}
		}
		m.closeModal()
		return p.done(m, ids), true
	default:
		if p.typing && p.filter.edit(k) {
			p.cursor = 0
		}
	}
	return nil, true
}

func (p *pickerScreen) view(m *Model, w, h int) string {
	items, note := p.visible(m)
	head := titleStyle.Render(p.heading)
	if p.typing {
		head += dimStyle.Render("  / ") + p.filter.view(w-lipgloss.Width(p.heading)-6)
	} else if len(p.filter.text) > 0 {
		head += dimStyle.Render("  / ") + p.filter.String()
	}
	head = truncate(head, w)
	lines := []string{head, ""}
	p.page = clamp(len(items), 1, max(1, min(h-4, 15)))
	p.offset = scrollTo(p.cursor, p.offset, p.page, len(items))
	bar := scrollbar(p.page, len(items), p.offset)
	labelW := 0
	for _, c := range items {
		labelW = max(labelW, lipgloss.Width(c.label))
	}
	labelW = min(labelW, w*2/3)
	for i := p.offset; i < min(len(items), p.offset+p.page); i++ {
		c := items[i]
		mark := " "
		if slices.Contains(p.marks, c.id) {
			mark = glyphs.marked
		}
		if i == p.cursor {
			lines = append(lines, cursorStyle.Render(pad(mark+" "+pad(c.label, labelW)+"  "+c.hint, w-1))+bar[i-p.offset])
			continue
		}
		lines = append(lines, pad(keyStyle.Render(mark)+" "+pad(c.label, labelW)+"  "+dimStyle.Render(c.hint), w-1)+bar[i-p.offset])
	}
	if note == "" && len(items) == 0 {
		note = "no choice"
	}
	if note != "" {
		lines = append(lines, dimStyle.Render(truncate(note, w)))
	}
	if p.multi {
		lines = append(lines, "", dimStyle.Render("space: mark several, in order"))
	}
	return strings.Join(lines, "\n")
}

type confirmScreen struct {
	heading string
	lines   []string
	danger  bool
	yes     func(*Model) tea.Cmd
}

func (c *confirmScreen) ctx() keyContext     { return ctxConfirm }
func (c *confirmScreen) capturing() bool     { return true }
func (c *confirmScreen) title(*Model) string { return c.heading }

func (c *confirmScreen) handle(m *Model, k tea.KeyMsg) (tea.Cmd, bool) {
	switch lookup(ctxConfirm, k) {
	case cmdYes:
		m.closeModal()
		return c.yes(m), true
	case cmdNo:
		m.closeModal()
	}
	return nil, true
}

func (c *confirmScreen) view(m *Model, w, h int) string {
	style := titleStyle
	if c.danger {
		style = badStyle.Bold(true)
	}
	lines := []string{style.Render(truncate(c.heading, w)), ""}
	room := max(1, h-6)
	for i, l := range c.lines {
		if i == room {
			lines = append(lines, dimStyle.Render(fmt.Sprintf("  … and %d more", len(c.lines)-i)))
			break
		}
		lines = append(lines, truncate("  "+l, w))
	}
	if len(c.lines) > 0 {
		lines = append(lines, "")
	}
	return strings.Join(append(lines, hint("y", "yes")+"   "+hint("n", "no")), "\n")
}

type helpScreen struct{ offset, page, total int }

func (s *helpScreen) ctx() keyContext     { return ctxHelp }
func (s *helpScreen) capturing() bool     { return true }
func (s *helpScreen) title(*Model) string { return "Help" }

func (s *helpScreen) handle(m *Model, k tea.KeyMsg) (tea.Cmd, bool) {
	c := lookup(ctxHelp, k)
	if to, ok := motion(c, s.offset, s.page, s.total); ok {
		s.offset = to
	} else if c == cmdBack {
		m.closeModal()
	}
	return nil, true
}

func (s *helpScreen) view(m *Model, w, h int) string {
	var lines []string
	add := func(title string, rows [][2]string) {
		lines = append(lines, headStyle.Render(title))
		for _, r := range rows {
			lines = append(lines, truncate("  "+keyStyle.Render(pad(r[0], 16))+" "+r[1], w))
		}
		lines = append(lines, "")
	}
	kind := m.kind()
	var rows [][2]string
	for _, a := range m.actions(kind) {
		key := a.Key
		if key == "" {
			key = "a, then choose"
		}
		rows = append(rows, [2]string{key, a.Label})
	}
	if rows != nil {
		add(kind.Title+" actions", rows)
	}
	for _, sec := range keymap {
		rows = nil
		for _, b := range sec.bindings {
			if b.desc == "" {
				continue
			}
			var keys []string
			for _, k := range b.keys {
				keys = append(keys, keyName(k))
			}
			rows = append(rows, [2]string{strings.Join(keys, " "), b.desc})
		}
		if rows != nil && sec.title != "" {
			add(sec.title, rows)
		}
	}
	rows = nil
	for _, k := range m.shownKinds() {
		rows = append(rows, [2]string{":" + k.Name, strings.Join(k.Aliases, " ")})
	}
	add("Kinds and aliases", rows)
	page := max(1, h-2)
	s.page, s.total = page, len(lines)
	s.offset = clamp(s.offset, 0, max(0, len(lines)-page))
	return strings.Join(lines[s.offset:min(len(lines), s.offset+page)], "\n")
}

// Flows on objects.

func names(k *resource.Kind, objs []resource.Object) []string {
	var out []string
	for _, o := range objs {
		out = append(out, k.NameOf(o)+dimStyle.Render("  "+k.IDOf(o)))
	}
	return out
}

func count(k *resource.Kind, n int) string {
	if n == 1 {
		return "this " + strings.TrimSuffix(strings.ToLower(k.Title), "s")
	}
	return fmt.Sprintf("these %d %s", n, strings.ToLower(k.Title))
}

func (m *Model) confirmDelete(k *resource.Kind, objs []resource.Object) tea.Cmd {
	if !k.Deletable {
		m.logErr("%s cannot be deleted from here", strings.ToLower(k.Title))
		return nil
	}
	if m.refuseReadOnly() {
		return nil
	}
	l := m.list()
	m.modals = append(m.modals, &confirmScreen{
		heading: "Delete " + count(k, len(objs)) + "?", lines: names(k, objs), danger: true,
		yes: func(m *Model) tea.Cmd {
			if l != nil {
				clear(l.marks)
			}
			var cmds []tea.Cmd
			for _, o := range objs {
				cmds = append(cmds, m.do(task{label: "delete " + k.Name + " " + k.NameOf(o), req: k.DeleteRequest(o), kind: k}))
			}
			return tea.Batch(cmds...)
		},
	})
	return nil
}

func enabled(a resource.Action, objs []resource.Object) []resource.Object {
	if a.Enabled == nil {
		return objs
	}
	var out []resource.Object
	for _, o := range objs {
		if a.Enabled(o) {
			out = append(out, o)
		}
	}
	return out
}

func (m *Model) openActions(k *resource.Kind, objs []resource.Object) tea.Cmd {
	var items []choice
	for _, a := range m.actions(k) {
		if len(enabled(a, objs)) > 0 {
			items = append(items, choice{id: a.Label, label: a.Label, hint: a.Key})
		}
	}
	if k.Deletable {
		items = append(items, choice{id: "delete", label: "delete", hint: "x"})
	}
	if items == nil {
		m.logErr("no action on %s", strings.ToLower(k.Title))
		return nil
	}
	heading := k.NameOf(objs[0])
	if len(objs) > 1 {
		heading = fmt.Sprintf("%d %s", len(objs), strings.ToLower(k.Title))
	}
	m.modals = append(m.modals, newPicker(heading, func(*Model) ([]choice, string) { return slices.Clone(items), "" },
		func(m *Model, ids []string) tea.Cmd {
			for _, a := range k.Actions {
				if a.Label == ids[0] {
					return m.runAction(k, a, objs)
				}
			}
			return m.confirmDelete(k, objs)
		}))
	return nil
}

func (m *Model) runAction(k *resource.Kind, a resource.Action, objs []resource.Object) tea.Cmd {
	objs = enabled(a, objs)
	if len(objs) == 0 {
		m.logErr("%s: not possible in the current state", a.Label)
		return nil
	}
	if (a.Form != nil && !a.Batch || a.Output != nil) && len(objs) > 1 {
		m.logErr("%s: works on one %s at a time", a.Label, k.Name)
		return nil
	}
	label := func(o resource.Object) string { return a.Label + ": " + k.NameOf(o) }
	if a.Form != nil {
		if m.refuseReadOnly() {
			return nil
		}
		if len(objs) > 1 {
			return m.openForm(batchForm(k, a, objs, label))
		}
		f := newForm(k, a.Form(objs[0]), nil)
		f.submit = func(m *Model, v resource.Values) tea.Cmd {
			return f.run(m, v, task{label: label(objs[0]), kind: k})
		}
		return m.openForm(f)
	}
	run := func(m *Model) tea.Cmd {
		var cmds []tea.Cmd
		for _, o := range objs {
			cmds = append(cmds, m.do(task{label: label(o), req: a.Request(o), kind: k, output: a.Output}))
		}
		return tea.Batch(cmds...)
	}
	if !a.Confirm {
		return run(m)
	}
	if m.refuseReadOnly() {
		return nil
	}
	m.modals = append(m.modals, &confirmScreen{
		heading: strings.ToUpper(a.Label[:1]) + a.Label[1:] + " " + count(k, len(objs)) + "?", lines: names(k, objs), danger: a.Danger, yes: run,
	})
	return nil
}

// batchForm asks once for the parameters of an action on several objects.
func batchForm(k *resource.Kind, a resource.Action, objs []resource.Object, label func(resource.Object) string) *formScreen {
	form := *a.Form(objs[0])
	form.Title = strings.ToUpper(a.Label[:1]) + a.Label[1:] + fmt.Sprintf(": %d %s", len(objs), strings.ToLower(k.Title))
	form.CLI = func(v resource.Values, n resource.Namer) []*resource.Command {
		var out []*resource.Command
		for _, o := range objs {
			out = append(out, a.Form(o).CLI(v, n)...)
		}
		return out
	}
	f := newForm(k, &form, nil)
	f.submit = func(m *Model, v resource.Values) tea.Cmd {
		var tasks []task
		for _, o := range objs {
			req, errs, err := a.Form(o).Build(v)
			if f.errs, f.err = errs, err; len(errs) > 0 || err != nil {
				f.focusError()
				return nil
			}
			tasks = append(tasks, task{label: label(o), req: req, kind: k})
		}
		// Closed at once: sending it again would repeat what succeeded.
		m.stack = slices.DeleteFunc(m.stack, func(s screen) bool { return s == f })
		var cmds []tea.Cmd
		for _, t := range tasks {
			cmds = append(cmds, m.do(t))
		}
		return tea.Batch(cmds...)
	}
	return f
}

func (m *Model) actions(k *resource.Kind) []resource.Action {
	return slices.DeleteFunc(slices.Clone(k.Actions), func(a resource.Action) bool { return a.Admin && !m.admin() })
}

func (m *Model) links(k *resource.Kind) []resource.Link {
	return slices.DeleteFunc(slices.Clone(k.Links), func(l resource.Link) bool {
		to := resource.ByName(l.Kind)
		return to.Admin && !m.admin() || m.connected && !m.sess.HasService(to.Service)
	})
}

func (m *Model) follow(k *resource.Kind, o resource.Object, l resource.Link) tea.Cmd {
	if k.Admin && m.admin() && !m.allProjects && resource.ByName(l.Kind).AllProjects != nil {
		// What a host or a pool holds belongs to any project.
		m.setAllProjects(true)
	}
	return m.push(newList(resource.ByName(l.Kind), &scope{k, o, l}))
}

func (m *Model) openLinks(k *resource.Kind, o resource.Object) tea.Cmd {
	links := m.links(k)
	if len(links) == 0 {
		m.logErr("nothing related to %s", strings.ToLower(k.Title))
		return nil
	}
	if len(links) == 1 {
		return m.follow(k, o, links[0])
	}
	var labels, kinds []string
	for _, l := range links {
		labels = append(labels, l.Label)
		kinds = append(kinds, l.Kind)
	}
	m.modals = append(m.modals, newPicker("Related to "+k.NameOf(o), fixed(labels), func(m *Model, ids []string) tea.Cmd {
		return m.follow(k, o, links[slices.Index(labels, ids[0])])
	}))
	return m.loadOlder(refsMaxAge, kinds...)
}
