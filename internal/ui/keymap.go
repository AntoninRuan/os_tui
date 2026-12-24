package ui

import tea "github.com/charmbracelet/bubbletea"

type keyContext int

const (
	ctxGlobal keyContext = iota
	ctxList
	ctxSidebar
	ctxText
	ctxOverview
	ctxForm
	ctxFormInsert
	ctxPicker
	ctxPickerInsert
	ctxConfirm
	ctxInput
	ctxHelp
)

type command int

const (
	none command = iota
	cmdUp
	cmdDown
	cmdTop
	cmdBottom
	cmdPageUp
	cmdPageDown
	cmdHalfUp
	cmdHalfDown
	cmdScreenTop
	cmdScreenMiddle
	cmdScreenBottom
	cmdDescribe
	cmdOpen
	cmdBack
	cmdNext
	cmdPrev
	cmdLeft
	cmdRight
	cmdMark
	cmdMarkAll
	cmdFilter
	cmdSort
	cmdSortReverse
	cmdCreate
	cmdDelete
	cmdActions
	cmdLinks
	cmdYAML
	cmdCopy
	cmdRefresh
	cmdAllProjects
	cmdPrompt
	cmdCloud
	cmdRegion
	cmdLog
	cmdLogGrow
	cmdLogShrink
	cmdSidebar
	cmdHelp
	cmdQuit
	cmdYes
	cmdNo
	cmdSubmit
	cmdPreview
	cmdToggle
	cmdClear
	cmdNextMatch
	cmdPrevMatch
	cmdInsert
	cmdNormal
)

// binding maps keys to a command in a context. This table is the only place
// where keys are defined: the footer and the help are rendered from it.
type binding struct {
	cmd   command
	keys  []string // bubbletea names; the first one is displayed
	desc  string   // help text, hidden from the help when empty
	short string   // footer label, hidden from the footer when empty
}

type section struct {
	ctx      keyContext
	title    string
	bindings []binding
}

// Motions shared by everything that scrolls, as in vim.
var motions = []binding{
	{cmdUp, []string{"k", "up"}, "up", ""},
	{cmdDown, []string{"j", "down"}, "down", ""},
	{cmdTop, []string{"g", "home"}, "top (gg works too)", ""},
	{cmdBottom, []string{"G", "end"}, "bottom", ""},
	{cmdHalfUp, []string{"ctrl+u"}, "half a page up", ""},
	{cmdHalfDown, []string{"ctrl+d"}, "half a page down", ""},
	{cmdPageUp, []string{"ctrl+b", "pgup"}, "page up", ""},
	{cmdPageDown, []string{"ctrl+f", "pgdown"}, "page down", ""},
}

