// Package ui is the terminal interface. The look is in theme.go, the keys in
// keymap.go, and what is shown for each resource in the resource package.
package ui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/AntoninRuan/os_tui/internal/cloud"
	"github.com/AntoninRuan/os_tui/internal/resource"
)

type Options struct {
	Cloud, Region string
	NoCache       bool
	ReadOnly      bool
	// Admin shows the admin kinds and fields whatever the roles of the token.
	Admin   bool
	Refresh time.Duration
	// Clouds and Load give access to the configured clouds.
	Clouds func() ([]string, error)
	Load   func(name, region string) (*cloud.Config, error)
}

// screen is a page of the main panel or a modal.
type screen interface {
	ctx() keyContext
	// capturing screens get every key: they edit text.
	capturing() bool
	title(m *Model) string
	handle(m *Model, k tea.KeyMsg) (tea.Cmd, bool)
	view(m *Model, w, h int) string
}

type collection struct {
	items   []resource.Object
	index   map[string]resource.Object
	at      time.Time
	loading bool
	err     error
}

type quota struct {
	obj     resource.Object
	at      time.Time
	loading bool
	err     error
}

type logEntry struct {
	at   time.Time
	text string
	err  bool
}

type Model struct {
	opts Options
	send func(tea.Msg)
	w, h int

	// gen increases when the loaded data becomes irrelevant: answers to older
	// requests are dropped.
	gen        int
	reqCtx     context.Context
	cancel     context.CancelFunc
	sess       *cloud.Session
	connected  bool
	connecting bool
	authErr    error

	data        map[string]*collection
	quotas      map[string]*quota
	allProjects bool
	watchUntil  time.Time
	watched     []string

	stack  []screen
	modals []screen
	prompt *prompt

	sidebarFocus  bool
	sidebarHidden bool
	logs          []logEntry
	logHeight     int
}

type (
	tickMsg      struct{}
	noticeMsg    struct{ text string }
	connectedMsg struct {
		gen  int
		sess *cloud.Session
		err  error
	}
	listMsg struct {
		gen   int
		key   string
		kind  *resource.Kind
		items []resource.Object
		err   error
	}
	quotaMsg struct {
		gen     int
		service string
		obj     resource.Object
		err     error
	}
	resultMsg struct {
		gen  int
		task task
		obj  resource.Object
		// done counts the successful requests of the chain.
		done int
		err  error
	}
)

func New(opts Options) *Model {
	m := &Model{opts: opts, logHeight: defaultLogHeight, send: func(tea.Msg) {}, data: map[string]*collection{}}
	m.stack = []screen{newRoot(resource.Kinds[0])}
	if startOnOverview {
		m.stack = []screen{newRoot(overviewKind)}
	}
	return m
}

func Run(opts Options) error {
	m := New(opts)
	p := tea.NewProgram(m, tea.WithAltScreen())
	m.send = p.Send
	_, err := p.Run()
	if m.cancel != nil {
		m.cancel()
	}
	return err
}

func tick() tea.Cmd { return tea.Tick(time.Second, func(time.Time) tea.Msg { return tickMsg{} }) }

func (m *Model) Init() tea.Cmd {
	if m.opts.Cloud == "" {
		if _, err := m.opts.Load("", ""); err != nil {
			return tea.Batch(tick(), m.pickCloud())
		}
	}
	return tea.Batch(tick(), m.connect(m.opts.Cloud, m.opts.Region))
}

func (m *Model) log(format string, args ...any) {
	m.addLog(logEntry{time.Now(), resource.Clean(fmt.Sprintf(format, args...)), false})
}

func (m *Model) logErr(format string, args ...any) {
	m.addLog(logEntry{time.Now(), resource.Clean(fmt.Sprintf(format, args...)), true})
}

func (m *Model) addLog(e logEntry) {
	m.logs = append(m.logs, e)
	if len(m.logs) > 1000 {
		m.logs = m.logs[len(m.logs)-1000:]
	}
}

