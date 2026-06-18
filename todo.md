# TPT SwarmOS — Task Tracker

## In Progress

_Nothing in progress_

---

## Phase 0: Setup

- [x] Initialize git repo + `.gitignore`
- [x] Write `README.md`
- [x] Create `proto/robot.proto` — RobotState, RobotCapabilities, RobotService
- [x] Create `proto/skill.proto` — SkillManifest, DeployRequest, SkillService
- [x] Create `proto/fleet.proto` — FleetStatus, TaskAssignment, FleetService
- [x] Create `proto/federated.proto` — ModelUpdate, AggregatedUpdate, FederatedService
- [x] Create `docker-compose.yml` (postgres, orchestrator, dashboard)
- [x] Create `todo.md`

---

## Phase 1: swarm-core (Rust)

### 1.1 — Workspace skeleton
- [x] Create `swarm-core/Cargo.toml` workspace
- [x] Scaffold crates: `agent`, `ros2-bridge`, `skill-executor`, `fed-client`, `p2p`, `proto-gen`
- [x] `proto-gen/build.rs` — tonic proto codegen

### 1.2 — ROS2 Bridge (`swarm-core/ros2-bridge/`)
- [x] `RobotAdapter` trait definition (`adapter.rs`)
- [x] `SensorObservation` and `ActionCommand` types
- [x] Generic differential-drive adapter (`differential_drive.rs`)
- [x] ROS2 subscriber loop (joint_states, odom, battery_state)
- [x] `Ros2Bridge` node management + background spin (`bridge.rs`)

### 1.3 — Skill Executor (`swarm-core/skill-executor/`)
- [x] `manifest.yaml` parser (`manifest.rs`) with `SkillManifest`, `TensorSpec`, `HardwareRequirements`
- [x] `compatible_with()` hardware requirement check
- [x] ONNX model loader + inference loop (`executor.rs`)
- [x] Sensor observation → f32 tensor conversion
- [x] ONNX output → `ActionCommand` (linear_x, angular_z)
- [x] `stop()` via tokio watch channel + zero-velocity on shutdown

### 1.4 — Agent Daemon (`swarm-core/agent/`)
- [x] `swarm-agent.toml` config + env var override (`config.rs`)
- [x] gRPC channel (lazy connect, TLS-ready)
- [x] `Register` call on startup, assigned robot ID
- [x] 500ms heartbeat loop (`StreamTelemetry`)
- [x] Orchestrator command handler (deploy / cancel skill)
- [x] ONNX download via `SkillService.DeploySkill` chunked stream
- [x] `ctrl+c` / SIGTERM graceful shutdown

### 1.5 — P2P Gossip Client (`swarm-core/p2p/`)
- [x] libp2p node (TCP + Noise + Yamux)
- [x] GossipSub topic `swarm/skill-updates`
- [x] mDNS peer discovery
- [x] `ModelUpdateMessage` JSON wire format
- [x] Inbound message channel + publish API

### 1.6 — Federated Learning Client (`swarm-core/fed-client/`)
- [x] `FederatedClient` struct (gRPC + skill cache dir)
- [x] `submit_update()` — upload gradient delta
- [x] `watch_aggregated_updates()` — stream aggregated models, persist delta to cache

---

## Phase 2: swarm-orchestrator (Go)

### 2.1 — Project skeleton
- [x] `go.mod` with all deps
- [x] `cmd/orchestrator/main.go` entry point
- [x] Config via env vars (`internal/config/`)
- [x] Graceful shutdown (context + SIGTERM)

### 2.2 — Database (`internal/db/`)
- [x] GORM connection + auto-migrate (`db.go`)
- [x] `Robot` model
- [x] `Skill` model
- [x] `Deployment` model
- [x] `ModelUpdate` model
- [x] `AggregationRound` model
- [x] `StringSlice` custom type for JSON-in-SQL (`types.go`)

### 2.3 — Fleet API (`internal/fleet/`)
- [x] `GET /api/v1/robots`
- [x] `GET /api/v1/robots/:id`
- [x] `POST /api/v1/robots/:id/assign`
- [x] `GET /api/v1/fleet/status`
- [x] `GET /ws/telemetry` — WebSocket broadcast hub

### 2.4 — Skill Registry (`internal/registry/`)
- [x] `GET /api/v1/skills`
- [x] `POST /api/v1/skills` (multipart: ONNX + manifest.yaml)
- [x] `GET /api/v1/skills/:id`
- [x] `GET /api/v1/skills/:id/download`
- [x] `POST /api/v1/skills/:id/deploy`
- [x] ONNX file storage (local filesystem)

### 2.5 — gRPC Server (`internal/grpcserver/`)
- [x] `RobotService.Register`
- [x] `RobotService.Heartbeat` → WebSocket broadcast
- [x] `RobotService.StreamTelemetry`
- [x] `SkillService.DeploySkill` — stream 64KB ONNX chunks
- [x] `SkillService.AcknowledgeDeploy`
- [x] `SkillService.ReportExecution`
- [x] `FederatedService.SubmitUpdate`
- [x] `FederatedService.StreamAggregatedUpdates`

### 2.6 — Federated Learning (`internal/federated/`)
- [x] Aggregation round manager (time window + min-updates)
- [x] FedAvg implementation (weighted float32 tensor average)
- [x] REST API: `GET /api/v1/federated/rounds`, `GET /api/v1/federated/rounds/:id`

