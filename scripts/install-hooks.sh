#!/usr/bin/env bash
# Installs a pre-commit hook that runs linting and type checks before every commit.
set -euo pipefail

HOOK_PATH="$(git rev-parse --show-toplevel)/.git/hooks/pre-commit"

cat > "$HOOK_PATH" << 'HOOK'
#!/usr/bin/env bash
set -euo pipefail
ROOT="$(git rev-parse --show-toplevel)"

echo "[pre-commit] running checks..."

# Proto lint
if command -v buf &>/dev/null; then
  (cd "$ROOT/proto" && buf lint) && echo "  ✓ buf lint" || { echo "  ✗ buf lint failed"; exit 1; }
fi

# Go vet
(cd "$ROOT/swarm-orchestrator" && go vet ./...) && echo "  ✓ go vet" || { echo "  ✗ go vet failed"; exit 1; }

# Rust clippy (only if cargo is available)
if command -v cargo &>/dev/null; then
  (cd "$ROOT/swarm-core" && cargo clippy --workspace --quiet 2>&1 | grep -E "^error" && exit 1 || true) && echo "  ✓ cargo clippy"
fi

# TypeScript type check
(cd "$ROOT/swarm-dashboard" && npm run build --silent) && echo "  ✓ dashboard build" || { echo "  ✗ dashboard type check failed"; exit 1; }

echo "[pre-commit] all checks passed"
HOOK

chmod +x "$HOOK_PATH"
echo "Pre-commit hook installed at $HOOK_PATH"
