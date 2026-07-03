# UC4 — Autonomous Inspection

Vision-model skills detect defects; anomaly alerts fire; LLM generates inspection report.

## What this demonstrates
- Vision skill (`input_type: vision`) for defect detection from camera frames
- Anomaly detection: REPEATED_SKILL_FAILURE alert if detection fails repeatedly
- LLM inspection report generated from mission execution results

## Quick start

```bash
# 1. Upload the defect detection skill
swarm-ctl skills upload manifests/defect-detect.onnx manifests/defect-detect.yaml \
  --name defect-detect --version 1.0.0

# 2. Plan and execute an inspection mission via the AI dispatcher
curl -X POST http://localhost:8080/api/v1/missions \
  -H 'Content-Type: application/json' \
  -d '{"goal": "Inspect all four pipeline sections for corrosion using the available inspection robots"}'

# 3. After the mission, generate a structured report
MISSION_ID=$(curl -s http://localhost:8080/api/v1/missions | jq -r '.[0].id')
curl -X POST http://localhost:8080/api/v1/missions/$MISSION_ID/report
```

## Environment variables required

```bash
LLM_PROVIDER=anthropic     # or openai, openrouter, ollama
LLM_API_KEY=sk-...
```
