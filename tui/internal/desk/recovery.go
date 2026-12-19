package desk

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Recovery only runs for an explicitly selected dashboard update. Never move
// project repositories or silently discard changes with a reset or clean.
type recoveryResult struct {
	backup string
	err    error
}

func checkoutGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=Never", "GIT_OPTIONAL_LOCKS=0")
	b, e := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if e != nil {
		return "", fmt.Errorf("git %s failed in %s: %w", args[0], dir, e)
	}
	return strings.TrimSpace(string(b)), nil
}

func needsBackup(ctx context.Context, root string) (bool, error) {
	branch, err := checkoutGit(ctx, root, "branch", "--show-current")
	if err != nil {
		return false, err
	}
	changes, err := checkoutGit(ctx, root, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return false, err
	}
	return branch != "main" || changes != "", nil
}

func cloneMain(ctx context.Context, origin, dest string) error {
	_, err := checkoutGit(ctx, filepath.Dir(dest), "clone", "--quiet", "--branch", "main", "--single-branch", "--", origin, dest)
	return err
}

func recoverStandards(ctx context.Context, home string, clone func(context.Context, string, string) error) (string, error) {
	root := filepath.Join(home, "claude-standards")
	info, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("preserved linked or non-directory standards path")
	}
	dot, err := os.Lstat(filepath.Join(root, ".git"))
	if err != nil || !dot.IsDir() {
		return "", errors.New("preserved non-standalone standards checkout")
	}
	dirty, err := needsBackup(ctx, root)
	if err != nil || !dirty {
		return "", err
	}
	origin, err := checkoutGit(ctx, root, "remote", "get-url", "origin")
	if err != nil || !validOrigin(origin) {
		return "", errors.New("unexpected standards origin, original checkout preserved")
	}
	trees, err := checkoutGit(ctx, root, "worktree", "list", "--porcelain")
	if err != nil || strings.Count("\n"+trees, "\nworktree ") != 1 {
		return "", errors.New("preserved standards checkout with additional worktrees")
	}
	stage, err := os.MkdirTemp(home, ".thoughtbox-prepare-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	next := filepath.Join(stage, "main")
	if err = clone(ctx, origin, next); err != nil {
		return "", fmt.Errorf("could not download standards, original preserved: %w", err)
	}
	remote, err := checkoutGit(ctx, next, "remote", "get-url", "origin")
	if err != nil || remote != origin {
		return "", errors.New("replacement origin mismatch")
	}
	revision, err := checkoutGit(ctx, next, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	upstream, err := checkoutGit(ctx, next, "rev-parse", "refs/remotes/origin/main")
	if err != nil || revision != upstream {
		return "", errors.New("replacement does not match upstream main")
	}
	dirty, err = needsBackup(ctx, next)
	if err != nil || dirty {
		return "", errors.New("expected a clean replacement on main")
	}
	for _, file := range []string{"tools/updates.py", "tools/setup.py", "setup.sh", "setup.ps1"} {
		if st, e := os.Lstat(filepath.Join(next, file)); e != nil || !st.Mode().IsRegular() {
			return "", fmt.Errorf("missing installer file %s", file)
		}
	}
	current, err := os.Lstat(root)
	if err != nil || !os.SameFile(info, current) {
		return "", errors.New("standards checkout changed during download")
	}
	if _, err = os.Lstat(filepath.Join(root, ".git", "index.lock")); !os.IsNotExist(err) {
		return "", errors.New("Git is busy, original checkout preserved")
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	// A unique private parent on the same volume keeps ignored files private and
	// lets both moves use atomic directory renames. Never clean up the original.
	parent, err := os.MkdirTemp(home, "claude-standards.backup-"+time.Now().Format("20060102-150405")+"-")
	if err != nil {
		return "", err
	}
	backup := filepath.Join(parent, "claude-standards")
	if err = activate(root, next, backup, os.Rename); err != nil {
		if os.Remove(parent) != nil {
			return backup, err
		}
		return "", err
	}
	return backup, nil
}

func activate(root, next, backup string, rename func(string, string) error) error {
	if err := rename(root, backup); err != nil {
		return fmt.Errorf("backup failed, original preserved: %w", err)
	}
	if err := rename(next, root); err != nil {
		if restore := rename(backup, root); restore != nil {
			return fmt.Errorf("could not activate or restore, original remains at %s: %w", backup, restore)
		}
		return fmt.Errorf("could not activate new checkout, original restored: %w", err)
	}
	return nil
}
