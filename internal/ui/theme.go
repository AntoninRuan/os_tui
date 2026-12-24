package ui

import (
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// Everything about the look is here: colours, glyphs, sizes, timings.

const (
	sidebarWidth = 22
	// promptHeight is the line typed after ":" or "/", with its border.
	promptHeight     = 3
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

// healthOf classifies the statuses of every service. An unknown one is idle:
// a busy one makes the list refresh fast.
func healthOf(status string) health {
	s := strings.ToLower(status)
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(s, w) })
	}
	switch s {
	case "active", "available", "in-use", "online", "up", "enabled", "allocated", "success", "completed", "finished", "done",
		"confirmed", "yes", "alive", "power on":
		return good
	case "down", "disabled", "paused", "manageable":
		return idle
	case "build", "reboot", "hard_reboot", "rebuild", "resize", "revert_resize", "password", "delayed", "booting":
		return busy
	}
	switch {
	case has("error", "fail", "killed", "unknown", "degraded", "dead"):
		return bad
	case has("progress", "pending") || strings.HasSuffix(s, "ing") || strings.HasPrefix(s, "backing"):
		return busy
	case strings.HasSuffix(s, "_complete"):
		return good
	}
	return idle
}

func (h health) style() lipgloss.Style {
	return [...]lipgloss.Style{dimStyle, okStyle, busyStyle, badStyle}[h]
}

func (h health) glyph() string {
	return [...]string{glyphs.idle, glyphs.ok, glyphs.busy, glyphs.bad}[h]
}
