package ui

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/AntoninRuan/os_tui/internal/resource"
)

// scope restricts a list to the objects linked to a parent.
type scope struct {
	kind *resource.Kind
	obj  resource.Object
	link resource.Link
}

type row struct {
	id    string
	obj   resource.Object
	cells []string
}

type listScreen struct {
	kind      *resource.Kind
	scope     *scope
	cols      []resource.Column
	filter    input
	filtering bool
	sortCol   int
	desc      bool
	marks     map[string]bool
	cursor    int
	cursorID  string
	offset    int
	page      int
	// want is an object to move to once it is listed.
	want string
}

func newList(k *resource.Kind, s *scope) *listScreen {
	return &listScreen{kind: k, scope: s, marks: map[string]bool{}, page: 10}
}

func (l *listScreen) parent() resource.Object {
	if l.scope == nil {
		return nil
	}
	return l.scope.obj
}

// key is where the listed objects are in the data of the model.
func (l *listScreen) key() string { return l.kind.Key(l.parent()) }

func (l *listScreen) ctx() keyContext {
	if l.filtering {
		return ctxInput
	}
	return ctxList
}

func (l *listScreen) capturing() bool { return l.filtering }

func (l *listScreen) title(m *Model) string {
	t := l.kind.Title
	if l.scope != nil {
		t = l.scope.link.Label
	}
	return t
}

// rows returns the visible rows, and moves the cursor along its object.
func (l *listScreen) rows(m *Model) []row {
	l.cols = nil
	for _, c := range l.kind.Columns {
		if !c.Detail || c.Admin && m.admin() {
			l.cols = append(l.cols, c)
		}
	}
	var out []row
	terms := strings.Fields(strings.ToLower(l.filter.String()))
	for _, o := range m.coll(l.key()).items {
		if l.scope != nil && l.scope.link.Match != nil && !l.scope.link.Match(l.scope.obj, o) {
			continue
		}
		r := row{id: l.kind.IDOf(o), obj: o}
		for _, c := range l.cols {
			r.cells = append(r.cells, c.Value(o, m))
		}
		if matches(strings.ToLower(strings.Join(r.cells, " ")+" "+r.id), terms) {
			out = append(out, r)
		}
	}
	key := func(r row) string {
		if s := l.cols[l.sortCol].Sort; s != nil {
			return s(r.obj)
		}
		return r.cells[l.sortCol]
	}
	slices.SortStableFunc(out, func(a, b row) int {
		c := compare(key(a), key(b))
		if l.desc {
			c = -c
		}
		if c == 0 {
			c = cmp.Compare(a.id, b.id)
		}
		return c
	})
	find := func(id string) int { return slices.IndexFunc(out, func(r row) bool { return r.id == id }) }
	if i := find(l.want); l.want != "" && i >= 0 {
		l.cursorID, l.want = l.want, ""
	}
	if i := find(l.cursorID); i >= 0 {
		l.cursor = i
	}
	l.moveTo(l.cursor, out)
	return out
}

func matches(s string, terms []string) bool {
	for _, t := range terms {
		if not, ok := strings.CutPrefix(t, "!"); ok {
			if not != "" && strings.Contains(s, not) {
				return false
			}
		} else if !strings.Contains(s, t) {
			return false
		}
	}
	return true
}

func compare(a, b string) int {
	x, err1 := strconv.ParseFloat(a, 64)
	y, err2 := strconv.ParseFloat(b, 64)
	if err1 == nil && err2 == nil {
		return cmp.Compare(x, y)
	}
	return cmp.Compare(strings.ToLower(a), strings.ToLower(b))
}

func (l *listScreen) moveTo(i int, rows []row) {
	l.cursor = clamp(i, 0, max(0, len(rows)-1))
	if len(rows) > 0 {
		l.cursorID = rows[l.cursor].id
	}
}

