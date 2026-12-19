package desk

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var agentKeys = []string{"claude", "codex", "portable"}
var pages = []string{"Overview", "Components", "Daily updates", "Accounts", "Diagnostics", "History", "Uninstall"}
var labels = map[string]string{"accounts": "GitHub accounts", "claude": "Claude Code", "codex": "Codex", "portable": "Portable skills", "gita": "Gita", "figma": "Figma Bridge", "daily": "Daily updates"}

type model struct {
	home, dir, version                                       string
	width, height, page, row, frame                          int
	guided, demo, dry, loading, ready, inside, confirm, busy bool
	data                                                     snapshot
	selected                                                 map[string]bool
	note                                                     string
	plan                                                     plan
}
type pulse time.Time

func tick() tea.Cmd {
	return tea.Tick(110*time.Millisecond, func(t time.Time) tea.Msg { return pulse(t) })
}
func Run(version string, dry bool) int {
	home, e := os.UserHomeDir()
	if e != nil {
		return 1
	}
	m := &model{home: home, version: version, demo: os.Getenv("TB_TUI_DEMO") == "1", dry: dry}
	m.guide()
	if !m.demo && !dry {
		dir, e := os.MkdirTemp("", "tb-dashboard-")
		if e != nil {
			return 1
		}
		defer os.RemoveAll(dir)
		if e = unpack(dir); e != nil {
			fmt.Fprintln(os.Stderr, e)
			return 1
		}
		m.dir = dir
	}
	if _, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
func (m *model) scan(remote bool) tea.Cmd {
	m.loading = true
	home, demo := m.home, m.demo
	return func() tea.Msg { return probe(home, demo, remote) }
}
func (m *model) Init() tea.Cmd { return tea.Batch(m.scan(false), tick()) }
func (m *model) guide() {
	m.guided, m.inside = true, true
	m.open(1)
}
func (m *model) dashboard() {
	m.guided, m.inside = false, true
	m.open(0)
}
func (m *model) onboarding() bool {
	return m.data.revision == "" && (m.selected["claude"] || m.selected["codex"] || m.selected["portable"]) || m.data.needsClaude && m.selected["claude"]
}
func (m *model) required(k string) bool {
	return m.guided && (k == "accounts" && m.onboarding() || k == "gita" && m.data.gita == "" && (m.onboarding() || m.selected["accounts"]))
}
func (m *model) defaults() {
	s := m.data
	m.selected = map[string]bool{}
	if m.page == 6 {
		return
	}
	for _, k := range agentKeys {
		m.selected[k] = s.installed[k]
	}
	if m.guided && len(s.agents) > 0 {
		for _, k := range agentKeys {
			m.selected[k] = false
		}
		for _, k := range s.agents {
			for _, a := range agentKeys {
				if a == k {
					m.selected[k] = true
				}
			}
		}
	} else if s.linked {
		m.selected["portable"] = false
	}
	if !m.selected["claude"] && !m.selected["codex"] && !m.selected["portable"] {
		m.selected["claude"] = true
		m.selected["codex"] = true
	}
	m.selected["daily"] = s.scheduled || s.revision == "" || s.legacy || !m.guided && len(s.history) == 0
	m.selected["gita"] = s.gita == "" || m.page == 0 || m.page == 4 || outdated(s.gita, "1.2.1")
	m.selected["figma"] = s.figma != "" && runtime.GOOS != "linux" && (m.page != 1 || outdated(s.figma, "0.0.25"))
}
func (m *model) keys() []string {
	keys := []string{"claude", "codex", "portable", "daily", "gita", "figma"}
	if m.guided {
		keys = append(keys, "accounts")
	}
	var out []string
	for _, k := range keys {
		if k == "figma" && runtime.GOOS == "linux" {
			continue
		}
		if m.page == 6 && !m.data.installed[k] && !(k == "daily" && m.data.scheduled) && !(k == "figma" && m.data.figma != "") {
			continue
		}
		out = append(out, k)
	}
	return out
}
func (m *model) options() []string {
	switch m.page {
	case 0:
		return []string{"Update everything", "Select components", "Check for updates"}
	case 1, 6:
		return m.keys()
	case 2:
		if m.data.scheduled {
			return []string{"Check for updates", "Rebuild schedule", "Disable daily updates"}
		}
		return []string{"Enable daily updates", "Check for updates"}
	case 3:
		return []string{"Manage GitHub accounts"}
	case 4:
		return []string{"Diagnose and repair", "Refresh diagnostics"}
	case 5:
		return make([]string, len(m.data.history))
	}
	return nil
}
func (m *model) open(page int) { m.page = page; m.row = 0; m.note = ""; m.defaults() }
func (m *model) review(mode string) tea.Cmd {
	m.plan = m.build(mode)
	if len(m.plan.tasks) == 0 {
		m.note = "Select an integration to continue."
		return nil
	}
	m.confirm = true
	return nil
}
func (m *model) activate() tea.Cmd {
	if !m.ready || m.loading {
		return nil
	}
	if m.page == 1 {
		return m.review("choose")
	}
	if m.page == 6 {
		return m.review("remove")
	}
	if m.page == 5 {
		return nil
	}
	switch m.options()[m.row] {
	case "Update everything":
		m.defaults()
		return m.review("all")
	case "Select components":
		m.guide()
	case "Check for updates":
		return m.scan(true)
	case "Refresh diagnostics":
		return m.scan(false)
	case "Enable daily updates", "Rebuild schedule":
		m.defaults()
		m.selected["daily"] = true
		m.selected["gita"] = false
		m.selected["figma"] = false
		return m.review("enable")
	case "Disable daily updates":
		return m.review("disable")
	case "Manage GitHub accounts":
		return m.review("accounts")
	case "Diagnose and repair":
		m.defaults()
		return m.review("repair")
	}
	return nil
}
func (m *model) finish(err error) tea.Cmd {
	if m.plan.cancel != nil {
		m.plan.cancel()
		m.plan.cancel = nil
	}
	t := m.plan.tasks[m.plan.at]
	if !m.demo && !m.dry {
		recordAction(m.home, t, err == nil)
	}
	state := "Done"
	if m.dry || m.demo {
		state = "Preview"
	}
	if err != nil {
		state = "Failed"
		m.plan.log = append(m.plan.log, err.Error())
	}
	m.plan.results = append(m.plan.results, state)
	m.plan.at++
	if err != nil && t.mode == "gita" {
		for m.plan.running() && (m.plan.tasks[m.plan.at].mode == "full" || m.plan.tasks[m.plan.at].mode == "accounts") {
			m.plan.results = append(m.plan.results, "Skipped")
			m.plan.at++
		}
	}
	return m.next()
}
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = v.Width
		m.height = v.Height
	case pulse:
		m.frame++
		return m, tick()
	case snapshot:
		m.ready = true
		m.loading = false
		m.data = v
		m.note = v.status
		m.defaults()
		m.row = min(m.row, max(0, len(m.options())-1))
	case line:
		m.plan.log = append(m.plan.log, string(v))
		if len(m.plan.log) > 300 {
			m.plan.log = m.plan.log[1:]
		}
		return m, wait(m.plan.events)
	case recoveryResult:
		m.plan.prepared = true
		m.plan.cancel = nil
		m.plan.backup = v.backup
		if v.backup != "" {
			m.plan.log = append(m.plan.log, "Backup saved at "+v.backup)
			recordAction(m.home, task{label: "Backup · " + filepath.Base(filepath.Dir(v.backup))}, true)
		}
		if v.err != nil {
			return m, m.finish(v.err)
		}
		return m, m.next()
	case result:
		return m, m.finish(v.err)
	case tea.MouseMsg:
		if m.guided && v.Action == tea.MouseActionPress && v.Button == tea.MouseButtonLeft {
			start := railWidth(m.width) + max(2, min(7, (m.width-railWidth(m.width))/22))
			if m.busy && !m.plan.running() && (v.Y == m.height-4 || (m.width >= 88 && v.X < 24 && v.Y == 15)) {
				if v.Y == m.height-4 && v.X >= start+23 {
					return m, tea.Quit
				}
				m.busy = false
				m.dashboard()
				return m, nil
			}
			if !m.busy && !m.confirm && ((m.width >= 88 && v.X < 24 && v.Y == 15) || (v.Y == m.height-4 && v.X >= start+23)) {
				m.dashboard()
				return m, nil
			}
		}
		if v.Action == tea.MouseActionPress && v.Button == tea.MouseButtonLeft && v.Y == m.height-4 {
			start := 0
			if m.width >= 88 {
				start = 24
			}
			start += max(2, min(7, (m.width-start)/22))
			if m.confirm && v.X >= start && v.X < start+23 {
				return m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
			}
			if m.confirm && v.X >= start+23 {
				m.confirm = false
				return m, nil
			}
			if !m.busy && !m.confirm && (m.page == 1 || m.page == 6) && v.X >= start && v.X < start+23 {
				return m, m.activate()
			}
		}
		if m.busy || m.confirm || !m.ready {
			return m, nil
		}
		if v.Button == tea.MouseButtonWheelDown {
			return m, m.move(1)
		}
		if v.Button == tea.MouseButtonWheelUp {
			return m, m.move(-1)
		}
		if v.Action == tea.MouseActionPress && v.Button == tea.MouseButtonLeft {
			if m.guided && m.width >= 88 && v.X < 24 {
				return m, nil
			}
			if m.width >= 88 && v.X < 24 && v.Y >= 5 && v.Y < 5+len(pages)*2 {
				m.open((v.Y - 5) / 2)
				m.inside = true
			} else if i := v.Y - m.startRow(); i >= 0 && i < len(m.options()) && m.page != 5 {
				m.inside = true
				m.row = i
				if m.page == 1 || m.page == 6 {
					m.toggle()
				} else {
					return m, m.activate()
				}
			}
		}
	case tea.KeyMsg:
		k := v.String()
		if m.busy {
			if m.plan.running() {
				if k == "ctrl+c" && m.plan.cancel != nil {
					m.plan.cancel()
				}
				return m, nil
			}
			if m.guided {
				if k == "q" || k == "enter" || k == "ctrl+c" {
					return m, tea.Quit
				}
				if k == "esc" || k == "d" {
					m.busy = false
					m.dashboard()
				}
				return m, nil
			}
			if k == "esc" || k == "enter" || k == "q" {
				m.busy = false
				m.open(0)
				m.inside = false
			}
			return m, nil
		}
		if m.confirm {
			if k == "esc" || k == "n" || k == "q" {
				m.confirm = false
			}
			if k == "enter" && m.page != 6 || k == "y" {
				m.confirm = false
				m.busy = true
				return m, m.next()
			}
			return m, nil
		}
		if m.guided {
			switch k {
			case "esc", "left", "h", "d":
				m.dashboard()
				return m, nil
			case "tab":
				return m, m.move(1)
			case "shift+tab":
				return m, m.move(-1)
			}
			if len(k) == 1 && strings.Contains("1234567", k) {
				m.guided = false
			}
		}
		switch k {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "r":
			if !m.loading {
				return m, m.scan(false)
			}
		case "esc", "left", "h":
			if m.inside {
				m.inside = false
			} else {
				m.open(0)
			}
		case "right", "l", "enter":
			if !m.inside {
				m.inside = true
			} else {
				return m, m.activate()
			}
		case "tab", "shift+tab":
			m.inside = !m.inside
		case "up", "k":
			return m, m.move(-1)
		case "down", "j":
			return m, m.move(1)
		case " ":
			if m.page == 1 || m.page == 6 {
				m.inside = true
				m.toggle()
			}
		default:
			if len(k) == 1 && strings.Contains("1234567", k) {
				m.open(int(k[0] - '1'))
				m.inside = true
			}
		}
	}
	return m, nil
}
func (m *model) toggle() {
	keys := m.keys()
	if !m.ready || m.row >= len(keys) {
		return
	}
	k := keys[m.row]
	if m.required(k) {
		m.note = "Required for the selected setup."
		return
	}
	m.note = ""
	m.selected[k] = !m.selected[k]
	if m.data.linked && m.page == 6 && (k == "portable" || k == "codex") {
		m.selected["codex"] = m.selected[k]
		m.selected["portable"] = m.selected[k]
	}
}
func (m *model) move(d int) tea.Cmd {
	if !m.inside {
		m.open((m.page + d + len(pages)) % len(pages))
	} else if n := len(m.options()); n > 0 {
		m.row = (m.row + d + n) % n
	}
	return nil
}
