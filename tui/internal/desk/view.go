package desk

import (
	"fmt"
	"github.com/ThoughtBoxFinTechAI/dev-setup/tui/internal/gita"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	canvas   = "#0D1220"
	rail     = "#131C30"
	panel    = "#172239"
	selected = "#223552"
	ink      = "#EEF4FF"
	muted    = "#99ADCB"
	border   = "#364968"
	mint     = "#56E1C2"
	blue     = "#99B5FF"
	gold     = "#FFC77D"
	red      = "#FF929C"
)

func paint(text, fg, bg string, bold bool) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(fg)).Background(lipgloss.Color(bg)).Bold(bold).Render(text)
}
func block(text string, n int, fg, bg string, bold bool) string {
	if n <= 0 {
		return ""
	}
	text = ansi.Truncate(gita.Clean(text), n, "…")
	return paint(text+strings.Repeat(" ", max(0, n-lipgloss.Width(text))), fg, bg, bold)
}
func pair(a, b string, w int, fg, bg, accent string) string {
	r := min(w/2, lipgloss.Width(b)+2)
	return block(a, w-r, fg, bg, true) + block(b, r, accent, bg, false)
}
func cut(s string, n int) string { return ansi.Truncate(gita.Clean(s), n, "") }
func fallback(s, v string) string {
	if s == "" {
		return v
	}
	return s
}
func (m *model) startRow() int {
	switch m.page {
	case 0:
		return 6
	case 1, 6:
		return 7
	case 2:
		return 10
	case 3:
		return 6
	case 4:
		return 6
	}
	return 7
}
func (m *model) state(k string) (string, string) {
	s := m.data
	switch k {
	case "accounts":
		if m.onboarding() {
			return "Required", blue
		}
		return fmt.Sprintf("%d profiles", len(s.profiles)), blue
	case "standards":
		if s.dirty {
			return "Backup on update", gold
		}
		if s.legacy {
			return "Migration ready", gold
		}
		if s.newer {
			return "Update available", gold
		}
		if s.revision != "" {
			return cut(s.revision, 8) + "  ·  " + s.version, blue
		}
	case "gita":
		if outdated(s.gita, "1.2.1") {
			return s.gita + " → 1.2.1", gold
		}
		if s.gita != "" {
			return s.gita, mint
		}
	case "figma":
		if outdated(s.figma, "0.0.25") {
			return s.figma + " → 0.0.25", gold
		}
		if s.figma != "" {
			return s.figma, mint
		}
	case "daily":
		if s.scheduled {
			if s.service {
				return "Enabled", mint
			}
			return "Needs repair", gold
		}
		return "Off", muted
	default:
		if s.installed[k] {
			return "Configured", mint
		}
	}
	return "Not installed", muted
}

var icons = []string{"◈", "▦", "◷", "◎", "✦", "≡", "−"}
var descriptions = []string{"Manage your tools, agent guidance and updates.", "Choose the integrations to install or update", "Keep your selected integrations in sync", "GitHub profiles managed by Gita", "Check configuration and migrate legacy hooks", "Recent checks, upgrades and repairs", "Remove managed integrations and keep personal files"}

