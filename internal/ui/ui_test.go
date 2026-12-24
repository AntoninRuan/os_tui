package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/AntoninRuan/os_tui/internal/cloud"
	"github.com/AntoninRuan/os_tui/internal/fakecloud"
	"github.com/AntoninRuan/os_tui/internal/resource"
)

type driver struct {
	t *testing.T
	m *Model
	s *fakecloud.Server
}

func start(t *testing.T, readOnly bool) *driver {
	s := fakecloud.Start()
	s.Delay = 0
	t.Cleanup(s.Close)
	d := &driver{t, New(Options{
		Cloud: "demo", NoCache: true, ReadOnly: readOnly, Refresh: time.Minute,
		Clouds: func() ([]string, error) { return []string{"demo"}, nil },
		Load:   func(_, r string) (*cloud.Config, error) { return s.Config(r), nil },
	}), s}
	d.m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	d.run(d.m.connect("demo", ""))
	return d
}

// run executes a command and everything that follows from it.
func (d *driver) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			d.run(c)
		}
	default:
		_, next := d.m.Update(msg)
		d.run(next)
	}
}

func (d *driver) open(kind string) {
	d.t.Helper()
	d.run(d.m.goTo(resource.ByName(kind)))
}

func (d *driver) keys(keys ...string) {
	special := map[string]tea.KeyType{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "tab": tea.KeyTab, "ctrl+s": tea.KeyCtrlS,
		"ctrl+u": tea.KeyCtrlU, "ctrl+d": tea.KeyCtrlD, "ctrl+p": tea.KeyCtrlP, "up": tea.KeyUp, "down": tea.KeyDown, "shift+tab": tea.KeyShiftTab}
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		if t, ok := special[k]; ok {
			msg = tea.KeyMsg{Type: t}
		}
		_, cmd := d.m.Update(msg)
		d.run(cmd)
	}
}

func (d *driver) typed(s string) {
	for _, r := range s {
		d.keys(string(r))
	}
}

func (d *driver) sees(want ...string) {
	d.t.Helper()
	v := d.m.View()
	for _, w := range want {
		if !strings.Contains(v, w) {
			d.t.Fatalf("%q not on screen:\n%s", w, v)
		}
	}
}

func (d *driver) object(kind, name string) resource.Object {
	d.t.Helper()
	k := resource.ByName(kind)
	for _, o := range d.m.coll(kind).items {
		if k.NameOf(o) == name {
			return o
		}
	}
	d.t.Fatalf("no %s %q", kind, name)
	return nil
}

func TestCreateNetworkWithSubnetThenDelete(t *testing.T) {
	d := start(t, false)
	d.typed(":net")
	d.keys("enter", "n")
	d.typed("lab")
	d.keys("shift+tab")
	d.typed("10.9.0.5/24")
	d.keys("ctrl+s")
	d.sees("did you mean 10.9.0.0/24?")
	d.keys("ctrl+u")
	d.typed("10.9.0.0/24")
	d.keys("ctrl+s")
	d.sees("Networks (4)", "10.9.0.0/24")
	if got := d.m.list().cursorID; got != d.object("network", "lab").Str("id") {
		t.Fatalf("cursor on %s, not on the new network", got)
	}
	d.keys("x")
	d.sees("Delete this network?")
	d.keys("n")
	if len(d.s.Writes) != 2 {
		t.Fatalf("writes: %v", d.s.Writes)
	}
	d.keys("x", "y")
	d.sees("Networks (3)")
}

func TestCreateSubnetFromItsNetwork(t *testing.T) {
	d := start(t, false)
	d.typed(":network lab")
	d.keys("enter", "esc")
	d.typed(":net backend")
	d.keys("enter", "l", "n")
	d.typed("extra")
	d.keys("tab", "tab")
	d.typed("fd00:20::/64")
	d.keys("ctrl+s")
	d.sees("backend › Subnets", "extra", "fd00:20::/64")
	o := d.object("subnet", "extra")
	if o.Str("ip_version") != "6" || o.Str("network_id") != d.object("network", "backend").Str("id") {
		t.Fatalf("subnet: %v", o)
	}
}

