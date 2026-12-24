package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/AntoninRuan/os_tui/internal/resource"
)

// overviewKind stands for the region overview where a kind is expected.
var overviewKind = &resource.Kind{Name: "overview", Title: "Overview", Aliases: []string{"home", "ov"}}

type overviewScreen struct{ cursor, offset, page int }

type overviewItem struct {
	line string
	open func(*Model) tea.Cmd
}

func (s *overviewScreen) ctx() keyContext     { return ctxOverview }
func (s *overviewScreen) capturing() bool     { return false }
func (s *overviewScreen) title(*Model) string { return "Overview" }

// items are the selectable lines: the kinds, then the objects in error.
func (s *overviewScreen) items(m *Model) (kinds, errors []overviewItem) {
	for _, name := range m.overviewKinds() {
		k := resource.ByName(name)
		c := m.coll(name)
		statusOf := func(resource.Object) string { return "" }
		for _, col := range k.Columns {
			if col.Status {
				statusOf = func(o resource.Object) string { return col.Value(o, m) }
			}
		}
		counts := map[string]int{}
		for _, o := range c.items {
			st := statusOf(o)
			if st != "" {
				counts[st]++
			}
			if healthOf(st) == bad {
				why := o.Str("fault.message")
				errors = append(errors, overviewItem{
					badStyle.Render(glyphs.bad) + " " + pad(k.Name, 11) + k.NameOf(o) + dimStyle.Render("  "+st+"  "+why),
					func(m *Model) tea.Cmd {
						return tea.Batch(m.goTo(k), m.openDescribe(k, o, false))
					},
				})
			}
		}
		var states []string
		for st := range counts {
			states = append(states, st)
		}
		slices.Sort(states)
		for i, st := range states {
			h := healthOf(st)
			states[i] = h.style().Render(fmt.Sprintf("%s %d %s", h.glyph(), counts[st], st))
		}
		n := fmt.Sprint(len(c.items))
		switch {
		case c.err != nil:
			n, states = glyphs.bad, []string{badStyle.Render(c.err.Error())}
		case c.at.IsZero():
			n = "…"
		}
		kinds = append(kinds, overviewItem{
			fmt.Sprintf("%s %5s   %s", pad(k.Title, 16), n, strings.Join(states, "  ")),
			func(m *Model) tea.Cmd { return m.goTo(k) },
		})
	}
	return kinds, errors
}

func (s *overviewScreen) handle(m *Model, k tea.KeyMsg) (tea.Cmd, bool) {
	kinds, errs := s.items(m)
	all := append(kinds, errs...)
	c := lookup(ctxOverview, k)
	if to, ok := motion(c, s.cursor, s.page, len(all)); ok {
		s.cursor = to
		return nil, true
	}
	switch c {
	case cmdOpen:
		return all[clamp(s.cursor, 0, len(all)-1)].open(m), true
	case cmdLeft:
		m.sidebarFocus = m.sidebarVisible()
		return nil, true
	}
	return nil, false
}

func (s *overviewScreen) view(m *Model, w, h int) string {
	if !m.connected {
		return fit([]string{titleStyle.Render(" Overview"), "", "  " + m.connectionText(w-4)}, h)
	}
	kinds, errs := s.items(m)
	s.cursor = clamp(s.cursor, 0, len(kinds)+len(errs)-1)

	quotas := m.quotaLines()
	sideBySide := w >= minWidthOverviewColumns
	leftW := w - 1
	if sideBySide {
		leftW = w - quotaWidth - 1
	}
	var lines []string
	at := 0
	add := func(title string, items []overviewItem, from int) {
		lines = append(lines, "", headStyle.Render("  "+title))
		for i, it := range items {
			line := "  " + it.line
			if from+i == s.cursor {
				at = len(lines)
				if !m.sidebarFocus {
					line = keyStyle.Render("▸ ") + it.line
				}
			}
			lines = append(lines, truncate(line, leftW))
		}
	}
	add("RESOURCES", kinds, 0)
	if len(errs) > 0 {
		add("IN ERROR", errs, len(kinds))
	} else if m.overviewComplete() {
		lines = append(lines, "", okStyle.Render("  "+glyphs.ok+" nothing in error"))
	}
	s.page = max(1, h-2)
	if sideBySide {
		for i, q := range quotas {
			if i == len(lines) {
				lines = append(lines, "")
			}
			lines[i] = pad(lines[i], leftW) + truncate(q, quotaWidth)
		}
	} else {
		lines = append(lines, quotas...)
	}

	head := truncate(titleStyle.Render(" "+orNone(m.sess.Cfg.Region))+dimStyle.Render("  project ")+m.sess.Project()+
		dimStyle.Render("  user ")+m.sess.User()+
		dimStyle.Render(fmt.Sprintf("  %d regions (R)", len(m.sess.Regions()))), w)
	s.offset = scrollTo(at, s.offset, h-1, len(lines))
	if s.cursor == 0 {
		s.offset = 0
	}
	bar := scrollbar(h-1, len(lines), s.offset)
	out := []string{head}
	for i := s.offset; i < min(len(lines), s.offset+h-1); i++ {
		out = append(out, pad(lines[i], w-1)+bar[i-s.offset])
	}
	return fit(out, h)
}

func (m *Model) overviewKinds() []string {
	return slices.DeleteFunc(slices.Clone(resource.OverviewKinds), func(k string) bool {
		return !m.connected || !m.sess.HasService(resource.ByName(k).Service)
	})
}

// overviewComplete tells whether every counted kind is loaded.
func (m *Model) overviewComplete() bool {
	return !slices.ContainsFunc(m.overviewKinds(), func(k string) bool {
		c := m.coll(k)
		return c.at.IsZero() || c.err != nil
	})
}

func orNone(s string) string {
	if s == "" {
		return "default region"
	}
	return s
}

func (m *Model) quotaLines() []string {
	lines := []string{"", headStyle.Render("  QUOTAS")}
	for _, src := range resource.QuotaSources {
		q := m.quotas[src.Service]
		if q == nil || q.at.IsZero() {
			lines = append(lines, dimStyle.Render("  "+src.Service+": loading…"))
			continue
		}
		if q.err != nil {
			lines = append(lines, dimStyle.Render("  "+src.Service+": not available"))
			continue
		}
		for _, i := range src.Quotas {
			used, limit, ok := i.Read(q.obj)
			if !ok {
				continue
			}
			u, l := i.Format(used, limit)
			lines = append(lines, "  "+pad(i.Label, 13)+gauge(used, limit)+" "+u+dimStyle.Render(" / "+l))
		}
	}
	return lines
}

func gauge(used, limit int) string {
	full, style := 0, okStyle
	if limit > 0 {
		full = clamp((used*gaugeWidth+limit-1)/limit, 0, gaugeWidth)
		switch {
		case used*100 >= limit*quotaBad:
			style = badStyle
		case used*100 >= limit*quotaWarn:
			style = busyStyle
		}
	}
	return style.Render(strings.Repeat("█", full)) + dimStyle.Render(strings.Repeat("░", gaugeWidth-full))
}
