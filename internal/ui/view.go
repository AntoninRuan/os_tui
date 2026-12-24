package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/AntoninRuan/os_tui/internal/resource"
)

func (m *Model) sidebarVisible() bool { return !m.sidebarHidden && m.w >= minWidthSidebar }

func (m *Model) currentData() *collection {
	if l := m.list(); l != nil {
		return m.coll(l.key())
	}
	return &collection{}
}

func (m *Model) breadcrumb() string {
	var parts []string
	for _, s := range m.stack {
		if l, ok := s.(*listScreen); ok && l.scope != nil {
			name := l.scope.kind.NameOf(l.scope.obj)
			if len(parts) == 0 || parts[len(parts)-1] != name {
				parts = append(parts, name)
			}
		}
		parts = append(parts, s.title(m))
	}
	return strings.Join(parts, " › ")
}

func (m *Model) View() string {
	if m.w == 0 || m.h == 0 {
		return ""
	}
	bodyH := max(3, m.h-4)
	mainW := max(20, m.w-2)
	logH := 0
	if m.h >= minHeightLog && m.logHeight > 0 {
		logH = min(m.logHeight, bodyH/2)
	}
	if m.sidebarVisible() {
		mainW -= sidebarWidth + 2
	}
	mainH := bodyH
	typing := m.viewPrompt(mainW)
	if typing != "" {
		mainH -= promptHeight
		if mainH-logH-2 < 3 {
			logH = 0
		}
	}
	if logH > 0 {
		mainH -= logH + 2
	}
	mainH = max(1, mainH)

	side, main := blurBox, focusBox
	if typing != "" {
		main = blurBox
	} else if m.sidebarFocus {
		side, main = focusBox, blurBox
	}
	body := main.Width(mainW).Height(mainH).Render(m.top().view(m, mainW, mainH))
	if typing != "" {
		body = focusBox.Width(mainW).Render(typing) + "\n" + body
	}
	if logH > 0 {
		body += "\n" + blurBox.Width(mainW).Height(logH).Render(m.viewLog(mainW, logH))
	}
	if m.sidebarVisible() {
		body = lipgloss.JoinHorizontal(lipgloss.Top, side.Width(sidebarWidth).Height(bodyH).Render(m.viewSidebar(sidebarWidth, bodyH)), body)
	}
	out := m.viewHeader() + "\n" + body + "\n" + m.viewFooter()
	for _, s := range m.modals {
		w := min(modalWidth, m.w-6)
		box := focusBox
		if c, ok := s.(*confirmScreen); ok && c.danger {
			box = dangerBox
		}
		out = overlay(out, box.Padding(0, 1).Width(w+2).Render(s.view(m, w, m.h-4)), m.w, m.h)
	}
	return out
}

// viewPrompt is the line where commands, filters and searches are typed; empty
// when there is none.
func (m *Model) viewPrompt(w int) string {
	if m.prompt != nil {
		return m.prompt.view(m, w)
	}
	switch s := m.top().(type) {
	case *listScreen:
		if s.filtering {
			return promptLine("/", &s.filter, "words are ANDed, !word excludes", w)
		}
	case *textScreen:
		if s.searching {
			return promptLine("/", &s.search, "search", w)
		}
	}
	return ""
}

func promptLine(sign string, in *input, help string, w int) string {
	return truncate(" "+keyStyle.Render(sign)+in.view(min(40, w/2))+"  "+dimStyle.Render(help), w)
}

func (m *Model) viewHeader() string {
	parts := []string{appStyle.Render(" ostui")}
	add := func(label, value string) {
		if value != "" {
			parts = append(parts, dimStyle.Render(label+" ")+value)
		}
	}
	if m.sess != nil {
		add("cloud", m.sess.Cfg.Name)
		add("region", m.sess.Cfg.Region)
		if m.connected {
			add("project", m.sess.Project())
			if exp := m.sess.Expires(); !exp.IsZero() {
				add("token", shortDuration(time.Until(exp)))
			}
		}
		if !m.sess.Cfg.Verify {
			parts = append(parts, badStyle.Render("TLS not verified"))
		}
	}
	if m.opts.ReadOnly {
		parts = append(parts, busyStyle.Render("read-only"))
	}
	if m.allProjects {
		parts = append(parts, busyStyle.Render("all projects"))
	}
	c := m.currentData()
	switch {
	case m.connecting:
		parts = append(parts, busyStyle.Render(glyphs.busy+" connecting"))
	case m.authErr != nil:
		parts = append(parts, badStyle.Render(glyphs.bad+" authentication failed"))
	case c.err != nil:
		parts = append(parts, badStyle.Render(glyphs.bad+" refresh failed"))
	case !c.at.IsZero():
		parts = append(parts, dimStyle.Render("updated "+c.at.Format("15:04:05")))
	}
	return truncate(strings.Join(parts, "  "), m.w)
}

func shortDuration(d time.Duration) string {
	if d < 0 {
		return "expired"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh%02d", int(d.Hours()), int(d.Minutes())%60)
}

func (m *Model) viewSidebar(w, h int) string {
	lines, at := m.sidebarLines(w, false)
	if len(lines) > h {
		lines, at = m.sidebarLines(w, true)
	}
	return fit(lines[scrollTo(at, 0, h, len(lines)):], h)
}

// sidebarLines returns the lines and the position of the current kind. folded
// only unfolds the group of the current kind.
func (m *Model) sidebarLines(w int, folded bool) ([]string, int) {
	var lines []string
	group := ""
	cur := m.kind()
	at := 0
	for _, k := range append([]*resource.Kind{overviewKind}, m.shownKinds()...) {
		if k.Group != group {
			group = k.Group
			if !folded {
				lines = append(lines, "")
			}
			lines = append(lines, headStyle.Render(" "+strings.ToUpper(group)))
		}
		if folded && k.Group != "" && k.Group != cur.Group {
			continue
		}
		n := ""
		if c := m.data[k.Name]; c != nil && !c.at.IsZero() {
			n = fmt.Sprintf("%d ", len(c.items))
			if c.err != nil {
				n = glyphs.bad + " "
			}
		}
		line := pad("  "+k.Title, w-lipgloss.Width(n))
		switch {
		case k == cur && m.sidebarFocus:
			at = len(lines)
			line = cursorStyle.Render(line + n)
		case k == cur:
			at = len(lines)
			line = keyStyle.Render(line) + dimStyle.Render(n)
		default:
			line += dimStyle.Render(n)
		}
		lines = append(lines, line)
	}
	return lines, at
}

func (m *Model) viewLog(w, h int) string {
	var lines []string
	for _, e := range m.logs[max(0, len(m.logs)-h):] {
		lines = append(lines, e.wrap(w)...)
	}
	return fit(lines[max(0, len(lines)-h):], h)
}

func (m *Model) viewFooter() string {
	var hints []string
	switch {
	case m.prompt != nil && len(m.modals) == 0:
		hints = append(footer(ctxInput), hint("tab", "complete"))
	case len(m.modals) > 0:
		hints = footer(m.modals[len(m.modals)-1].ctx())
	case m.sidebarFocus:
		hints = footer(ctxSidebar, ctxGlobal)
	case m.top().capturing():
		hints = footer(m.top().ctx())
	default:
		hints = footer(m.top().ctx(), ctxGlobal)
	}
	return truncate(" "+strings.Join(hints, dimStyle.Render(" · ")), m.w)
}

var _ resource.Resolver = (*Model)(nil)