func TestCreateServerKeepsNetworkOrder(t *testing.T) {
	d := start(t, false)
	d.typed(":server")
	d.keys("enter", "n")
	d.typed("web-9")
	d.keys("tab", "enter", "enter", "tab", "enter", "enter", "tab", "enter", "down", "down", " ", "up", "up", " ", "enter", "ctrl+s")
	d.sees("Servers (7)", "web-9")
	var got []string
	for _, n := range d.object("server", "web-9").Objects("networks") {
		got = append(got, resource.Name(d.m, "network", n.Str("uuid")))
	}
	if !slices.Equal(got, []string{"frontend", "backend"}) {
		t.Fatalf("networks: %v", got)
	}
}

func TestBatchAndErrors(t *testing.T) {
	d := start(t, false)
	d.typed(":server")
	d.keys("enter", " ", " ", "x", "y", "r")
	d.sees("Servers (4)")
	d.typed(":net frontend")
	d.keys("enter", "x", "y")
	d.sees("still in use on the network", "Networks (1)")
}

func TestReadOnlyNeverWrites(t *testing.T) {
	d := start(t, true)
	for range d.m.shownKinds() {
		d.keys("tab", "n", "x", "y")
		for _, a := range d.m.list().kind.Actions {
			l := d.m.list()
			if rows := l.rows(d.m); len(rows) > 0 {
				d.run(d.m.runAction(l.kind, a, l.targets(rows)))
				d.keys("y", "esc", "esc")
			}
		}
	}
	for _, w := range d.s.Writes {
		if !strings.HasSuffix(w, "/action") && !strings.HasSuffix(w, "/remote-consoles") {
			t.Fatalf("writes: %v", d.s.Writes)
		}
	}
	for _, o := range d.m.coll("server").items {
		if o.Str("OS-EXT-STS:task_state") != "" {
			t.Fatalf("server changed: %v", o)
		}
	}
}

func TestEveryScreenFitsTheTerminal(t *testing.T) {
	for _, size := range [][2]int{{200, 50}, {100, 24}, {60, 15}, {40, 10}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Parallel()
			d := start(t, false)
			d.m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			check := func(what string) {
				t.Helper()
				lines := strings.Split(d.m.View(), "\n")
				if len(lines) > size[1] {
					t.Errorf("%s: %d lines", what, len(lines))
				}
				for _, l := range lines {
					if lipgloss.Width(l) > size[0] {
						t.Errorf("%s: line of %d cells", what, lipgloss.Width(l))
						return
					}
				}
			}
			for _, k := range append(d.m.shownKinds(), overviewKind) {
				d.run(d.m.goTo(k))
				check(k.Name)
				for _, key := range []string{"enter", "d", "a", "?", "n", "f", ":", "/"} {
					d.keys(key)
					check(k.Name + " " + key)
					for len(d.m.modals) > 0 {
						d.keys("esc")
					}
					d.m.prompt = nil
					d.run(d.m.goTo(k))
				}
			}
		})
	}
}

func TestKeysDoNotCollide(t *testing.T) {
	bound := map[keyContext]map[string]bool{}
	for _, s := range keymap {
		if bound[s.ctx] == nil {
			bound[s.ctx] = map[string]bool{}
		}
		for _, b := range s.bindings {
			for _, k := range b.keys {
				if bound[s.ctx][k] {
					t.Errorf("%s bound twice in %q", k, s.title)
				}
				bound[s.ctx][k] = true
			}
		}
	}
	for _, c := range []keyContext{ctxList, ctxText, ctxOverview} {
		for k := range bound[c] {
			if bound[ctxGlobal][k] {
				t.Errorf("%s hides a global key", k)
			}
		}
	}
	for _, k := range resource.Kinds {
		for _, a := range k.Actions {
			if a.Key == "" {
				continue
			}
			if bound[ctxList][a.Key] || bound[ctxGlobal][a.Key] {
				t.Errorf("%s: key %s of %q is already bound", k.Name, a.Key, a.Label)
			}
		}
	}
}