// Session.

func (m *Model) reset() {
	if m.cancel != nil {
		m.cancel()
	}
	m.gen++
	m.reqCtx, m.cancel = context.WithCancel(context.Background())
	m.data = map[string]*collection{}
	m.watched = nil
	m.authErr = nil
	m.quotas = map[string]*quota{}
	m.stack, m.modals, m.sidebarFocus = []screen{newRoot(m.kind())}, nil, false
}

func (m *Model) connect(name, region string) tea.Cmd {
	cfg, err := m.opts.Load(name, region)
	if err != nil {
		m.logErr("%v", err)
		return nil
	}
	return m.connectTo(cfg)
}

func (m *Model) connectTo(cfg *cloud.Config) tea.Cmd {
	sess, err := cloud.New(cfg, !m.opts.NoCache)
	if err != nil {
		m.logErr("%v", err)
		return nil
	}
	sess.Notify = func(s string) { m.send(noticeMsg{s}) }
	m.reset()
	m.sess, m.connected, m.connecting = sess, false, true
	gen, ctx := m.gen, m.reqCtx
	m.log("connecting to %s", cloudName(cfg.Name))
	return func() tea.Msg { return connectedMsg{gen, sess, sess.Connect(ctx)} }
}

func cloudName(n string) string {
	if n == "" {
		return "the cloud of the OS_* environment"
	}
	return n
}

func (m *Model) onConnected(msg connectedMsg) tea.Cmd {
	if msg.gen != m.gen {
		return nil
	}
	m.connecting = false
	if errors.Is(msg.err, cloud.ErrPasswordRequired) {
		m.askPassword()
		return nil
	}
	if msg.err != nil {
		m.authErr = msg.err
		m.logErr("%v", msg.err)
		return nil
	}
	m.connected = true
	if m.sess.Cfg.Region == "" {
		if r := m.sess.Regions(); len(r) > 0 {
			m.sess = m.sess.WithRegion(r[0])
		}
	}
	how := "new token"
	if m.sess.Cached() {
		how = "cached token"
	}
	m.log("connected as %s to project %s (%s)", m.sess.User(), m.sess.Project(), how)
	return m.show()
}

func (m *Model) askPassword() {
	cfg := *m.sess.Cfg
	f := newForm(nil, &resource.Form{
		Title:  "Password of " + cfg.Auth["username"],
		Fields: []resource.Field{{Key: "password", Label: "Password", Required: true, Secret: true}},
	}, nil)
	f.submit = func(m *Model, v resource.Values) tea.Cmd {
		auth := map[string]string{"password": v["password"]}
		for k, x := range cfg.Auth {
			if k != "password" {
				auth[k] = x
			}
		}
		cfg.Auth = auth
		return m.connectTo(&cfg)
	}
	m.stack = append(m.stack, f)
}

func (m *Model) pickCloud() tea.Cmd {
	names, err := m.opts.Clouds()
	if err != nil {
		m.logErr("%v", err)
		return nil
	}
	if len(names) == 0 {
		m.logErr("no cloud found in clouds.yaml, and no OS_AUTH_URL")
		return nil
	}
	m.modals = append(m.modals, newPicker("Cloud", fixed(names), func(m *Model, ids []string) tea.Cmd {
		return m.connect(ids[0], "")
	}))
	return nil
}

func (m *Model) pickRegion() tea.Cmd {
	if !m.connected {
		return nil
	}
	m.modals = append(m.modals, newPicker("Region", fixed(m.sess.Regions()), func(m *Model, ids []string) tea.Cmd {
		return m.setRegion(ids[0])
	}))
	return nil
}

func (m *Model) setRegion(region string) tea.Cmd {
	if !m.connected {
		return nil
	}
	if !slices.Contains(m.sess.Regions(), region) {
		m.logErr("no region %q in the catalog", region)
		return nil
	}
	m.reset()
	m.sess = m.sess.WithRegion(region)
	m.log("region %s", region)
	return m.show()
}

