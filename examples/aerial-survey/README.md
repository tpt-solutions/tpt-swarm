# UC2 — Aerial Survey Swarm

Drones partition a target area, survey in parallel, and merge observations via P2P gossip.

## What this demonstrates
- Vision model skills (`input_type: vision`) for aerial image capture and analysis
- Multi-robot parallelism: each drone independently covers a sector
- P2P gossip to share observation summaries without centralised collection

## Skill parameters

| Parameter | Description |
|-----------|-------------|
| `sector_x_min` | Sector bounding box — western edge (metres) |
| `sector_x_max` | Sector bounding box — eastern edge (metres) |
| `altitude`     | Survey altitude in metres (default 30) |
| `overlap`      | Photo overlap fraction (default 0.3) |

## Quick start

```bash
# Upload the survey skill
swarm-ctl skills upload manifests/aerial-survey.onnx manifests/aerial-survey.yaml \
  --name aerial-survey --version 1.0.0

SKILL_ID=$(swarm-ctl skills list | grep aerial-survey | awk '{print $1}')

# Deploy to 3 drones covering 300m wide area split into thirds
swarm-ctl skills deploy $SKILL_ID drone-001 --param sector_x_min=0 --param sector_x_max=100
swarm-ctl skills deploy $SKILL_ID drone-002 --param sector_x_min=100 --param sector_x_max=200
swarm-ctl skills deploy $SKILL_ID drone-003 --param sector_x_min=200 --param sector_x_max=300
```
