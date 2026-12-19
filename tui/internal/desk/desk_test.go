package desk

import (
	"errors"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) *model {
	t.Helper()
	h := t.TempDir()
	m := &model{width: 110, height: 31, home: h, demo: true, version: "test"}
	m.Update(sample(h))
	return m
}
func key(m *model, k string) {
	special := map[string]tea.KeyType{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "down": tea.KeyDown, "right": tea.KeyRight, " ": tea.KeySpace}
	if code, ok := special[k]; ok {
		m.Update(tea.KeyMsg{Type: code})
		return
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
}
func TestViewport(t *testing.T) {
	m := fixture(t)
	m.data.profiles[0].Label = "long\x1b[2J" + strings.Repeat("路径", 60)
	for _, size := range [][2]int{{54, 20}, {80, 24}, {88, 24}, {98, 27}, {119, 33}, {180, 50}} {
		m.width, m.height = size[0], size[1]
		for i := range pages {
			m.open(i)
			view := m.View()
			if strings.Contains(view, "\x1b[2J") {
				t.Fatal("untrusted terminal sequence")
			}
			rows := strings.Split(view, "\n")
			if len(rows) != m.height {
				t.Fatal(i, len(rows))
			}
			for j, row := range rows {
				if lipgloss.Width(row) != m.width {
					t.Fatalf("page %d row %d at %v got %d: %q", i, j, size, lipgloss.Width(row), row)
				}
			}
		}
	}
}
func TestReviewAndCancel(t *testing.T) {
	m := fixture(t)
	key(m, "2")
	key(m, " ")
	key(m, "enter")
	if !m.confirm || m.plan.tasks[0].agents != "codex" {
		t.Fatal(m.plan)
	}
	key(m, "esc")
	if m.busy || m.confirm {
		t.Fatal("cancel failed")
	}
	key(m, "7")
	key(m, " ")
	key(m, "enter")
	key(m, "enter")
	if m.busy || !m.confirm {
		t.Fatal("removal needs explicit consent")
	}
	key(m, "y")
	if !m.busy || m.plan.tasks[0].mode != "remove" {
		t.Fatal(m.plan)
	}
	m.Update(result{})
	if len(m.plan.results) != 1 || m.plan.results[0] != "Preview" {
		t.Fatal(m.plan)
	}
	if files, _ := os.ReadDir(m.home); len(files) != 0 {
		t.Fatal("demo touched disk")
	}
}
func TestUpgradeAndFirstRun(t *testing.T) {
	m := fixture(t)
	m.data.revision = ""
	m.data.gita = ""
	m.data.installed = map[string]bool{}
	m.data.scheduled = false
	m.open(1)
	m.selected["claude"] = false
	p := m.build("choose")
	if len(p.tasks) != 2 || p.tasks[0].mode != "gita" || p.tasks[1].mode != "full" || p.tasks[1].agents != "codex" || p.tasks[1].schedule != "on" {
		t.Fatal(p)
	}
	m.plan = p
	m.finish(errors.New("install failed"))
	if m.plan.results[1] != "Skipped" {
		t.Fatal("missing dependency")
	}
	m.Update(sample(m.home))
	m.data.installed["claude"] = false
	m.open(1)
	p = m.build("choose")
	if len(p.tasks) != 1 || p.tasks[0].mode != "standards" || p.tasks[0].agents != "codex" {
		t.Fatal(p)
	}
	m.open(2)
	m.row = 2
	m.activate()
	if m.plan.tasks[0].mode != "disable" {
		t.Fatal("wrong schedule operation")
	}
}
func TestLocalDetection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	for name, data := range map[string]string{"codex/AGENTS.md": "<!-- claude-standards:begin -->\n<!-- claude-standards:end -->", "claude/settings.json": "CLAUDE_STANDARDS_ADMIN", ".thoughtbox/updates/last-check": "2026-12-18"} {
		p := filepath.Join(home, name)
		os.MkdirAll(filepath.Dir(p), 0700)
		if e := os.WriteFile(p, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	recordAction(home, task{label: "Test"}, false)
	s := probe(home, false, false)
	if !s.installed["codex"] || !s.installed["claude"] || !s.legacy || s.checked != "2026-12-18" || len(s.history) != 1 || s.history[0].Result != "Failed" {
		t.Fatalf("%+v", s)
	}
	if validOrigin("https://github.com/unrelated/claude-standards.git") || !validOrigin("git@github.com:ThoughtBoxFinTechAI/claude-standards.git") {
		t.Fatal("origin detection")
	}
}

func TestGuidedFlow(t *testing.T) {
	m := fixture(t)
	m.data.agents = []string{"codex"}
	m.guide()
	if !m.inside || m.selected["claude"] || !m.selected["codex"] || !strings.Contains(m.View(), "1 OF 4") {
		t.Fatal(m.selected)
	}
	m.row = len(m.keys()) - 1
	key(m, " ")
	key(m, "enter")
	if !m.confirm || len(m.plan.tasks) != 2 || m.plan.tasks[0].mode != "accounts" || m.plan.tasks[1].agents != "codex" {
		t.Fatal(m.plan)
	}
	key(m, "esc")
	if !m.selected["accounts"] || !m.guided {
		t.Fatal("selection lost")
	}
	key(m, "enter")
	key(m, "enter")
	if !m.busy || !strings.Contains(m.View(), "3 OF 4") {
		t.Fatal(m.View())
	}
	m.Update(result{})
	m.Update(result{})
	m.Update(sample(m.home))
	if !strings.Contains(m.View(), "4 OF 4") {
		t.Fatal(m.View())
	}
	key(m, "d")
	if m.guided || m.busy || m.page != 0 {
		t.Fatal("dashboard unavailable")
	}
	key(m, "down")
	key(m, "enter")
	if !m.guided {
		t.Fatal("cannot reenter setup")
	}
}
func TestGuidedDependencies(t *testing.T) {
	m := fixture(t)
	m.data = snapshot{}
	m.guide()
	if !m.required("accounts") || !m.required("gita") {
		t.Fatal(m.selected)
	}
	m.selected["claude"], m.selected["codex"], m.selected["daily"] = false, false, false
	if m.required("accounts") || m.required("gita") {
		t.Fatal("stale dependencies")
	}
}

func TestPartialSetupScheduleReview(t *testing.T) {
	m := fixture(t)
	m.guide()
	m.selected["codex"] = false
	key(m, "enter")
	if !strings.Contains(m.View(), "Daily updates after setup: claude, codex") {
		t.Fatal(m.View())
	}
	key(m, "esc")
	m.selected["daily"] = false
	key(m, "enter")
	if m.plan.tasks[0].schedule != "off" || !strings.Contains(m.View(), "Daily updates after setup: codex") {
		t.Fatal(m.View())
	}
	key(m, "esc")
	m.selected["claude"] = false
	m.selected["gita"] = true
	p := m.build("choose")
	if len(p.tasks) != 1 || p.tasks[0].mode != "gita" {
		t.Fatal(p)
	}
	if len(m.build("disable").dailyAgents(m.data.agents)) != 0 {
		t.Fatal("whole-job disable")
	}
	if strings.Join(m.data.agents, ",") != "claude,codex" {
		t.Fatal("review mutated saved agents")
	}
}
