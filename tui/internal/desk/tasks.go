package desk

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"github.com/ThoughtBoxFinTechAI/dev-setup/tui/internal/gita"
	tea "github.com/charmbracelet/bubbletea"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

//go:embed assets/*
var assets embed.FS

type task struct{ label, mode, agents, schedule string }
type result struct{ err error }
type line string
type plan struct {
	prepared bool
	backup   string
	tasks    []task
	at       int
	results  []string
	log      []string
	events   chan tea.Msg
	cancel   context.CancelFunc
}

// Selection scopes this setup run. Only an explicit disable clears the job.
func (p plan) dailyAgents(existing []string) []string {
	active := slices.Clone(existing)
	for _, t := range p.tasks {
		if t.mode == "disable" {
			return nil
		}
		if t.mode != "remove" && t.mode != "standards" && t.mode != "full" {
			continue
		}
		if t.schedule == "keep" && len(active) == 0 {
			continue
		}
		for _, agent := range strings.Split(t.agents, ",") {
			if t.mode == "remove" || t.schedule == "off" {
				active = slices.DeleteFunc(active, func(k string) bool { return k == agent })
			} else if !slices.Contains(active, agent) {
				active = append(active, agent)
			}
		}
	}
	slices.Sort(active)
	return active
}
func (p *plan) running() bool          { return p.at < len(p.tasks) }
func (p *plan) add(label, mode string) { p.tasks = append(p.tasks, task{label, mode, "", "keep"}) }
func (m *model) build(mode string) plan {
	var p plan
	s := m.data
	if mode == "disable" {
		p.add("Disable daily updates", "disable")
		return p
	}
	if mode == "accounts" {
		if s.gita == "" {
			p.add("Install Gita", "gita")
		}
		p.tasks = append(p.tasks, task{"Manage GitHub accounts", "accounts", "portable", "keep"})
		return p
	}

	var names []string
	for _, key := range agentKeys {
		if m.selected[key] {
			names = append(names, key)
		}
	}
	agents := strings.Join(names, ",")
	if mode == "remove" {
		if agents != "" {
			p.tasks = append(p.tasks, task{"Remove " + agents, "remove", agents, "keep"})
		}
		if m.selected["daily"] && s.scheduled {
			p.add("Disable daily updates", "disable")
		}
		if m.selected["figma"] {
			p.add("Disconnect Figma bridge", "disconnect")
		}
		return p
	}

	accounts := m.guided && m.selected["accounts"] && !m.onboarding()
	if m.selected["gita"] || ((accounts || m.onboarding()) && s.gita == "") {
		p.add("Install or verify Gita", "gita")
	}
	if accounts {
		p.tasks = append(p.tasks, task{"Manage GitHub accounts", "accounts", "portable", "keep"})
	}
	if agents != "" {
		action := "standards"
		label := "Update standards"
		if m.onboarding() {
			action = "full"
			label = "Set up accounts and standards"
		}
		if mode == "repair" && action != "full" {
			label = "Repair guides, skills and legacy settings"
		}
		schedule := "keep"
		if m.selected["daily"] {
			schedule = "on"
		} else if s.scheduled && mode == "choose" {
			schedule = "off"
		}
		p.tasks = append(p.tasks, task{label + " · " + agents, action, agents, schedule})
	} else if m.selected["daily"] && !s.scheduled {
		return plan{}
	}
	if m.selected["figma"] {
		p.add("Install Figma bridge", "figma")
	}
	return p
}
func (m *model) next() tea.Cmd {
	if !m.plan.running() {
		return m.scan(false)
	}
	t := m.plan.tasks[m.plan.at]
	if m.demo || m.dry {
		return tea.Tick(350*time.Millisecond, func(time.Time) tea.Msg { return result{} })
	}

	if !m.plan.prepared && (t.mode == "standards" || t.mode == "full") {
		home := m.home
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		m.plan.cancel = cancel
		m.plan.log = append(m.plan.log, "Checking the standards checkout before updating…")
		return func() tea.Msg {
			defer cancel()
			backup, err := recoverStandards(ctx, home, cloneMain)
			return recoveryResult{backup, err}
		}
	}
	if t.mode == "disconnect" {
		home := m.home
		return func() tea.Msg { return result{disconnect(home)} }
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.plan.cancel = cancel
	var cmd *exec.Cmd
	interactive := t.mode == "accounts" || t.mode == "full"
	if interactive {
		bin, err := os.Executable()
		if err != nil {
			return func() tea.Msg { return result{err} }
		}
		cmd = exec.CommandContext(ctx, bin, filepath.Join(m.dir, "thoughtbox-onboarding.json"))
	} else if t.mode == "standards" && m.plan.backup != "" {
		// The verified clone is already at origin/main. Do not require another
		// network round trip after the original checkout has been moved.
		root := filepath.Join(m.home, "claude-standards")
		if runtime.GOOS == "windows" {
			cmd = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "RemoteSigned", "-File", filepath.Join(root, "setup.ps1"), "--apply-current", "--agents", t.agents)
		} else {
			cmd = exec.CommandContext(ctx, "bash", filepath.Join(root, "setup.sh"), "--apply-current", "--agents", t.agents)
		}
		cmd.Dir = root
	} else if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "RemoteSigned", "-File", filepath.Join(m.dir, "install.ps1"))
	} else {
		cmd = exec.CommandContext(ctx, "bash", filepath.Join(m.dir, "install.sh"))
	}
	paths := []string{filepath.Join(m.home, ".gita", "bin"), filepath.Join(m.home, ".local", "bin"), os.Getenv("PATH")}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=Never", "TB_SETUP_MODE="+t.mode, "TB_AGENTS="+t.agents, "TB_AUTO_UPDATE="+t.schedule, "TB_FIGMA=0", "TB_TUI=0", "PATH="+strings.Join(paths, string(os.PathListSeparator)))
	if interactive {
		cmd.Env = append(cmd.Env, "TB_WIZARD_CHILD=1")
		return tea.ExecProcess(cmd, func(err error) tea.Msg { return result{err} })
	}
	ch := make(chan tea.Msg, 32)
	m.plan.events = ch
	go func() {
		r, w := io.Pipe()
		cmd.Stdout = w
		cmd.Stderr = w
		go func() { err := cmd.Run(); w.CloseWithError(err) }()
		defer r.Close()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 4096), 1024*1024)
		for sc.Scan() {
			if text := strings.TrimSpace(gita.Clean(sc.Text())); text != "" {
				select {
				case ch <- line(text):
				case <-ctx.Done():
					ch <- result{ctx.Err()}
					return
				}
			}
		}
		ch <- result{sc.Err()}
	}()
	return wait(ch)
}
func wait(ch <-chan tea.Msg) tea.Cmd { return func() tea.Msg { return <-ch } }
func disconnect(home string) error {
	folder := filepath.Join(home, ".thoughtbox", "figma-mcp-bridge")
	if !exists(filepath.Join(folder, "version")) {
		return fmt.Errorf("no managed bridge found")
	}
	out, e := exec.Command("claude", "mcp", "get", "figma-bridge").Output()
	if e != nil || !strings.Contains(string(out), folder+string(os.PathSeparator)) {
		return fmt.Errorf("bridge registration is missing or customized")
	}
	if err := exec.Command("claude", "mcp", "remove", "figma-bridge", "--scope", "user").Run(); err != nil {
		return err
	}
	return os.Rename(folder, folder+".backup-"+time.Now().Format("20060102-150405"))
}
func recordAction(home string, t task, success bool) {
	status := "Done"
	if !success {
		status = "Failed"
	}
	if success && (t.mode == "standards" || t.mode == "full" || t.mode == "remove" || t.mode == "disable") {
		return
	}
	path := filepath.Join(home, ".thoughtbox", "updates")
	if os.MkdirAll(path, 0700) != nil {
		return
	}
	f, e := os.OpenFile(filepath.Join(path, "history.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e == nil {
		defer f.Close()
		_ = json.NewEncoder(f).Encode(map[string]string{"time": time.Now().Format(time.RFC3339), "action": t.label, "result": status})
	}
}
func unpack(dir string) error {
	for _, name := range []string{"install.sh", "install.ps1", "thoughtbox-onboarding.json"} {
		data, e := assets.ReadFile("assets/" + name)
		if e != nil {
			return fmt.Errorf("use the packaged dashboard or run the release build script: %w", e)
		}
		if e = os.WriteFile(filepath.Join(dir, name), data, 0600); e != nil {
			return e
		}
	}
	return nil
}