// Data.

func (m *Model) coll(kind string) *collection {
	c := m.data[kind]
	if c == nil {
		c = &collection{}
		m.data[kind] = c
	}
	return c
}

// Lookup implements resource.Resolver.
func (m *Model) Lookup(kind, id string) (resource.Object, bool) {
	c := m.data[kind]
	if c == nil {
		return nil, false
	}
	o, ok := c.index[id]
	return o, ok
}

func (m *Model) load(k *resource.Kind, parent resource.Object) tea.Cmd {
	key := k.Key(parent)
	c := m.coll(key)
	if c.loading || !m.connected || m.authErr != nil {
		return nil
	}
	c.loading = true
	path := k.ListPath
	if path == "" {
		path = k.Path
	}
	if k.PathOf != nil {
		path = k.PathOf(parent)
	}
	if k.NonAdminPath != "" && !m.admin() {
		path = k.NonAdminPath
	}
	q := k.Query
	if m.allProjects && k.AllProjects != nil {
		q = k.AllProjects
	}
	gen, ctx, sess := m.gen, m.reqCtx, m.sess
	return func() tea.Msg {
		raw, err := sess.List(ctx, k.Service, path, k.ListKey, q)
		var he *cloud.HTTPError
		if k.NonAdminPath != "" && errors.As(err, &he) && he.Status == http.StatusForbidden {
			// An admin of the services is not always one of Keystone.
			raw, err = sess.List(ctx, k.Service, k.NonAdminPath, k.ListKey, nil)
		}
		items := make([]resource.Object, 0, len(raw))
		for _, o := range raw {
			if in, ok := o[k.Unwrap].(map[string]any); ok && k.Unwrap != "" {
				o = in
			}
			if k.PathOf != nil {
				o[resource.CollectionPath] = path
			}
			items = append(items, o)
		}
		return listMsg{gen, key, k, items, err}
	}
}

// loadOlder loads the named kinds unless they are recent enough.
func (m *Model) loadOlder(age time.Duration, kinds ...string) tea.Cmd {
	var cmds []tea.Cmd
	for _, n := range kinds {
		if k := resource.ByName(n); k.PathOf == nil && time.Since(m.coll(n).at) > age {
			cmds = append(cmds, m.load(k, nil))
		}
	}
	return tea.Batch(cmds...)
}

// loadCurrent loads the collection of the topmost list unless it is recent
// enough.
func (m *Model) loadCurrent(age time.Duration) tea.Cmd {
	l := m.list()
	if l == nil || time.Since(m.coll(l.key()).at) <= age {
		return nil
	}
	return m.load(l.kind, l.parent())
}

// show loads what the current screen displays.
func (m *Model) show() tea.Cmd {
	k := m.kind()
	if k == overviewKind {
		return m.loadOverview(fastRefresh)
	}
	return tea.Batch(m.loadCurrent(0), m.loadOlder(refsMaxAge, k.Refs()...))
}

func (m *Model) onList(msg listMsg) {
	if msg.gen != m.gen {
		return
	}
	c := m.coll(msg.key)
	old := c.err
	c.loading, c.at, c.err = false, time.Now(), msg.err
	if msg.err != nil {
		var ae *cloud.AuthError
		var he *cloud.HTTPError
		l := m.list()
		if errors.As(msg.err, &ae) && m.authErr == nil {
			m.authErr = msg.err
			m.logErr("%v (press r to retry)", msg.err)
		} else if errors.As(msg.err, &he) && he.Status == http.StatusForbidden && l != nil && l.key() != msg.key {
			// Only loaded to show names: the IDs are shown instead.
		} else if old == nil || old.Error() != msg.err.Error() {
			m.logErr("%s: %v", strings.ToLower(msg.kind.Title), msg.err)
		}
		return
	}
	c.items, c.index = msg.items, make(map[string]resource.Object, len(msg.items))
	for _, o := range msg.items {
		c.index[msg.kind.IDOf(o)] = o
	}
}