func TestPasteDoesNotTriggerBindings(t *testing.T) {
	d := start(t, false)
	d.m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x"), Paste: true})
	if len(d.m.modals) != 0 {
		t.Fatal("a paste opened a dialog")
	}
}

func TestVimNavigation(t *testing.T) {
	d := start(t, false)
	d.typed(":server")
	d.keys("enter")
	at := func(want int) {
		t.Helper()
		if got := d.m.list().cursor; got != want {
			t.Fatalf("cursor on %d, want %d", got, want)
		}
	}
	d.keys("j", "j", "k")
	at(1)
	d.keys("G")
	at(5)
	d.keys("g", "g")
	at(0)
	d.keys("ctrl+d")
	at(5)
	if len(d.m.modals) != 0 {
		t.Fatal("ctrl+d still deletes")
	}
	d.keys("M")
	at(2)
	d.keys("H", "h", "j", "j", "l")
	if d.m.kind().Name != "keypair" || d.m.sidebarFocus {
		t.Fatalf("on %s", d.m.kind().Name)
	}
}

func TestFormModes(t *testing.T) {
	d := start(t, false)
	d.typed(":net")
	d.keys("enter", "n")
	d.typed("jk")
	d.keys("esc", "j", "k", "j", "i")
	d.typed("9000")
	f := d.m.top().(*formScreen)
	if v := f.values(); v["name"] != "jk" || v["mtu"] != "9000" {
		t.Fatalf("values: %v", v)
	}
	d.keys("esc", "esc")
	d.sees("Discard this form?")
	d.keys("y")
	if len(d.m.stack) != 1 {
		t.Fatal("form still open")
	}
}

func TestOpenShowsChildren(t *testing.T) {
	d := start(t, false)
	d.typed(":net backend")
	d.keys("enter", "enter")
	d.sees("backend › Subnets", "backend-v4")
	d.keys("h", "d")
	d.sees("RELATED", "ATTRIBUTES")
	d.keys("h")
	d.sees("Networks (1)")
}

func TestOverview(t *testing.T) {
	d := start(t, false)
	d.sees("DEMO1", "RESOURCES", "● 4 ACTIVE", "IN ERROR", "No valid host", "Instances", "6 / 20", "54 / 80 GiB", "∞")
	d.keys("G", "enter")
	d.sees("Servers › db-2")
	d.typed(":ov")
	d.keys("enter", "enter")
	d.sees("Servers (6)")
}

func TestCLIPreview(t *testing.T) {
	d := start(t, false)
	d.typed(":net")
	d.keys("enter", "n")
	d.typed("my lab")
	d.keys("shift+tab")
	d.typed("10.9.0.0/24")
	d.keys("ctrl+p")
	d.sees("openstack --os-cloud demo --os-region-name DEMO1 subnet create", "'my lab-subnet'", "--subnet-range 10.9.0.0/24")
	if len(d.s.Writes) != 0 {
		t.Fatal("the preview wrote something")
	}
}

func TestEveryKindLoads(t *testing.T) {
	d := start(t, false)
	for _, k := range d.m.shownKinds() {
		d.open(k.Name)
		if err := d.m.currentData().err; err != nil {
			t.Errorf("%s: %v", k.Name, err)
		}
	}
	if n := len(d.m.shownKinds()); n < 50 {
		t.Errorf("only %d kinds shown", n)
	}
}