### 2.7 — P2P Gossip Server (`internal/p2p/`)
- [x] go-libp2p node with GossipSub
- [x] Inbound message channel
- [x] Health ticker → WebSocket broadcast (peer count every 5s)

### 2.8 — Simulation Bridge (`internal/sim/`)
- [x] `POST /api/v1/sim/launch`
- [x] `GET /api/v1/sim/status`
- [x] `POST /api/v1/sim/stop`
- [x] Gazebo subprocess management + log streaming WebSocket (`/ws/sim-logs`)

### 2.9 — Dockerfile
- [x] Multi-stage Dockerfile (Go builder → Alpine)

---

## Phase 3: swarm-dashboard (TypeScript)

### 3.1 — Scaffold
- [x] Vite + React + TypeScript project config
- [x] Tailwind CSS + dark theme CSS vars
- [x] `lib/api.ts` — typed REST client for all endpoints
- [x] `hooks/useTelemetry.ts` — WebSocket hook (auto-reconnect)
- [x] App shell: sidebar nav + react-router-dom routes
- [x] TanStack Query provider

### 3.2 — Fleet View (`/fleet`)
- [x] Robot card grid (name, chassis, battery bar, status badge, pose)
- [x] Live telemetry via `useTelemetry` WebSocket hook
- [x] Fleet summary stat cards (total, online, idle, executing, simulated)

### 3.3 — Skill Registry View (`/skills`)
- [x] Skill list with upload form (drag-drop ONNX + manifest)
- [x] Deploy dialog with robot selector

### 3.4 — Simulation View (`/simulation`)
- [x] World / robot-type / count form
- [x] Launch / Stop buttons
- [x] Live Gazebo log stream via WebSocket

### 3.5 — Federated Learning View (`/federated`)
- [x] Stat cards (total rounds, completed, active, P2P peers)
- [x] Aggregate loss AreaChart (recharts)
- [x] Aggregation round list with status badges

### 3.6 — Dockerfile + nginx.conf
- [x] Multi-stage Dockerfile (Node builder → nginx)
- [x] nginx reverse proxy for `/api/` and `/ws/`

---

## Phase 4: Simulation Assets (Gazebo)

- [x] `sim/worlds/warehouse.world` — indoor logistics (walls, shelving)
- [x] `sim/worlds/outdoor.world` — pothole/solar panel scenario
- [x] `sim/models/generic_biped/model.urdf` — 14-DOF humanoid + ROS2 plugins
- [x] `sim/models/generic_drone/model.urdf` — quadrotor + camera + rotor model
- [x] `sim/launch/sim_launch.py` — parameterized launcher (world, count, type, orch addr)

---

## Phase 5: Integration & Verification

- [x] `buf generate` — Go proto stubs generated (`proto/gen/*.pb.go`)
- [x] `cargo check` on swarm-core — passes (warnings only)
- [x] `npm install && npm run build` on swarm-dashboard — builds clean
- [x] Fixed: `ort::Session` import path (`ort::session::Session`)
- [x] Fixed: `inputs!` macro now uses `TensorRef::from_array_view()`
- [x] Fixed: `Session::builder()` errors mapped via `.map_err()` (ort::Error not Send+Sync)
- [x] Fixed: session wrapped in `std::sync::Mutex` for `&self` inference
- [x] Fixed: `import.meta.env` TypeScript — added `vite/client` types
- [x] Fixed: `vite.config.ts` `__dirname` / `path` — added `@types/node` + `"node"` types
- [x] Fixed: `avgContributors` unused variable — added to Federated stats grid
- [x] Fixed: `proto/buf.gen.yaml` created for Go codegen
- [x] Fixed: `go.mod` missing `go-libp2p-pubsub` dependency added
- [x] Fixed: `grpcserver/server.go` `Clauses()` → `Save()` (GORM)
- [ ] `docker-compose up` smoke test (postgres + orchestrator + dashboard) — **BLOCKED: Docker Desktop not installed**
- [x] `go build ./...` on swarm-orchestrator — passes clean (fixed: `p2p/server.go` `MsgIdFunction` signature `*pubsub.Message` → `*pb.Message` for go-libp2p-pubsub v0.11)
- [x] `go mod tidy` — `go.sum` generated, all deps resolved
- [x] Created `skills/warehouse_nav_stub.onnx` + `skills/manifest.yaml` (stub skill for upload test)
- [ ] Launch 3 simulated warehouse robots via `sim_launch.py` — **BLOCKED: Gazebo + ROS2 Humble (Linux) not available on this machine**
- [ ] Confirm robots appear in dashboard fleet view — depends on docker-compose
- [ ] Upload sample ONNX skill stub — assets ready in `skills/`; needs running orchestrator
- [ ] Deploy skill to simulated robots — needs running orchestrator + sim
- [ ] Confirm skill executes (robots move in Gazebo) — needs Gazebo
- [ ] Trigger federated learning round, confirm model version bumps — needs running stack
- [ ] Kill orchestrator, confirm P2P gossip continues — needs running stack

---

## Completed

- [x] Write `spec.txt` (project vision)
- [x] Architecture design & technology selection
- [x] All Phase 0–4 tasks above
