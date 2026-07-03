.PHONY: proto build build-go build-rust build-dashboard dev demo test smoke clean

# ── Code generation ────────────────────────────────────────────────────────────
proto:
	cd proto && buf generate

# ── Build all components ───────────────────────────────────────────────────────
build: build-go build-rust build-dashboard

build-go:
	cd swarm-orchestrator && go build ./...

build-rust:
	cd swarm-core && cargo build --release

build-dashboard:
	cd swarm-dashboard && npm ci && npm run build

# ── Development ───────────────────────────────────────────────────────────────
# Starts postgres + orchestrator in Docker, then the Vite dev server locally.
dev:
	docker compose up postgres orchestrator -d
	cd swarm-dashboard && npm run dev

# ── Demo (no hardware required) ───────────────────────────────────────────────
demo:
	docker compose -f docker-compose.demo.yml up --build

demo-down:
	docker compose -f docker-compose.demo.yml down -v

# ── Tests ─────────────────────────────────────────────────────────────────────
test: test-go test-rust

test-go:
	cd swarm-orchestrator && go test ./...

test-rust:
	cd swarm-core && cargo test --workspace

# ── Smoke test (requires Docker) ──────────────────────────────────────────────
smoke:
	@echo "Starting smoke test stack..."
	docker compose -f docker-compose.demo.yml up -d --build
	@echo "Waiting 20s for services to be ready..."
	@sleep 20
	@echo "Checking orchestrator health..."
	@curl -sf http://localhost:8080/healthz || (docker compose -f docker-compose.demo.yml down -v && exit 1)
	@echo "Smoke test passed."
	docker compose -f docker-compose.demo.yml down -v

# ── Cleanup ───────────────────────────────────────────────────────────────────
clean:
	cd swarm-orchestrator && go clean ./...
	cd swarm-core && cargo clean
	cd swarm-dashboard && rm -rf dist node_modules/.cache