func TestAdminFieldsNeedTheRole(t *testing.T) {
	d := start(t, false)
	d.open("server")
	d.keys("n")
	d.typed("web-9")
	for range 3 {
		d.keys("tab", "enter", "enter")
	}
	f := d.m.top().(*formScreen)
	f.set("host", "cmp-1")
	d.keys("ctrl+p")
	d.sees("--os-compute-api-version 2.74", "--host cmp-1")
	d.keys("esc", "ctrl+s")
	if got := d.object("server", "web-9").Str("host"); got != "cmp-1" {
		t.Fatalf("host: %q", got)
	}

	d.s.Roles = nil
	d.run(d.m.connect("demo", ""))
	d.open("server")
	d.keys("n")
	for _, fd := range d.m.top().(*formScreen).fields() {
		if fd.Admin {
			t.Errorf("%s shown without the admin role", fd.Key)
		}
	}
	if slices.Contains(d.m.shownKinds(), resource.ByName("hypervisor")) {
		t.Error("hypervisors shown without the admin role")
	}
	d.m.opts.Admin = true
	if !slices.Contains(d.m.shownKinds(), resource.ByName("hypervisor")) {
		t.Error("--admin does not show the hypervisors")
	}
}

func TestNestedKind(t *testing.T) {
	d := start(t, false)
	d.open("loadbalancer")
	d.keys("enter", "enter", "enter")
	d.sees("front › Listeners › http › Pools › web › Members (2)", "10.0.10.13")
	d.keys("n")
	d.typed("web-2")
	d.keys("tab")
	d.typed("10.0.10.12")
	d.keys("ctrl+s")
	d.sees("Members (3)", "10.0.10.12")
	d.keys("d")
	d.sees("Members › web-2")
	if strings.Contains(d.m.View(), resource.CollectionPath) {
		t.Error("internal attribute shown")
	}
	d.keys("h", "x", "y")
	d.sees("Members (2)")
	if w := d.s.Writes[len(d.s.Writes)-1]; !strings.HasPrefix(w, "DELETE /lbaas/pools/") {
		t.Errorf("last write: %s", w)
	}
}

func TestSecretIsShownOnce(t *testing.T) {
	d := start(t, false)
	d.open("appcred")
	d.keys("n")
	d.typed("ci")
	d.keys("ctrl+s")
	d.sees("Shown only once", "demo-secret")
	d.keys("esc")
	d.sees("App credentials (1)")
}

func TestPickerAcceptsTypedValues(t *testing.T) {
	d := start(t, false)
	d.open("network")
	d.keys("n")
	d.typed("lab")
	f := d.m.top().(*formScreen)
	f.cursor = slices.IndexFunc(f.fields(), func(fd resource.Field) bool { return fd.Key == "project" })
	d.keys("enter", "/")
	d.typed("abc123")
	d.sees("as typed")
	d.keys("enter")
	if got := f.values()["project"]; got != "abc123" {
		t.Fatalf("project: %q", got)
	}
}