// loadOverview loads what the overview counts, and the quotas.
func (m *Model) loadOverview(age time.Duration) tea.Cmd {
	cmds := []tea.Cmd{m.loadOlder(age, m.overviewKinds()...)}
	if !m.connected || m.authErr != nil {
		return nil
	}
	gen, ctx, sess := m.gen, m.reqCtx, m.sess
	for _, src := range resource.QuotaSources {
		q := m.quotas[src.Service]
		if q == nil {
			q = &quota{}
			m.quotas[src.Service] = q
		}
		if q.loading || time.Since(q.at) <= age {
			continue
		}
		q.loading = true
		cmds = append(cmds, func() tea.Msg {
			o, err := sess.Call(ctx, "GET", src.Service, src.Path(sess.ProjectID()), nil, nil)
			return quotaMsg{gen, src.Service, o, err}
		})
	}
	return tea.Batch(cmds...)
}

func (m *Model) onQuota(msg quotaMsg) {
	if msg.gen != m.gen {
		return
	}
	q := m.quotas[msg.service]
	if msg.err != nil && q.err == nil {
		m.logErr("%s quotas: %v", msg.service, msg.err)
	}
	q.obj, q.err, q.at, q.loading = msg.obj, msg.err, time.Now(), false
}

func (m *Model) onTick() tea.Cmd {
	if !m.connected {
		return nil
	}
	k := m.kind()
	if k == overviewKind {
		if m.opts.Refresh == 0 {
			return nil
		}
		return m.loadOverview(m.opts.Refresh)
	}
	watching := time.Now().Before(m.watchUntil)
	every := m.opts.Refresh
	if watching || m.hasBusy(m.list()) {
		every = fastRefresh
	}
	var cmds []tea.Cmd
	if every > 0 {
		cmds = append(cmds, m.loadCurrent(every))
	}
	if t, ok := m.top().(*textScreen); ok && t.kind != nil && m.opts.Refresh > 0 {
		cmds = append(cmds, m.loadOlder(m.opts.Refresh, t.shows(m)...))
	}
	if watching {
		cmds = append(cmds, m.loadOlder(fastRefresh, m.watched...))
	}
	return tea.Batch(cmds...)
}

func (m *Model) hasBusy(l *listScreen) bool {
	for _, col := range l.kind.Columns {
		if !col.Status {
			continue
		}
		for _, o := range m.coll(l.key()).items {
			if healthOf(col.Value(o, m)) == busy {
				return true
			}
		}
	}
	return false
}

// Changes.

// task is a change to run, and what to do with its result.
type task struct {
	label  string
	req    resource.Request
	kind   *resource.Kind
	form   *formScreen
	output func(resource.Object) string
	// replace is the screen to update with the output, instead of a new one.
	replace *textScreen
	// createKey is where to find the created object in the answer.
	createKey string
}

func (m *Model) refuseReadOnly() bool {
	if m.opts.ReadOnly {
		m.logErr("read-only mode: nothing was changed")
	}
	return m.opts.ReadOnly
}

func (m *Model) do(t task) tea.Cmd {
	if !m.connected || (t.output == nil && m.refuseReadOnly()) {
		return nil
	}
	gen, sess := m.gen, m.sess
	return func() tea.Msg {
		res := resultMsg{gen: gen, task: t}
		// Not tied to the screen: a change must not be cut by a cloud switch.
		ctx := context.Background()
		for req := &t.req; req != nil; {
			body, err := bodyOf(req)
			var out map[string]any
			if err == nil {
				out, err = sess.Call(ctx, req.Method, req.Service, req.Path, nil, body)
			}
			if err != nil {
				res.err = err
				return res
			}
			if res.done == 0 {
				res.obj = out
			}
			res.done++
			next := req.Next
			req = nil
			if next != nil {
				req = next(out)
			}
		}
		return res
	}
}

