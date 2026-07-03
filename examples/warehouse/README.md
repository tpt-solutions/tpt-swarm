# UC1 — Warehouse Automation

Parameterised pick-carry-place task chains across a mobile robot fleet.

## What this demonstrates
- Skill parameters (target shelf, target dock, max_speed)
- Task queue for multi-step per-robot job chains
- Dependency ordering (carry depends on pick completing)

## Quick start

```bash
# 1. Upload skills
swarm-ctl skills upload manifests/navigate.onnx manifests/navigate.yaml --name navigate --version 1.0.0
swarm-ctl skills upload manifests/pick.onnx manifests/pick.yaml --name pick --version 1.0.0
swarm-ctl skills upload manifests/place.onnx manifests/place.yaml --name place --version 1.0.0

# 2. Queue a pick-carry-place job on robot001
ROBOT=robot001
NAV_ID=$(swarm-ctl skills list | grep navigate | awk '{print $1}')
PICK_ID=$(swarm-ctl skills list | grep pick | awk '{print $1}')
PLACE_ID=$(swarm-ctl skills list | grep place | awk '{print $1}')

curl -X POST http://localhost:8080/api/v1/robots/$ROBOT/tasks \
  -H 'Content-Type: application/json' \
  -d "{\"skill_id\": \"$NAV_ID\", \"params\": {\"target_x\": \"5.0\", \"target_y\": \"2.0\"}, \"priority\": 3}"

curl -X POST http://localhost:8080/api/v1/robots/$ROBOT/tasks \
  -H 'Content-Type: application/json' \
  -d "{\"skill_id\": \"$PICK_ID\", \"params\": {\"shelf_id\": \"A3\", \"item_weight\": \"2.5\"}, \"priority\": 2}"

curl -X POST http://localhost:8080/api/v1/robots/$ROBOT/tasks \
  -H 'Content-Type: application/json' \
  -d "{\"skill_id\": \"$PLACE_ID\", \"params\": {\"zone\": \"dispatch\"}, \"priority\": 1}"
```

## AI dispatch (optional)
With an LLM configured:
```bash
curl -X POST http://localhost:8080/api/v1/missions \
  -H 'Content-Type: application/json' \
  -d '{"goal": "Move item from shelf A3 to dispatch zone using the nearest available mobile robot"}'
```