func TestUploadImage(t *testing.T) {
	file := filepath.Join(t.TempDir(), "disk.raw")
	if err := os.WriteFile(file, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := start(t, false)
	d.open("image")
	d.keys("n")
	d.typed("mine")
	d.keys("tab")
	d.typed(file)
	d.keys("ctrl+s")
	d.sees("Images (5)", "create image mine: done")
	if w := d.s.Writes; len(w) != 2 || !strings.HasSuffix(w[1], "/file") {
		t.Errorf("writes: %v", w)
	}
}

func TestDescribeFollowsChanges(t *testing.T) {
	d := start(t, false)
	d.m.opts.Refresh = time.Nanosecond
	d.open("network")
	d.keys("d")
	if d.m.top().(*textScreen).kind == nil {
		t.Fatal("not on a described network")
	}
	name := d.m.top().(*textScreen).heading
	d.run(d.m.onTick())
	if strings.Contains(d.m.View(), "deleted") {
		t.Fatal("marked as deleted while it exists")
	}
	before := d.m.coll("subnet").at
	d.run(d.m.onTick())
	if !d.m.coll("subnet").at.After(before) {
		t.Error("related resources are not refreshed")
	}
	c := d.m.coll("network")
	id := d.object("network", name).Str("id")
	delete(c.index, id)
	d.sees("✘ deleted")
}

func TestReloadConsoleLog(t *testing.T) {
	d := start(t, false)
	d.open("server")
	i := slices.IndexFunc(d.m.kind().Actions, func(a resource.Action) bool { return strings.Contains(a.Label, "console log") })
	d.keys(d.m.kind().Actions[i].Key)
	depth, writes := len(d.m.stack), len(d.s.Writes)
	d.keys("r")
	if len(d.m.stack) != depth || len(d.s.Writes) != writes+1 {
		t.Errorf("stack %d -> %d, requests %d -> %d", depth, len(d.m.stack), writes, len(d.s.Writes))
	}
}

func TestEmptyAHost(t *testing.T) {
	d := start(t, false)
	d.open("hypervisor")
	d.keys("enter")
	d.sees("cmp-1.demo › Servers (4)")
	if !d.m.allProjects {
		t.Error("the servers of the other projects are not listed")
	}
	d.keys("ctrl+a", "m")
	d.sees("Live migrate: 3 servers")
	d.m.top().(*formScreen).set("host", "cmp-2")
	d.keys("ctrl+p")
	d.sees("server migrate", "--live-migration", "--host cmp-2")
	d.keys("esc")
	writes := len(d.s.Writes)
	d.keys("ctrl+s")
	if n := len(d.s.Writes) - writes; n != 3 {
		t.Errorf("%d requests", n)
	}
	if got := d.object("server", "web-1").Str("OS-EXT-SRV-ATTR:host"); got != "cmp-2" {
		t.Errorf("host: %q", got)
	}
}

func TestAdminActionsNeedTheRole(t *testing.T) {
	d := start(t, false)
	d.s.Roles = nil
	d.run(d.m.connect("demo", ""))
	d.open("server")
	d.keys("a")
	d.sees("resize")
	if v := d.m.View(); strings.Contains(v, "migrate") || strings.Contains(v, "HOST") {
		t.Errorf("admin actions or columns shown:\n%s", v)
	}
	d.keys("esc", "m")
	if len(d.s.Writes) > 0 || d.m.kind().Name != "server" {
		t.Error("an admin action ran")
	}
}

func TestShowAndSetQuotas(t *testing.T) {
	d := start(t, false)
	d.open("project")
	run := func(label string) {
		k := d.m.list().kind
		i := slices.IndexFunc(k.Actions, func(a resource.Action) bool { return a.Label == label })
		d.run(d.m.runAction(k, k.Actions[i], d.m.list().targets(d.m.list().rows(d.m))))
	}
	run("show the compute quotas")
	d.sees("IN_USE", "instances", "20")
	d.keys("esc")
	run("set the compute quotas")
	d.keys("ctrl+s")
	d.sees("nothing to change")
	d.m.top().(*formScreen).set("cores", "-1")
	d.keys("ctrl+s")
	if w := d.s.Writes; len(w) != 1 || !strings.HasPrefix(w[0], "PUT /os-quota-sets/") {
		t.Errorf("writes: %v", w)
	}
}

func TestCommandAndFilterShareTheirPlace(t *testing.T) {
	d := start(t, false)
	d.open("network")
	line := func(want string) int {
		t.Helper()
		for i, l := range strings.Split(ansi.Strip(d.m.View()), "\n") {
			if strings.Contains(l, want) {
				return i
			}
		}
		t.Fatalf("%q not on screen:\n%s", want, d.m.View())
		return 0
	}
	d.typed(":sub")
	command := line(" :sub")
	d.keys("esc")
	d.typed("/back")
	if filter := line(" /back"); filter != command || command > line("Networks (") {
		t.Errorf("command on line %d, filter on line %d", command, filter)
	}
	d.keys("enter")
	d.sees("Networks (1)  /back")
	d.keys("d")
	d.typed("/mtu")
	if search := line(" /mtu"); search != command {
		t.Errorf("command on line %d, search on line %d", command, search)
	}
}
