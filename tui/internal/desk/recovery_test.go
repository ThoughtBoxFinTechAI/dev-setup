package desk

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const official = "https://github.com/ThoughtBoxFinTechAI/claude-standards.git"

func gitFixture(t *testing.T, dir string, args ...string) string {
	t.Helper()
	text, err := checkoutGit(context.Background(), dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return text
}
func fixtureFile(t *testing.T, root, name, data string) {
	t.Helper()
	path := filepath.Join(root, name)
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
}
func repoFixture(t *testing.T) (string, string, func(context.Context, string, string) error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	source := filepath.Join(home, "test remote")
	gitFixture(t, home, "init", "-q", "-b", "main", source)
	for _, name := range []string{"setup.sh", "setup.ps1", "tools/setup.py", "tools/updates.py", "guide"} {
		fixtureFile(t, source, name, "original")
	}
	fixtureFile(t, source, ".gitignore", "local-only\n")
	gitFixture(t, source, "add", ".")
	gitFixture(t, source, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "main")
	clone := func(ctx context.Context, origin, dest string) error {
		if e := cloneMain(ctx, source, dest); e != nil {
			return e
		}
		_, e := checkoutGit(ctx, dest, "remote", "set-url", "origin", origin)
		return e
	}
	root := filepath.Join(home, "claude-standards")
	if e := clone(context.Background(), official, root); e != nil {
		t.Fatal(e)
	}
	return home, root, clone
}
func TestDirtyCheckoutRecovery(t *testing.T) {
	home, root, clone := repoFixture(t)
	gitFixture(t, root, "switch", "-qc", "fix/githooks-shellcheck")
	fixtureFile(t, root, "guide", "local commit")
	gitFixture(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qam", "local")
	head := gitFixture(t, root, "rev-parse", "HEAD")
	fixtureFile(t, root, "guide", "staged")
	gitFixture(t, root, "add", "guide")
	fixtureFile(t, root, "guide", "unstaged")
	fixtureFile(t, root, "documents/unreleased/work.md", "untracked")
	fixtureFile(t, root, "local-only", "ignored")
	before := gitFixture(t, root, "status", "--porcelain")
	backup, err := recoverStandards(context.Background(), home, clone)
	if err != nil || backup == "" {
		t.Fatal(backup, err)
	}
	if gitFixture(t, backup, "status", "--porcelain") != before || gitFixture(t, backup, "rev-parse", "HEAD") != head || gitFixture(t, backup, "branch", "--show-current") != "fix/githooks-shellcheck" || gitFixture(t, backup, "show", ":guide") != "staged" {
		t.Fatal("backup lost index or branch")
	}
	for path, want := range map[string]string{"guide": "unstaged", "documents/unreleased/work.md": "untracked", "local-only": "ignored"} {
		if read(filepath.Join(backup, path)) != want {
			t.Fatal(path)
		}
	}
	if read(filepath.Join(root, "guide")) != "original" || gitFixture(t, root, "branch", "--show-current") != "main" || gitFixture(t, root, "status", "--porcelain") != "" {
		t.Fatal("replacement not clean")
	}
	if b, err := recoverStandards(context.Background(), home, clone); err != nil || b != "" {
		t.Fatal("repeated backup", b, err)
	}
}
func TestRecoveryRefusesUnsafeReplacement(t *testing.T) {
	home, root, clone := repoFixture(t)
	fixtureFile(t, root, "draft", "keep")
	failures := []func(context.Context, string, string) error{
		func(context.Context, string, string) error { return errors.New("offline") },
		func(ctx context.Context, o, d string) error {
			if err := clone(ctx, o, d); err != nil {
				return err
			}
			return os.Remove(filepath.Join(d, "setup.sh"))
		},
		func(ctx context.Context, o, d string) error {
			return clone(ctx, "https://github.com/other/repo.git", d)
		},
	}
	for _, f := range failures {
		if b, e := recoverStandards(context.Background(), home, f); e == nil || b != "" || read(filepath.Join(root, "draft")) != "keep" {
			t.Fatal(b, e)
		}
	}
	gitFixture(t, root, "remote", "set-url", "origin", "https://github.com/other/repo.git")
	if _, e := recoverStandards(context.Background(), home, clone); e == nil {
		t.Fatal("unexpected remote")
	}
}
func TestRecoveryRollback(t *testing.T) {
	home, root, clone := repoFixture(t)
	next := filepath.Join(home, "new")
	backup := filepath.Join(home, "backup")
	if e := clone(context.Background(), official, next); e != nil {
		t.Fatal(e)
	}
	fixtureFile(t, root, "draft", "keep")
	e := activate(root, next, backup, func(a, b string) error {
		if a == next {
			return errors.New("simulated swap failure")
		}
		return os.Rename(a, b)
	})
	if e == nil || read(filepath.Join(root, "draft")) != "keep" || exists(backup) {
		t.Fatal("did not restore original checkout")
	}
}
