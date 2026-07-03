# UC5 — AI-Dispatched Missions

Operator types a goal in plain English; the LLM planner decomposes it into skill assignments.

## What this demonstrates
- Natural-language mission planning via the LLM Mission Planner
- Tool-use loop: the LLM calls `list_robots`, `list_skills`, `assign_skill`
- Review-before-execute: plan is returned for operator approval before tasks are queued

## Prerequisites

```bash
# Set at least one LLM provider:
export LLM_PROVIDER=anthropic    # or openai, openrouter, ollama
export LLM_API_KEY=sk-ant-...    # not required for ollama
```

## Example goals

```bash
BASE=http://localhost:8080

# UC1-style warehouse
curl -X POST $BASE/api/v1/missions -H 'Content-Type: application/json' \
  -d '{"goal": "Move three pallets from receiving dock to zone B using mobile robots"}'

# UC2-style survey
curl -X POST $BASE/api/v1/missions -H 'Content-Type: application/json' \
  -d '{"goal": "Survey the northern field using all available drones, dividing the area equally"}'

# UC4-style inspection
curl -X POST $BASE/api/v1/missions -H 'Content-Type: application/json' \
  -d '{"goal": "Inspect turbine sections 1–4 for blade damage and compile a report"}'
```

## Review and execute

```bash
# Get the planned steps
MISSION_ID=$(curl -s $BASE/api/v1/missions | jq -r '.[0].id')
curl -s $BASE/api/v1/missions/$MISSION_ID | jq '.steps'

# Execute once satisfied with the plan
curl -X POST $BASE/api/v1/missions/$MISSION_ID/execute
```

## Supported providers

| Provider | `LLM_PROVIDER` | Notes |
|----------|---------------|-------|
| Anthropic Claude | `anthropic` | Set `ANTHROPIC_API_KEY` |
| OpenAI GPT | `openai` | Set `OPENAI_API_KEY` |
| OpenRouter | `openrouter` | Set `LLM_API_KEY`, optionally `LLM_MODEL` |
| Ollama (local) | `ollama` | Run Ollama at `http://localhost:11434`; no key needed |
