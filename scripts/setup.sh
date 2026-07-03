#!/usr/bin/env bash
# SwarmOS setup script — checks prerequisites and builds all components.
set -euo pipefail

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
ok()   { echo -e "${GREEN}✓${NC} $*"; }
fail() { echo -e "${RED}✗${NC} $*" >&2; exit 1; }
warn() { echo -e "${YELLOW}⚠${NC} $*"; }

echo "=== SwarmOS Setup ==="
echo ""

# --- Prerequisite checks ---
echo "Checking prerequisites..."

# Go 1.21+
if command -v go &>/dev/null; then
  GO_VER=$(go version | grep -oP '\d+\.\d+' | head -1)
  GO_MAJOR=$(echo "$GO_VER" | cut -d. -f1)
  GO_MINOR=$(echo "$GO_VER" | cut -d. -f2)
  if [ "$GO_MAJOR" -ge 1 ] && [ "$GO_MINOR" -ge 21 ]; then
    ok "Go $GO_VER"
  else
    fail "Go 1.21+ required, found $GO_VER"
  fi
else
  fail "Go not found — install from https://go.dev/dl/"
fi

# Rust (stable)
if command -v cargo &>/dev/null; then
  RUST_VER=$(rustc --version | awk '{print $2}')
  ok "Rust $RUST_VER"
else
  fail "Rust not found — install from https://rustup.rs/"
fi

# Node.js 18+
if command -v node &>/dev/null; then
  NODE_VER=$(node --version | sed 's/v//')
  NODE_MAJOR=$(echo "$NODE_VER" | cut -d. -f1)
  if [ "$NODE_MAJOR" -ge 18 ]; then
    ok "Node.js $NODE_VER"
  else
    fail "Node.js 18+ required, found $NODE_VER"
  fi
else
  fail "Node.js not found — install from https://nodejs.org/"
fi

# Docker
if command -v docker &>/dev/null; then
  ok "Docker $(docker --version | awk '{print $3}' | tr -d ',')"
else
  warn "Docker not found — required for 'make dev' and 'make demo'"
fi

# buf (optional, for proto regeneration)
if command -v buf &>/dev/null; then
  ok "buf $(buf --version)"
else
  warn "buf not found — 'make proto' will fail. Install: https://buf.build/docs/installation"
fi

echo ""
echo "=== Building components ==="

echo "Building Go orchestrator..."
(cd swarm-orchestrator && go build ./...) && ok "Go orchestrator built"

echo "Building dashboard..."
(cd swarm-dashboard && npm ci --silent && npm run build) && ok "Dashboard built"

echo "Building Rust agent (this may take a few minutes)..."
(cd swarm-core && cargo build --release 2>&1 | tail -5) && ok "Rust agent built"

echo ""
ok "Setup complete! Run 'make demo' to start with mock agents."
