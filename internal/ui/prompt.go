package ui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/AntoninRuan/os_tui/internal/resource"
)

// prompt is the ":" command line.
type prompt struct{ in input }

func (p *prompt) handle(m *Model, k tea.KeyMsg) tea.Cmd {
	switch lookup(ctxInput, k) {
	case cmdOpen:
		m.prompt = nil
		return m.execute(p.in.String())
	case cmdToggle:
		if s := p.suggestions(m); len(s) > 0 {
			p.in = newInput(s[0] + " ")
		}
	case cmdBack:
		m.prompt = nil
	default:
		if k.String() == "backspace" && len(p.in.text) == 0 {
			m.prompt = nil
			return nil
		}
		p.in.edit(k)
	}
	return nil
}

func (p *prompt) suggestions(m *Model) []string {
	typed := strings.ToLower(p.in.String())
	var all []string
	word, _, hasArg := strings.Cut(typed, " ")
	switch {
	case !hasArg:
		for _, k := range m.shownKinds() {
			all = append(all, k.Name)
		}
		all = append(all, "overview", "cloud", "region", "quit")
	case word == "cloud":
		names, _ := m.opts.Clouds()
		for _, n := range names {
			all = append(all, "cloud "+n)
		}
	case word == "region" && m.connected:
		for _, r := range m.sess.Regions() {
			all = append(all, "region "+r)
		}
	}
	var out []string
	for _, s := range all {
		if strings.HasPrefix(strings.ToLower(s), typed) {
			out = append(out, s)
		}
	}
	return out
}

func (p *prompt) view(m *Model, w int) string {
	line := keyStyle.Render(":") + p.in.view(min(40, w/2))
	return truncate(line+"  "+dimStyle.Render(strings.Join(p.suggestions(m), "  ")), w)
}

// execute runs ":<kind> [filter]", ":cloud [name]", ":region [name]" or ":q".
func (m *Model) execute(line string) tea.Cmd {
	word, arg, _ := strings.Cut(strings.TrimSpace(line), " ")
	arg = strings.TrimSpace(arg)
	switch word {
	case "":
		return nil
	case "q", "quit", "q!":
		return tea.Quit
	case "cloud", "ctx":
		if arg != "" {
			return m.connect(arg, "")
		}
		return m.pickCloud()
	case "region":
		if arg != "" {
			return m.setRegion(arg)
		}
		return m.pickRegion()
	}
	k := resource.Find(word)
	if word == overviewKind.Name || slices.Contains(overviewKind.Aliases, word) {
		return m.goTo(overviewKind)
	}
	if k == nil {
		// An unambiguous prefix is enough.
		var found []*resource.Kind
		for _, c := range visibleKinds() {
			if strings.HasPrefix(c.Name, strings.ToLower(word)) {
				found = append(found, c)
			}
		}
		if len(found) != 1 {
			m.logErr("unknown command %q", word)
			return nil
		}
		k = found[0]
	}
	cmd := m.goTo(k)
	m.list().filter = newInput(arg)
	return cmd
}
