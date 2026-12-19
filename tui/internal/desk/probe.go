// Package desk manages installed developer tools from a local-first dashboard.
package desk

import (
	"context"
	"encoding/json"
	"github.com/ThoughtBoxFinTechAI/dev-setup/tui/internal/gita"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type record struct {
	Time, Action, Result, Revision string
	Agents                         []string
}
type snapshot struct {
	home, root, revision, version, branch, gita, figma, checked, status string
	installed                                                           map[string]bool
	profiles                                                            []gita.Profile
	issues                                                              []string
	history                                                             []record
	scheduled, service, dirty, legacy, newer, linked, needsClaude       bool
	agents                                                              []string
}

func read(path string) string { b, _ := os.ReadFile(path); return strings.TrimSpace(string(b)) }
func exists(p string) bool    { _, e := os.Stat(p); return e == nil }
func location(key, fallback string) string {
	if s := os.Getenv(key); s != "" {
		return s
	}
	return fallback
}
func output(ctx context.Context, name string, args ...string) string {
	c := exec.CommandContext(ctx, name, args...)
	c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=Never")
	b, e := c.Output()
	if e != nil {
		return ""
	}
	return gita.Clean(strings.TrimSpace(string(b)))
}
func probe(home string, demo, remote bool) snapshot {
	if demo {
		return sample(home)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	s := snapshot{home: home, root: filepath.Join(home, "claude-standards"), installed: map[string]bool{}}
	base := filepath.Join(home, ".thoughtbox", "updates")
	var cfg struct {
		Agents         []string
		Root, Revision string
	}
	if json.Unmarshal([]byte(read(filepath.Join(base, "config.json"))), &cfg) == nil && len(cfg.Agents) > 0 {
		s.scheduled = true
		s.agents = cfg.Agents
		if filepath.Clean(cfg.Root) != s.root {
			s.issues = append(s.issues, "Schedule points to a different checkout")
		}
		switch runtime.GOOS {
		case "linux":
			s.service = output(ctx, "systemctl", "--user", "is-enabled", "thoughtbox-standards.timer") == "enabled"
		case "darwin":
			s.service = output(ctx, "launchctl", "list", "com.thoughtbox.standards") != ""
		case "windows":
			s.service = output(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `(Get-ScheduledTask -TaskName ('ThoughtBox Standards ' + [Security.Principal.WindowsIdentity]::GetCurrent().User.Value) -ErrorAction SilentlyContinue).State`) != ""
		}
		if !s.service {
			s.issues = append(s.issues, "Daily job missing or unavailable")
		}
	}
	s.checked = read(filepath.Join(base, "last-check"))
	for _, l := range strings.Split(read(filepath.Join(base, "history.jsonl")), "\n") {
		var r record
		if json.Unmarshal([]byte(l), &r) == nil {
			s.history = append(s.history, r)
		}
	}
	if strings.Contains(read(filepath.Join(base, "last-run.log")), "Update failed") {
		s.issues = append(s.issues, "Last daily check failed · review last-run.log")
	}
	s.version = read(filepath.Join(s.root, "VERSION"))
	if exists(filepath.Join(s.root, ".git")) {
		run := func(args ...string) string { return output(ctx, "git", append([]string{"-C", s.root}, args...)...) }
		s.revision = run("rev-parse", "HEAD")
		s.branch = run("branch", "--show-current")
		s.dirty = run("status", "--porcelain") != "" || s.branch != "main"
		if s.dirty {
			s.issues = append(s.issues, "Local work detected · automatic backup on update")
		}
		latest := run("rev-parse", "--verify", "refs/remotes/origin/main")
		if remote {
			if validOrigin(run("remote", "get-url", "origin")) {
				fields := strings.Fields(run("ls-remote", "--heads", "origin", "refs/heads/main"))
				if len(fields) > 0 {
					latest = fields[0]
					s.status = "Standards match GitHub"
					if latest != s.revision {
						s.status = "GitHub revision differs · review updates"
					}
				} else {
					s.status = "GitHub unavailable · showing local data"
				}
			} else {
				s.status = "Unexpected origin · check the standards clone"
			}
		}
		s.newer = latest != "" && latest != s.revision || cfg.Revision != "" && cfg.Revision != s.revision
		s.legacy = !exists(filepath.Join(s.root, "tools/maintenance.py"))
	}
	claude := location("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	codex := filepath.Join(location("CODEX_HOME", filepath.Join(home, ".codex")), "AGENTS.md")
	shared := filepath.Join(home, ".agents", "AGENTS.md")
	if path, e := filepath.EvalSymlinks(codex); e == nil && path == shared {
		s.linked = true
	}
	for key, f := range map[string]string{"claude": filepath.Join(claude, "CLAUDE.md"), "codex": codex, "portable": shared} {
		text := read(f)
		s.installed[key] = strings.Contains(text, "<!-- claude-standards:begin")
		if s.installed[key] && !strings.Contains(text, "<!-- claude-standards:end -->") {
			s.issues = append(s.issues, key+" · incomplete guide markers")
		}
	}
	_, cliErr := exec.LookPath("claude")
	s.needsClaude = cliErr != nil
	if s.installed["claude"] && s.needsClaude {
		s.issues = append(s.issues, "Claude CLI missing from PATH")
	}
	if s.revision == "" {
		s.issues = append(s.issues, "Standards checkout missing · use setup")
	}
	if strings.Contains(read(filepath.Join(claude, "settings.json")), "CLAUDE_STANDARDS_") {
		s.legacy = true
		s.installed["claude"] = true
	}
	if s.legacy {
		s.issues = append(s.issues, "Legacy standards detected · repair available")
	}
	if s.installed["codex"] || s.installed["portable"] {
		files, _ := filepath.Glob(filepath.Join(home, ".agents", "skills", "thoughtbox-*", "SKILL.md"))
		if len(files) < 8 {
			s.issues = append(s.issues, "Some shared skills are missing")
		}
	}
	s.figma = read(filepath.Join(home, ".thoughtbox", "figma-mcp-bridge", "version"))
	if bin, err := gita.Find(); err == nil {
		d := gita.ExecDriver{Bin: bin}
		s.gita, _ = d.Version(ctx)
		s.profiles, _ = d.Profiles(ctx)
		if s.gita == "" {
			s.issues = append(s.issues, "Gita did not start")
		}
		if doc, e := d.Doctor(ctx); e == nil {
			for _, x := range doc.Issues {
				s.issues = append(s.issues, x.Message)
			}
		}
	}
	return s
}
func validOrigin(url string) bool {
	u := strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(url, "/"), ".git"))
	for _, prefix := range []string{"https://github.com/", "git@github.com:", "ssh://git@github.com/"} {
		if u == prefix+"thoughtboxfintechai/claude-standards" {
			return true
		}
	}
	return false
}
func sample(home string) snapshot {
	return snapshot{home: home, version: "0.2.0-alpha.1", revision: "3a45f27e90", gita: "1.2.1", scheduled: true, service: true, newer: true, checked: time.Now().Format("2006-01-02"), agents: []string{"claude", "codex"}, installed: map[string]bool{"claude": true, "codex": true}, profiles: []gita.Profile{{Label: "ThoughtBox AI", SignedIn: true, GithubLogin: "demo-one"}, {Label: "ThoughtBox", SignedIn: true, GithubLogin: "demo-io"}}, history: []record{{Time: "2026-12-19T10:00", Action: "Daily check", Result: "Current", Revision: "3a45f27e90"}}}
}