var keymap = []section{
	{ctxGlobal, "Everywhere", []binding{
		{cmdPrompt, []string{":"}, "command: a kind (:net, :sg web), :overview, :cloud, :region, :q", "command"},
		{cmdNext, []string{"J", "tab"}, "next kind", ""},
		{cmdPrev, []string{"K", "shift+tab"}, "previous kind", ""},
		{cmdRefresh, []string{"r", "ctrl+r"}, "refresh now", ""},
		{cmdCloud, []string{"C"}, "switch cloud", ""},
		{cmdRegion, []string{"R"}, "switch region", ""},
		{cmdLog, []string{"A"}, "activity history", ""},
		{cmdLogGrow, []string{"+"}, "grow the activity panel", ""},
		{cmdLogShrink, []string{"-"}, "shrink the activity panel", ""},
		{cmdSidebar, []string{"\\"}, "show / hide the sidebar", ""},
		{cmdHelp, []string{"?"}, "help", "help"},
		{cmdQuit, []string{"q"}, "quit (ctrl+c: without confirmation)", "quit"},
	}},
	{ctxList, "Resource list", append([]binding{
		{cmdOpen, []string{"enter", "l", "right"}, "open: the children (subnets of a network...), or describe", "open"},
		{cmdDescribe, []string{"d"}, "describe", "describe"},
		{cmdLeft, []string{"h", "left"}, "back to the parent, or to the sidebar", ""},
		{cmdCreate, []string{"n"}, "create a resource of this kind", "new"},
		{cmdActions, []string{"a"}, "actions on the resource (start, attach...)", "actions"},
		{cmdLinks, []string{"f"}, "follow to the related resources", "related"},
		{cmdDelete, []string{"x"}, "delete the marked resources, or the current one", "delete"},
		{cmdFilter, []string{"/"}, "filter: words are ANDed, !word excludes", "filter"},
		{cmdMark, []string{" "}, "mark for a batch action or delete", "mark"},
		{cmdMarkAll, []string{"ctrl+a"}, "mark / unmark every visible row", ""},
		{cmdSort, []string{"o"}, "sort by the next column", ""},
		{cmdSortReverse, []string{"O"}, "reverse the sort", ""},
		{cmdYAML, []string{"y"}, "raw YAML", ""},
		{cmdCopy, []string{"c"}, "copy the ID to the clipboard (OSC 52)", ""},
		{cmdAllProjects, []string{"0"}, "servers and volumes of every project (admin)", ""},
		{cmdBack, []string{"esc"}, "clear the filter, then the marks, then go back", ""},
		{cmdScreenTop, []string{"H"}, "top of the screen", ""},
		{cmdScreenMiddle, []string{"M"}, "middle of the screen", ""},
		{cmdScreenBottom, []string{"L"}, "bottom of the screen", ""},
	}, motions...)},
	{ctxOverview, "", append([]binding{
		{cmdOpen, []string{"enter", "l", "right"}, "", "open"},
		{cmdLeft, []string{"h", "left"}, "", ""},
	}, motions...)},
	{ctxSidebar, "Sidebar", []binding{
		{cmdUp, []string{"k", "up"}, "previous kind", "up"},
		{cmdDown, []string{"j", "down"}, "next kind", "down"},
		{cmdTop, []string{"g", "home"}, "first kind", ""},
		{cmdBottom, []string{"G", "end"}, "last kind", ""},
		{cmdRight, []string{"l", "right", "enter", "esc"}, "focus the list", "list"},
	}},
	{ctxText, "Describe, YAML, logs", append([]binding{
		{cmdFilter, []string{"/"}, "search", "search"},
		{cmdNextMatch, []string{"n"}, "next match", ""},
		{cmdPrevMatch, []string{"N"}, "previous match", ""},
		{cmdActions, []string{"a"}, "actions on the described resource", "actions"},
		{cmdLinks, []string{"f"}, "related resources", "related"},
		{cmdYAML, []string{"y"}, "switch between describe and YAML", "yaml"},
		{cmdCopy, []string{"c"}, "copy the ID, or the CLI command", "copy"},
		{cmdBack, []string{"esc", "h", "left"}, "back", "back"},
	}, motions...)},
	{ctxForm, "Forms, normal mode", []binding{
		{cmdNext, []string{"j", "down", "tab"}, "next field", "next"},
		{cmdPrev, []string{"k", "up", "shift+tab"}, "previous field", ""},
		{cmdTop, []string{"g", "home"}, "first field", ""},
		{cmdBottom, []string{"G", "end"}, "last field", ""},
		{cmdOpen, []string{"enter", "i", "a", "l", " "}, "edit, choose or toggle", "edit"},
		{cmdClear, []string{"x"}, "clear the field", "clear"},
		{cmdPreview, []string{"ctrl+p"}, "show the openstack CLI command", "cli"},
		{cmdSubmit, []string{"ctrl+s"}, "submit", "submit"},
		{cmdBack, []string{"esc", "q"}, "cancel", "cancel"},
	}},
	{ctxFormInsert, "Forms, insert mode", []binding{
		{cmdNormal, []string{"esc"}, "normal mode", "normal mode"},
		{cmdNext, []string{"tab", "enter", "down"}, "next field", "next"},
		{cmdPrev, []string{"shift+tab", "up"}, "previous field", ""},
		{cmdClear, []string{"ctrl+u"}, "clear the field", ""},
		{cmdPreview, []string{"ctrl+p"}, "", "cli"},
		{cmdSubmit, []string{"ctrl+s"}, "", "submit"},
	}},
	{ctxPicker, "Choices", append([]binding{
		{cmdOpen, []string{"enter", "l"}, "select", "select"},
		{cmdInsert, []string{"/", "i"}, "filter; ctrl+j / ctrl+k move while typing", "filter"},
		{cmdToggle, []string{" ", "tab"}, "mark, when several are allowed", ""},
		{cmdBack, []string{"esc", "q", "h"}, "cancel", "cancel"},
	}, motions...)},
	{ctxPickerInsert, "", []binding{
		{cmdUp, []string{"ctrl+k", "up", "ctrl+p"}, "", ""},
		{cmdDown, []string{"ctrl+j", "down", "ctrl+n"}, "", "move"},
		{cmdToggle, []string{"tab"}, "", ""},
		{cmdOpen, []string{"enter"}, "", "select"},
		{cmdNormal, []string{"esc"}, "", "normal mode"},
	}},
	{ctxConfirm, "", []binding{
		{cmdYes, []string{"y"}, "", "yes"},
		{cmdNo, []string{"n", "esc", "q"}, "", "no"},
	}},
	{ctxInput, "", []binding{
		{cmdOpen, []string{"enter"}, "", "ok"},
		{cmdToggle, []string{"tab"}, "", ""},
		{cmdBack, []string{"esc"}, "", "cancel"},
	}},
	{ctxHelp, "", append([]binding{
		{cmdBack, []string{"esc", "?", "q"}, "", "close"},
	}, motions...)},
}

// motion applies a motion command to a cursor or an offset.
func motion(c command, at, page, total int) (int, bool) {
	switch c {
	case cmdUp:
		at--
	case cmdDown:
		at++
	case cmdTop:
		at = 0
	case cmdBottom:
		at = total - 1
	case cmdHalfUp:
		at -= max(1, page/2)
	case cmdHalfDown:
		at += max(1, page/2)
	case cmdPageUp:
		at -= page
	case cmdPageDown:
		at += page
	default:
		return at, false
	}
	return clamp(at, 0, max(0, total-1)), true
}

func lookup(ctx keyContext, k tea.KeyMsg) command {
	// A paste must never trigger bindings.
	if k.Paste {
		return none
	}
	for _, s := range keymap {
		if s.ctx != ctx {
			continue
		}
		for _, b := range s.bindings {
			for _, key := range b.keys {
				if key == k.String() {
					return b.cmd
				}
			}
		}
	}
	return none
}

func keyName(k string) string {
	switch k {
	case " ":
		return "space"
	case "enter":
		return "⏎"
	case "up":
		return "↑"
	case "down":
		return "↓"
	case "left":
		return "←"
	case "right":
		return "→"
	}
	return k
}

func hint(key, label string) string {
	return keyStyle.Render(keyName(key)) + dimStyle.Render(" "+label)
}

func footer(ctxs ...keyContext) []string {
	var out []string
	for _, c := range ctxs {
		for _, s := range keymap {
			if s.ctx != c {
				continue
			}
			for _, b := range s.bindings {
				if b.short != "" {
					out = append(out, hint(b.keys[0], b.short))
				}
			}
		}
	}
	return out
}