// bodyOf avoids sending "null" for a nil map.
func bodyOf(r *resource.Request) (any, error) {
	if r.File != "" {
		return os.Open(r.File)
	}
	if r.Patch != nil {
		return r.Patch, nil
	}
	if r.Body == nil {
		return nil, nil
	}
	return r.Body, nil
}

func (m *Model) onResult(msg resultMsg) tea.Cmd {
	t := msg.task
	if t.form != nil {
		t.form.sending = false
	}
	var ae *cloud.AuthError
	if errors.As(msg.err, &ae) && msg.gen == m.gen {
		m.authErr = msg.err
	}
	if msg.err != nil && msg.done == 0 {
		m.logErr("%s: %v", t.label, msg.err)
		if t.form != nil {
			t.form.err = msg.err
		}
		return nil
	}
	if msg.err != nil {
		m.logErr("%s: only partly done, a following step failed: %v", t.label, msg.err)
	} else {
		m.log("%s: done", t.label)
	}
	if msg.gen != m.gen {
		return nil
	}
	if t.form != nil {
		m.stack = slices.DeleteFunc(m.stack, func(s screen) bool { return s == t.form })
	}
	if t.output != nil {
		out := newOutput(t.label, t.output(msg.obj))
		if t.replace != nil {
			t.replace.content = out.content
			return nil
		}
		out.reload = &t
		m.stack = append(m.stack, out)
		return nil
	}
	if t.kind == nil {
		return nil
	}
	if t.createKey != "" && m.kind() == t.kind {
		o, _ := msg.obj.Get(t.createKey).(map[string]any)
		if t.createKey == "." {
			o = msg.obj
		}
		if o != nil {
			m.list().want = t.kind.IDOf(o)
		}
	}
	m.watched = append([]string{t.kind.Name}, t.kind.Touches...)
	m.watchUntil = time.Now().Add(watchAfterChange)
	cmds := []tea.Cmd{m.loadOlder(0, m.watched...)}
	if t.kind.PathOf != nil {
		cmds = append(cmds, m.loadCurrent(0))
	}
	if t.createKey != "" && t.kind.Result != nil {
		if text := t.kind.Result(msg.obj); text != "" {
			out := newOutput(t.label, text)
			out.copyText = text
			m.stack = append(m.stack, out)
		}
	}
	return tea.Batch(cmds...)
}

// Navigation.

func (m *Model) top() screen { return m.stack[len(m.stack)-1] }

func newRoot(k *resource.Kind) screen {
	if k == overviewKind {
		return &overviewScreen{}
	}
	return newList(k, nil)
}

// kind is the one the current screen is about.
func (m *Model) kind() *resource.Kind {
	if l := m.list(); l != nil {
		return l.kind
	}
	return overviewKind
}

// list is the topmost resource list, nil on the overview.
func (m *Model) list() *listScreen {
	for i := len(m.stack) - 1; i >= 0; i-- {
		if l, ok := m.stack[i].(*listScreen); ok {
			return l
		}
	}
	return nil
}

func (m *Model) goTo(k *resource.Kind) tea.Cmd {
	m.stack = []screen{newRoot(k)}
	return m.show()
}

func (m *Model) push(s screen) tea.Cmd {
	m.stack = append(m.stack, s)
	return m.show()
}

func (m *Model) back() tea.Cmd {
	if len(m.stack) > 1 {
		m.stack = m.stack[:len(m.stack)-1]
		return m.loadCurrent(fastRefresh)
	}
	return nil
}

func (m *Model) nextKind(step int) tea.Cmd {
	kinds := append([]*resource.Kind{overviewKind}, m.shownKinds()...)
	i := slices.Index(kinds, m.kind())
	return m.goTo(kinds[(i+step+len(kinds))%len(kinds)])
}

