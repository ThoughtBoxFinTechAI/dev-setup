#!/usr/bin/env bash
# Simulate an old checkout and an upstream installer entirely in a temporary home.
set -euo pipefail
installer=$(cd "$(dirname "$0")/.." && pwd)/install.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp" GIT_CONFIG_NOSYSTEM=1 TB_TTY="$tmp/answers"
unset CI TB_AGENTS TB_AUTO_UPDATE TB_SETUP_MODE TB_DRY_RUN TB_SKIP_STANDARDS
mkdir "$tmp/bin"
export PATH="$tmp/bin:$PATH"
real_git=$(command -v git)
export real_git
cat > "$tmp/bin/git" <<'FAKE'
#!/usr/bin/env bash
if [[ $* == *'remote get-url origin' ]]; then
  echo https://github.com/ThoughtBoxFinTechAI/claude-standards.git
else
  exec "$real_git" "$@"
fi
FAKE
chmod +x "$tmp/bin/git"
printf '0\n' > "$TB_TTY"
bash "$installer"
git init -q -b main "$tmp/upstream"
cd "$tmp/upstream"
git config user.email test@example.invalid
git config user.name Test
echo 'exit 71' > setup.sh
git add setup.sh
git commit -qm old
git clone -q . "$tmp/claude-standards"
mkdir tools
touch tools/updates.py
cat > setup.sh <<'FAKE'
printf '%s %s %s\n' "$*" "$TB_AGENTS" "${TB_AUTO_UPDATE:-keep}" > "$HOME/result"
FAKE
git add .
git commit -qm current
printf '1\n3\ny\n' > "$TB_TTY"
bash "$installer"
grep -Fxq -- '--apply-current --agents codex codex on' "$tmp/result"
printf '1\n2\nn\n' > "$TB_TTY"
bash "$installer"
grep -Fxq -- '--apply-current --agents claude claude off' "$tmp/result"
printf '4\n' > "$TB_TTY"
bash "$installer"
grep -Fxq -- '--disable-updates claude,codex keep' "$tmp/result"
touch "$tmp/claude-standards/local"
if TB_SETUP_MODE=standards bash "$installer"; then exit 1; fi
test -f "$tmp/claude-standards/local"
echo "Standards menu checks passed"
