package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}

// truncateMiddle keeps both ends: names often differ by their suffix only.
func truncateMiddle(s string, w int) string {
	n := lipgloss.Width(s)
	if n <= w || w < 8 {
		return truncate(s, w)
	}
	return ansi.Truncate(s, w/2, "") + "…" + ansi.TruncateLeft(s, n-(w-w/2-1), "")
}

func pad(s string, w int) string {
	s = truncate(s, w)
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }

// fit makes exactly h lines.
func fit(lines []string, h int) string {
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// scrollTo returns the offset that keeps cursor visible.
func scrollTo(cursor, offset, page, total int) int {
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+page {
		offset = cursor - page + 1
	}
	return clamp(offset, 0, max(0, total-page))
}

func overlay(base, box string, w, h int) string {
	lines, over := strings.Split(base, "\n"), strings.Split(box, "\n")
	bw := lipgloss.Width(box)
	x, y := max(0, (w-bw)/2), max(0, (h-len(over))/2)
	for i, l := range over {
		if y+i >= len(lines) {
			break
		}
		line := pad(lines[y+i], max(w, x+bw))
		lines[y+i] = ansi.Truncate(line, x, "") + pad(l, bw) + ansi.TruncateLeft(line, x+bw, "")
	}
	return strings.Join(lines, "\n")
}

func scrollbar(page, total, offset int) []string {
	bar := make([]string, max(0, page))
	thumb, start := 0, 0
	if total > page && page > 0 {
		thumb = max(1, page*page/total)
		start = offset * (page - thumb) / (total - page)
	}
	for i := range bar {
		switch {
		case thumb == 0:
			bar[i] = " "
		case i >= start && i < start+thumb:
			bar[i] = keyStyle.Render("█")
		default:
			bar[i] = dimStyle.Render("│")
		}
	}
	return bar
}

// input is a one-line editor.
type input struct {
	text   []rune
	cursor int
	secret bool
}

func newInput(s string) input {
	r := []rune(s)
	return input{text: r, cursor: len(r)}
}

func (i *input) String() string { return string(i.text) }

// edit handles an editing key and tells whether it was one.
func (i *input) edit(k tea.KeyMsg) bool {
	switch k.String() {
	case "left":
		i.cursor = max(0, i.cursor-1)
	case "right":
		i.cursor = min(len(i.text), i.cursor+1)
	case "home", "ctrl+a":
		i.cursor = 0
	case "end", "ctrl+e":
		i.cursor = len(i.text)
	case "ctrl+u":
		i.text, i.cursor = nil, 0
	case "backspace":
		if i.cursor > 0 {
			i.remove(i.cursor - 1)
		}
	case "delete":
		if i.cursor < len(i.text) {
			i.text = append(i.text[:i.cursor:i.cursor], i.text[i.cursor+1:]...)
		}
	case "ctrl+w":
		to := i.cursor
		for to > 0 && i.text[to-1] == ' ' {
			to--
		}
		for to > 0 && i.text[to-1] != ' ' {
			to--
		}
		i.remove(to)
	default:
		if (k.Type != tea.KeyRunes && k.Type != tea.KeySpace) || k.Alt {
			return false
		}
		var in []rune
		for _, r := range k.Runes {
			if r >= ' ' {
				in = append(in, r)
			}
		}
		i.text = append(i.text[:i.cursor:i.cursor], append(in, i.text[i.cursor:]...)...)
		i.cursor += len(in)
	}
	return true
}

func (i *input) remove(from int) {
	i.text = append(i.text[:from:from], i.text[i.cursor:]...)
	i.cursor = from
}

func (i *input) view(w int) string {
	text := i.text
	if i.secret {
		text = []rune(strings.Repeat("•", len(text)))
	}
	start := max(0, i.cursor-w+1)
	at := " "
	after := ""
	if i.cursor < len(text) {
		at, after = string(text[i.cursor]), string(text[i.cursor+1:])
	}
	return ansi.Truncate(string(text[start:i.cursor])+cursorStyle.Render(at)+after, w, "")
}