func visibleKinds() []*resource.Kind {
	var out []*resource.Kind
	for _, k := range resource.Kinds {
		if !k.Hidden && k.PathOf == nil {
			out = append(out, k)
		}
	}
	return out
}

// shownKinds are the visible kinds the cloud and the user's role give access to.
func (m *Model) shownKinds() []*resource.Kind {
	return slices.DeleteFunc(visibleKinds(), func(k *resource.Kind) bool {
		if k == m.kind() {
			return false
		}
		return k.Admin && !m.admin() || m.connected && !m.sess.HasService(k.Service) || !m.connected && k.Service != "compute"
	})
}

func (m *Model) admin() bool { return m.opts.Admin || m.connected && m.sess.Admin() }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tickMsg:
		return m, tea.Batch(tick(), m.onTick())
	case noticeMsg:
		m.log("%s", msg.text)
	case connectedMsg:
		return m, m.onConnected(msg)
	case listMsg:
		m.onList(msg)
	case quotaMsg:
		m.onQuota(msg)
	case resultMsg:
		return m, m.onResult(msg)
	case tea.KeyMsg:
		return m, m.onKey(msg)
	}
	return m, nil
}

func (m *Model) onKey(k tea.KeyMsg) tea.Cmd {
	if k.String() == "ctrl+c" {
		return tea.Quit
	}
	if n := len(m.modals); n > 0 {
		cmd, _ := m.modals[n-1].handle(m, k)
		return cmd
	}
	if m.prompt != nil {
		return m.prompt.handle(m, k)
	}
	if m.sidebarFocus {
		switch lookup(ctxSidebar, k) {
		case cmdUp:
			return m.nextKind(-1)
		case cmdDown:
			return m.nextKind(1)
		case cmdTop:
			return m.goTo(overviewKind)
		case cmdBottom:
			kinds := m.shownKinds()
			return m.goTo(kinds[len(kinds)-1])
		case cmdRight:
			m.sidebarFocus = false
			return nil
		}
		return m.global(lookup(ctxGlobal, k))
	}
	s := m.top()
	if cmd, ok := s.handle(m, k); ok || s.capturing() {
		return cmd
	}
	return m.global(lookup(ctxGlobal, k))
}

func (m *Model) closeModal() { m.modals = m.modals[:len(m.modals)-1] }

func (m *Model) global(c command) tea.Cmd {
	switch c {
	case cmdPrompt:
		m.prompt = &prompt{}
	case cmdNext:
		return m.nextKind(1)
	case cmdPrev:
		return m.nextKind(-1)
	case cmdRefresh:
		return m.refresh()
	case cmdCloud:
		return m.pickCloud()
	case cmdRegion:
		return m.pickRegion()
	case cmdLog:
		m.stack = append(m.stack, newActivity())
	case cmdLogGrow:
		m.logHeight = clamp(m.logHeight+1, 0, max(0, m.h/2))
	case cmdLogShrink:
		m.logHeight = max(0, m.logHeight-1)
	case cmdSidebar:
		m.sidebarHidden = !m.sidebarHidden
		m.sidebarFocus = false
	case cmdHelp:
		m.modals = append(m.modals, &helpScreen{})
	case cmdQuit:
		m.modals = append(m.modals, &confirmScreen{heading: "Quit ostui?", yes: func(*Model) tea.Cmd { return tea.Quit }})
	}
	return nil
}

func (m *Model) refresh() tea.Cmd {
	if m.connecting || m.sess == nil {
		return nil
	}
	if !m.connected || m.authErr != nil {
		return m.connectTo(m.sess.Cfg)
	}
	k := m.kind()
	if k == overviewKind {
		return m.loadOverview(0)
	}
	return tea.Batch(m.loadCurrent(0), m.loadOlder(0, k.Refs()...))
}
