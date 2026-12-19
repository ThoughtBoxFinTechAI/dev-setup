// Package setup reads the onboarding file (thoughtbox-onboarding.json), which says
// which accounts and steps the setup has. The file is pinned by checksum by the
// installers; the source is never overwritten.
package setup

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Account is one GitHub account the setup signs in.
type Account struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	EmailDomain string `json:"emailDomain"`
	Question    string `json:"question"`
}

// Step is one step of the onboarding file.
type Step struct {
	Type    string `json:"type"`
	Account string `json:"account"`
	URL     string `json:"url"`
}

// File is the parts of the onboarding file the TUI shows.
type File struct {
	Format   int       `json:"format"`
	Name     string    `json:"name"`
	Accounts []Account `json:"accounts"`
	Steps    []Step    `json:"steps"`
}

// maxFileSize caps how much of the file is read.
const maxFileSize = 1 << 20

// Load reads and checks the onboarding file at path.
func Load(path string) (*File, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the onboarding file: %w", err)
	}
	if st.Size() > maxFileSize {
		return nil, fmt.Errorf("the onboarding file is too large")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the onboarding file: %w", err)
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("the onboarding file is not valid JSON")
	}
	if len(f.Accounts) == 0 {
		return nil, fmt.Errorf("the onboarding file has no accounts")
	}
	for i := range f.Accounts {
		a := &f.Accounts[i]
		a.ID, a.Label = Sanitize(a.ID), Sanitize(a.Label)
		a.EmailDomain, a.Question = Sanitize(a.EmailDomain), Sanitize(a.Question)
		if a.ID == "" || a.Label == "" {
			return nil, fmt.Errorf("an account in the onboarding file has no id or label")
		}
	}
	return &f, nil
}

// Sanitize removes control characters (including escape sequences' introducer)
// from text that comes from a file or a program, before it is shown.
func Sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return -1
		}
		return r
	}, s)
}

// Account returns the account with the given id.
func (f *File) Account(id string) (Account, bool) {
	for _, a := range f.Accounts {
		if a.ID == id {
			return a, true
		}
	}
	return Account{}, false
}

// AgentRecipe returns a temporary Claude-free recipe for independent agents.
// Preserve unrecognised Gita fields, and never modify the authenticated source.
func AgentRecipe(path, agents string) (string, func(), error) {
	noop := func() {}
	switch agents {
	case "", "claude", "claude,codex", "codex,claude", "claude,portable", "claude,codex,portable":
		return path, noop, nil
	case "codex", "portable", "codex,portable":
	default:
		return "", noop, fmt.Errorf("unsupported TB_AGENTS selection")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", noop, err
	}
	var config map[string]any
	if err := json.Unmarshal(b, &config); err != nil {
		return "", noop, err
	}
	tools, ok := config["tools"].(map[string]any)
	if !ok {
		return "", noop, fmt.Errorf("missing tools")
	}
	delete(tools, "claude")
	steps, ok := config["steps"].([]any)
	if !ok {
		return "", noop, fmt.Errorf("missing steps")
	}
	keep := steps[:0]
	for _, step := range steps {
		obj, ok := step.(map[string]any)
		if !ok {
			return "", noop, fmt.Errorf("invalid step")
		}
		if obj["type"] != "claudeCode" {
			keep = append(keep, step)
		}
	}
	config["steps"] = keep
	f, err := os.CreateTemp("", "thoughtbox-agents-*.json")
	if err != nil {
		return "", noop, err
	}
	cleanup := func() { _ = os.Remove(f.Name()) }
	err = json.NewEncoder(f).Encode(config)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		cleanup()
		return "", noop, err
	}
	return f.Name(), cleanup, nil
}