func (l *listScreen) handle(m *Model, k tea.KeyMsg) (tea.Cmd, bool) {
	if l.filtering {
		switch lookup(ctxInput, k) {
		case cmdOpen:
			l.filtering = false
		case cmdBack:
			l.filtering, l.filter = false, input{}
		default:
			l.filter.edit(k)
		}
		return nil, true
	}
	rows := l.rows(m)
	c := lookup(ctxList, k)
	if to, ok := motion(c, l.cursor, l.page, len(rows)); ok {
		l.moveTo(to, rows)
		return nil, true
	}
	shown := min(l.page, len(rows)-l.offset)
	switch c {
	case cmdScreenTop:
		l.moveTo(l.offset, rows)
	case cmdScreenMiddle:
		l.moveTo(l.offset+(shown-1)/2, rows)
	case cmdScreenBottom:
		l.moveTo(l.offset+shown-1, rows)
	case cmdLeft:
		if len(m.stack) > 1 {
			return m.back(), true
		}
		m.sidebarFocus = m.sidebarVisible()
	case cmdFilter:
		l.filtering = true
	case cmdSort:
		l.sortCol = (l.sortCol + 1) % len(l.cols)
	case cmdSortReverse:
		l.desc = !l.desc
	case cmdCreate:
		return m.openCreate(l), true
	case cmdAllProjects:
		return m.toggleAllProjects(), true
	case cmdBack:
		switch {
		case len(l.filter.text) > 0:
			l.filter = input{}
		case len(l.marks) > 0:
			clear(l.marks)
		default:
			return m.back(), true
		}
	case cmdMarkAll:
		all := len(l.targets(rows)) == len(rows) && len(l.marks) > 0
		clear(l.marks)
		for _, r := range rows {
			if !all {
				l.marks[r.id] = true
			}
		}
	default:
		if len(rows) == 0 {
			return nil, c != none
		}
		cur := rows[l.cursor]
		switch c {
		case cmdOpen:
			for _, ln := range l.kind.Links {
				if ln.Label == l.kind.Open {
					return m.follow(l.kind, cur.obj, ln), true
				}
			}
			return m.openDescribe(l.kind, cur.obj, false), true
		case cmdDescribe:
			return m.openDescribe(l.kind, cur.obj, false), true
		case cmdYAML:
			return m.openDescribe(l.kind, cur.obj, true), true
		case cmdMark:
			if l.marks[cur.id] {
				delete(l.marks, cur.id)
			} else {
				l.marks[cur.id] = true
			}
			l.moveTo(l.cursor+1, rows)
		case cmdCopy:
			m.copy(cur.id)
		case cmdLinks:
			return m.openLinks(l.kind, cur.obj), true
		case cmdActions:
			return m.openActions(l.kind, l.targets(rows)), true
		case cmdDelete:
			return m.confirmDelete(l.kind, l.targets(rows)), true
		default:
			for _, a := range m.actions(l.kind) {
				if a.Key != "" && a.Key == k.String() && !k.Paste {
					return m.runAction(l.kind, a, l.targets(rows)), true
				}
			}
			return nil, false
		}
	}
	return nil, true
}

// targets are the marked visible objects, or the current one.
func (l *listScreen) targets(rows []row) []resource.Object {
	var out []resource.Object
	for _, r := range rows {
		if l.marks[r.id] {
			out = append(out, r.obj)
		}
	}
	if len(out) == 0 && len(rows) > 0 {
		out = append(out, rows[l.cursor].obj)
	}
	return out
}

func (m *Model) toggleAllProjects() tea.Cmd {
	m.setAllProjects(!m.allProjects)
	return m.show()
}

func (m *Model) setAllProjects(on bool) {
	m.allProjects = on
	m.gen++
	m.data, m.quotas = map[string]*collection{}, map[string]*quota{}
	m.log("all projects: %v", on)
}

func (m *Model) copy(s string) {
	fmt.Fprint(os.Stderr, ansi.SetSystemClipboard(s))
	m.log("copied %s", strings.ReplaceAll(s, "\\\n", ""))
}