func railWidth(w int) int {
	if w >= 88 {
		return 24
	}
	return 0
}
func (m *model) View() string {
	w, h := m.width, m.height
	if w < 1 || h < 1 {
		return ""
	}
	if w < 54 || h < 20 {
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, ansi.Truncate("Resize to 54 × 20 or larger", w, ""))
	}
	sw := railWidth(w)
	padding := max(2, min(7, (w-sw)/22))
	cw := w - sw - 2*padding
	left := make([]string, h)
	right := make([]string, h)
	for i := range left {
		left[i] = block("", sw, ink, rail, false)
		right[i] = block("", cw, ink, canvas, false)
	}
	left[1] = block("  ◢◤  ThoughtBox", sw, mint, rail, true)
	left[2] = block("      DEV  CONSOLE", sw, muted, rail, false)
	steps := []string{"Components", "Review", "Install", "Results"}
	step := 0
	if m.confirm {
		step = 1
	} else if m.busy {
		step = 2
		if !m.plan.running() {
			step = 3
		}
	}
	if m.guided {
		left[2] = block("      GUIDED SETUP", sw, muted, rail, false)
		for i, label := range steps {
			fg, bg, prefix := muted, rail, fmt.Sprintf("  %02d   ", i+1)
			if i < step {
				fg, prefix = mint, "   ✓   "
			}
			if i == step {
				fg, bg, prefix = mint, selected, "▌ "+prefix[2:]
			}
			left[5+2*i] = block(prefix+label, sw, fg, bg, i == step)
		}
		if !m.confirm && (!m.busy || !m.plan.running()) {
			left[15] = block("  D    Dashboard", sw, blue, rail, false)
		}
	} else {
		for i, v := range pages {
			fg, bg, prefix := muted, rail, "  "
			if i == m.page {
				fg, bg, prefix = mint, selected, "▌ "
			}
			left[5+i*2] = block(prefix+icons[i]+"  "+v, sw-4, fg, bg, i == m.page) + block(fmt.Sprint(i+1), min(4, sw), muted, bg, false)
		}
	}
	if h >= 24 {
		left[h-5] = block("  ───────────────────", sw, border, rail, false)
		left[h-4] = block("  "+runtime.GOOS+"  /  "+runtime.GOARCH, sw, muted, rail, false)
		left[h-3] = block("  Setup  "+m.version, sw, muted, rail, false)
	}
	put := func(y int, s string) {
		if y > 0 && y < h-2 {
			right[y] = s
		}
	}
	text := func(y int, s, fg string) { put(y, block(s, cw, fg, canvas, false)) }
	heading := func(y int, s string) { put(y, block(s, cw, blue, canvas, true)) }
	detail := func(y int, name, value, color string) { put(y, pair("  "+name, " "+value, cw, ink, panel, color)) }
	s := m.data
	title := "DEVELOPER   /   " + strings.ToUpper(pages[m.page])
	if sw == 0 {
		title = fmt.Sprintf("◢◤  ThoughtBox   %d/7  %s", m.page+1, pages[m.page])
	}
	if m.guided {
		title = fmt.Sprintf("SETUP   /   %d OF 4    %s", step+1, strings.ToUpper(steps[step]))
	}
	badge := "●  Local"
	if m.loading {
		badge = "◌  Checking"
	}
	if m.demo {
		badge = "◇  Demo"
	} else if m.dry {
		badge = "◇  Preview"
	}
	put(1, pair(title, badge, cw, muted, canvas, mint))
	name := pages[m.page]
	if m.page == 0 {
		name = "Developer environment"
	}
	put(3, block(name, cw, ink, canvas, true))
	text(4, descriptions[m.page], muted)
	hint := "↑↓ Navigate   → Open   1–7 Jump   R Refresh   Q Quit"
	if m.inside {
		hint = "↑↓ Move   Enter Select   ← Back   R Refresh   Q Quit"
	}
	if m.inside && (m.page == 1 || m.page == 6) {
		hint = "↑↓ Move   Space Toggle   Enter Review   Esc Back"
	}
	if m.guided {
		put(3, block("Set up your developer environment", cw, ink, canvas, true))
		text(4, "Choose what to install or update. Review before applying.", muted)
		hint = "↑↓ Move   Space Toggle   Enter Review   D Dashboard   Q Quit"
	}
	if !m.ready {
		text(7, "Reading installed components…", mint)
	} else if m.busy || m.confirm {
		name := "Review changes"
		if m.busy {
			name = "Applying changes"
			if !m.plan.running() {
				name = "Finished"
				if strings.Contains(strings.Join(m.plan.results, " "), "Failed") {
					name = "Finished with errors"
				}
			}
		}
		put(3, pair(name, fmt.Sprintf("%d / %d", m.plan.at, len(m.plan.tasks)), cw, ink, canvas, mint))
		n := cw * m.plan.at / max(1, len(m.plan.tasks))
		put(4, block(strings.Repeat("━", n), n, mint, canvas, false)+block(strings.Repeat("─", cw-n), cw-n, border, canvas, false))
		for i, t := range m.plan.tasks {
			status, c := "Waiting", muted
			if i < m.plan.at {
				status = m.plan.results[i]
				c = mint
				if status == "Failed" {
					c = red
				} else if status == "Skipped" {
					c = gold
				}
			} else if i == m.plan.at && m.busy {
				status = string([]rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")[m.frame%10]) + " Running"
				c = blue
			}
			if m.confirm {
				status = "Ready"
				if t.schedule == "on" {
					status = "Daily on"
				} else if t.schedule == "off" {
					status = "Daily off"
				}
			}
			detail(6+i, t.label, status, c)
		}
		y := 7 + len(m.plan.tasks)
		if m.confirm {
			daily := strings.Join(m.plan.dailyAgents(s.agents), ", ")
			text(y, "Daily updates after setup: "+fallback(daily, "Off"), blue)
			y++
			text(y, "Personal guidance and custom hooks stay in place.", muted)
			for _, t := range m.plan.tasks {
				if s.dirty && (t.mode == "full" || t.mode == "standards") {
					text(y+1, "Your existing checkout will be backed up automatically.", gold)
				}
			}
			hint = "Enter Apply changes    Esc Cancel"
			if m.page == 6 {
				hint = "Y Confirm removal    Esc Cancel"
				text(y+1, "Selected managed files will be removed.", red)
			}
			button := "  ↵  Apply changes  "
			accent := mint
			if m.page == 6 {
				button = "  Y  Confirm removal  "
				accent = red
			}
			put(h-4, block(button, 23, canvas, accent, true)+block("   Esc  Cancel", cw-23, muted, canvas, false))
			if m.demo || m.dry {
				text(y+2, "Preview only. No changes will be made.", gold)
			}
		} else {
			heading(y, "ACTIVITY")
			lines := m.plan.log
			lines = lines[max(0, len(lines)-max(1, h-y-4)):]
			for i, l := range lines {
				text(y+1+i, l, muted)
			}
			hint = "Working…    Ctrl+C Stop current step"
			if !m.plan.running() {
				hint = "Enter Return to overview    ·    Restart updated agents"
			}
		}
	} else {
		y := m.startRow()
		if m.page != 5 {
			for i, opt := range m.options() {
				fg, bg, mark := ink, panel, "  "
				if m.inside && i == m.row {
					fg, bg, mark = mint, selected, "▌ "
				}
				value, color := "→", muted
				if m.page == 1 || m.page == 6 {
					value, color = m.state(opt)
					required := m.required(opt)
					if required {
						value, color = "Required", blue
					}
					if m.selected[opt] || required {
						mark += "[✓] "
						fg = mint
					} else {
						mark += "[ ] "
					}
					opt = labels[opt]
				} else if opt == "Update everything" && s.revision == "" {
					opt = "Set up this machine"
				}
				if m.page == 0 && i == 0 && (!m.inside || m.row == 0) {
					bg = mint
					fg = canvas
					color = canvas
				}
				put(y+i, pair(mark+opt, value, cw, fg, bg, color))
			}
		}
		switch m.page {
		case 0:
			y = 10
			if h >= 27 && cw >= 61 {
				counts := 0
				for _, k := range agentKeys {
					if s.installed[k] {
						counts++
					}
				}
				signed := 0
				for _, p := range s.profiles {
					if p.SignedIn && p.SignInError == "" {
						signed++
					}
				}
				status, c := m.state("daily")
				cells := []struct{ caption, value, color string }{
					{"◈  INTEGRATIONS", fmt.Sprintf("%02d configured", counts), mint},
					{"◎  GITHUB", fmt.Sprintf("%02d connected", signed), blue},
					{"◷  DAILY CHECK", status, c},
				}
				for row := 0; row < 4; row++ {
					var out string
					for i, cell := range cells {
						width := (cw - 4) / 3
						if i == 2 {
							width = cw - 4 - width*2
						}
						if i > 0 {
							out += block("", 2, ink, canvas, false)
						}
						label, fg := "", muted
						if row == 1 {
							label = cell.caption
						}
						if row == 2 {
							label = cell.value
							fg = cell.color
						}
						out += block("  "+label, width, fg, panel, row == 2)
					}
					put(y+row, out)
				}
				y += 5
			}
			heading(y, "COMPONENTS")
			keys := []string{"standards", "claude", "codex", "gita", "daily"}
			if h >= 24 {
				keys = append(keys, "portable")
				if runtime.GOOS != "linux" {
					keys = append(keys, "figma")
				}
			}
			step := 1
			if h-y >= len(keys)*2+5 {
				step = 2
			}
			for i, k := range keys {
				v, c := m.state(k)
				name := labels[k]
				if k == "standards" {
					name = "Company standards"
				}
				row := y + 1 + i*step
				bg := panel
				if i%2 == 1 {
					bg = rail
				}
				glyph := "●"
				if c == muted {
					glyph = "○"
				}
				put(row, block("  "+glyph+" ", 4, c, bg, false)+pair(name, v, cw-4, ink, bg, c))
				if step == 2 {
					put(row+1, block("  "+strings.Repeat("─", cw-4), cw, border, canvas, false))
				}
			}
			if h >= 22 {
				if len(s.issues) > 0 {
					text(h-4, "!  "+s.issues[0], gold)
				} else {
					text(h-4, "Last daily check    "+fallback(s.checked, "No checks recorded"), muted)
				}
			}
		case 1, 6:
			count := 0
			for _, k := range m.keys() {
				if m.selected[k] || m.required(k) {
					count++
				}
			}
			heading(6, fmt.Sprintf("COMPONENTS    %02d SELECTED", count))
			if m.page == 1 {
				text(y+len(m.keys())+1, "Agent selections include the shared standards.", muted)
				if y+len(m.keys())+2 < h-4 {
					text(y+len(m.keys())+2, "Other agents keep their daily updates.", muted)
				}
			} else if len(m.keys()) == 0 {
				text(8, "No managed integrations found.", muted)
			} else {
				text(y+len(m.keys())+1, "Gita profiles, credentials and project files stay intact.", muted)
			}
		case 2:
			status, c := m.state("daily")
			detail(6, "Schedule", status, c)
			detail(7, "Last check", fallback(s.checked, "Never"), muted)
			next := "Off"
			if s.scheduled {
				now := time.Now()
				t := time.Date(now.Year(), now.Month(), now.Day(), 10, 0, 0, 0, time.Local)
				if !t.After(now) || s.checked == now.Format("2006-01-02") {
					t = t.AddDate(0, 0, 1)
				}
				next = t.Format("Mon 02 Jan · 15:04")
			}
			detail(8, "Next check", next, ink)
			text(14, "Agents    "+fallback(strings.Join(s.agents, "  ·  "), "Choose in Components"), blue)
			text(15, "Once per local date. Missed checks run on login or wake.", muted)
		case 3:
			heading(8, "GITHUB PROFILES")
			if len(s.profiles) == 0 {
				text(10, "Connect your company GitHub accounts to get started.", muted)
			}
			for i, p := range s.profiles {
				state, c := "Sign in", gold
				if p.SignedIn && p.SignInError == "" {
					state, c = "Connected", mint
				}
				detail(9+i, p.Label+"  ·  @"+p.GithubLogin, state, c)
			}
		case 4:
			heading(9, "LOCAL CHECKS")
			if len(s.issues) == 0 {
				text(10, "No local configuration issues detected.", mint)
			}
			for i, x := range s.issues {
				text(10+i, "!  "+x, gold)
			}
			text(h-4, "Repair refreshes managed files and recognized hooks.", muted)
		case 5:
			hint = "↑↓ Browse history    Esc Back    R Refresh    Q Quit"
			if len(s.history) == 0 {
				text(7, "No recorded updates yet.", muted)
			}
			start := max(0, m.row-(h-12))
			for i := start; i < len(s.history) && i-start < h-10; i++ {
				r := s.history[len(s.history)-1-i]
				bg, c := panel, mint
				if m.row == i {
					bg = selected
				}
				if r.Result == "Failed" {
					c = red
				}
				put(7+i-start, pair(" "+strings.ReplaceAll(cut(r.Time, 16), "T", " ")+"   "+r.Action, r.Revision+"  "+r.Result, cw, ink, bg, c))
			}
		}
	}
	if (m.page == 1 || m.page == 6) && !m.busy && !m.confirm && len(m.keys()) > 0 {
		c := mint
		if m.page == 6 {
			c = red
		}
		put(h-4, block("  ↵  Review selection  ", 23, canvas, c, true)+block("", cw-23, ink, canvas, false))
	}
	if m.guided {
		switch step {
		case 0:
			put(h-4, block("  ↵  Review selection", 23, canvas, mint, true)+block("   D  Dashboard", cw-23, blue, canvas, false))
		case 1:
			put(h-4, block("  ↵  Apply changes", 23, canvas, mint, true)+block("   Esc  Edit selection", cw-23, blue, canvas, false))
			hint = "Enter Apply changes    Esc Edit selection"
		case 3:
			put(h-4, block("  D  Open dashboard", 23, canvas, mint, true)+block("   Enter  Finish", cw-23, blue, canvas, false))
			hint = "Enter Finish   D Dashboard   ·   Restart updated agents"
		}
	}
	if m.busy && m.plan.backup != "" {
		text(h-3, "Saved  ~/"+filepath.Base(filepath.Dir(m.plan.backup))+"/claude-standards", mint)
	}
	if m.note != "" && !m.busy && !m.confirm {
		text(h-3, m.note, gold)
	}
	rows := make([]string, h)
	for i := range rows {
		rows[i] = left[i] + block("", padding, ink, canvas, false) + right[i] + block("", padding, ink, canvas, false)
	}
	rows[h-1] = block("  "+hint, w, blue, rail, true)
	return strings.Join(rows, "\n")
}

func outdated(current, target string) bool {
	var a, b [3]int
	if _, e := fmt.Sscanf(strings.TrimPrefix(current, "v"), "%d.%d.%d", &a[0], &a[1], &a[2]); e != nil {
		return false
	}
	if _, e := fmt.Sscanf(target, "%d.%d.%d", &b[0], &b[1], &b[2]); e != nil {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}
