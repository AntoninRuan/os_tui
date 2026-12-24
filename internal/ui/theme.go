package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// Everything about the look is here: colours, glyphs, sizes, timings.

const (
	sidebarWidth     = 22
	minWidthSidebar  = 90 // hide the sidebar on narrower terminals
	minHeightLog     = 16 // hide the activity panel on shorter terminals
	defaultLogHeight = 4
	maxColumnWidth   = 40
	minColumnWidth   = 6
	maxColumnGap     = 6
	modalWidth       = 76
	labelWidth       = 20

	// Overview: quotas go next to the resources on wide panels, and change
	// colour from these percentages of use.
	startOnOverview         = true
	minWidthOverviewColumns = 92
	quotaWidth              = 50
	gaugeWidth              = 12
	quotaWarn               = 75
	quotaBad                = 90

	fastRefresh = 2 * time.Second
	refsMaxAge  = 5 * time.Minute
	// watchAfterChange is how long to refresh fast after a change.
	watchAfterChange = 10 * time.Second
)

var glyphs = struct {
	marked, required, up, down, ok, bad, busy, idle, on, off, choose string
}{
	marked: "▣", required: "*", up: "▲", down: "▼", ok: "●", bad: "✘", busy: "◐", idle: "○", on: "[x]", off: "[ ]", choose: "▾",
}

func adaptive(light, dark string) lipgloss.AdaptiveColor {
	return lipgloss.AdaptiveColor{Light: light, Dark: dark}
}

var (
	accent = adaptive("63", "111")

	appStyle    = lipgloss.NewStyle().Bold(true).Foreground(accent)
	keyStyle    = lipgloss.NewStyle().Bold(true).Foreground(accent)
	titleStyle  = lipgloss.NewStyle().Bold(true)
	headStyle   = lipgloss.NewStyle().Bold(true).Faint(true)
	cursorStyle = lipgloss.NewStyle().Reverse(true)
	dimStyle    = lipgloss.NewStyle().Faint(true)
	badStyle    = lipgloss.NewStyle().Foreground(adaptive("160", "203"))
	okStyle     = lipgloss.NewStyle().Foreground(adaptive("28", "42"))
	busyStyle   = lipgloss.NewStyle().Foreground(adaptive("130", "214"))
	matchStyle  = lipgloss.NewStyle().Foreground(adaptive("0", "0")).Background(adaptive("220", "214"))

	focusBox  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent)
	blurBox   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(adaptive("250", "238"))
	dangerBox = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(adaptive("160", "203"))
)

type health int

const (
	idle health = iota
	good
	busy
	bad
)

// healthOf classifies the statuses of every service.
func healthOf(status string) health {
	s := strings.ToLower(status)
	switch s {
	case "active", "available", "in-use":
		return good
	case "", "shutoff", "down", "paused", "suspended", "shelved", "shelved_offloaded", "deactivated", "reserved", "maintenance":
		return idle
	case "verify_resize", "queued":
		return idle
	}
	if strings.Contains(s, "error") || s == "killed" || s == "unknown" {
		return bad
	}
	return busy
}

func (h health) style() lipgloss.Style {
	return [...]lipgloss.Style{dimStyle, okStyle, busyStyle, badStyle}[h]
}

func (h health) glyph() string {
	return [...]string{glyphs.idle, glyphs.ok, glyphs.busy, glyphs.bad}[h]
}