func (l *listScreen) view(m *Model, w, h int) string {
	rows := l.rows(m)
	c := m.coll(l.key())

	title := titleStyle.Render(" " + m.breadcrumb())
	title += dimStyle.Render(fmt.Sprintf(" (%d)", len(rows)))
	if n := len(l.marks); n > 0 {
		title += keyStyle.Render(fmt.Sprintf("  %s %d marked", glyphs.marked, n))
	}
	if l.filtering {
		title += dimStyle.Render("  filter: ") + l.filter.view(30)
	} else if len(l.filter.text) > 0 {
		title += dimStyle.Render("  filter: ") + busyStyle.Render(l.filter.String())
	}
	lines := []string{truncate(title, w)}

	if len(rows) == 0 {
		return fit(append(lines, "", "  "+l.emptyText(m, c, w-4)), h)
	}
	widths := columnWidths(l.cols, rows, w-5)
	head := "    "
	for i, cw := range widths {
		t := l.cols[i].Title
		if i == l.sortCol {
			t = truncate(t, cw-1) + map[bool]string{false: glyphs.up, true: glyphs.down}[l.desc]
		}
		head += pad(t, cw)
	}
	lines = append(lines, headStyle.Render(truncate(head, w)))

	l.page = max(1, h-2)
	l.offset = scrollTo(l.cursor, l.offset, l.page, len(rows))
	bar := scrollbar(l.page, len(rows), l.offset)
	for i := l.offset; i < min(len(rows), l.offset+l.page); i++ {
		r := rows[i]
		mark := " "
		if l.marks[r.id] {
			mark = glyphs.marked
		}
		state := idle
		hasStatus := false
		plain, colored := "", ""
		for j, cw := range widths {
			cell := pad(truncate(r.cells[j], cw-1), cw)
			if j == 0 {
				cell = pad(truncateMiddle(r.cells[j], cw-1), cw)
			}
			plain += cell
			if l.cols[j].Status {
				h := healthOf(r.cells[j])
				state, hasStatus = max(state, h), true
				cell = h.style().Render(cell)
			}
			colored += cell
		}
		dot := " "
		if hasStatus {
			dot = state.glyph()
		}
		line := ""
		if i == l.cursor && !m.sidebarFocus {
			line = cursorStyle.Render(pad(mark+" "+dot+" "+plain, w-1))
		} else {
			line = pad(keyStyle.Render(mark)+" "+state.style().Render(dot)+" "+colored, w-1)
		}
		lines = append(lines, line+bar[i-l.offset])
	}
	return fit(lines, h)
}

func (l *listScreen) emptyText(m *Model, c *collection, w int) string {
	switch {
	case !m.connected || m.authErr != nil:
		return m.connectionText(w)
	case c.err != nil:
		return badStyle.Render(truncate(c.err.Error(), w))
	case c.at.IsZero():
		return busyStyle.Render("loading…")
	case len(l.filter.text) > 0:
		return dimStyle.Render("nothing matches the filter · esc: clear")
	case l.kind.Creatable():
		return dimStyle.Render("nothing here · n: create one")
	}
	return dimStyle.Render("nothing here")
}

func (m *Model) connectionText(w int) string {
	switch {
	case m.connecting:
		return busyStyle.Render("connecting…")
	case m.authErr != nil:
		return badStyle.Render(truncate(m.authErr.Error(), w)) + "\n\n  " + dimStyle.Render("r: retry · C: other cloud")
	}
	return dimStyle.Render("not connected · C: choose a cloud")
}

// columnWidths sizes the columns on their content, gap included. It shrinks
// the widest ones when they don't fit, then drops the last ones.
func columnWidths(cols []resource.Column, rows []row, w int) []int {
	widths := make([]int, len(cols))
	total := 0
	for i, c := range cols {
		n := lipgloss.Width(c.Title) + 1
		for _, r := range rows {
			n = max(n, lipgloss.Width(r.cells[i]))
		}
		widths[i] = min(n, maxColumnWidth) + 2
		total += widths[i]
	}
	for total > w {
		widest := 0
		for i := range widths {
			if widths[i] > widths[widest] {
				widest = i
			}
		}
		if widths[widest] <= max(minColumnWidth, w/max(1, len(widths))) {
			if len(widths) == 1 {
				return widths
			}
			total -= widths[len(widths)-1]
			widths = widths[:len(widths)-1]
			continue
		}
		widths[widest]--
		total--
	}
	extra := min(maxColumnGap, (w-total)/len(widths))
	for i := range widths {
		widths[i] += extra
	}
	return widths
}
