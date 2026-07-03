// swarm-ctl is a command-line interface for the SwarmOS REST API.
// Usage: go run ./tools/swarm-ctl/ [command] [flags]
//
// Commands:
//   robots list              List all registered robots
//   robots get <id>          Get robot details and deployment history
//   skills list              List all registered skills
//   skills upload <onnx> <manifest>  Upload a skill
//   skills deploy <skill-id> [robot-ids...] [--param key=value...]  Deploy a skill to robots
//   fleet status             Get fleet summary statistics
//   federated rounds         List aggregation rounds
//   tasks list <robot-id>    List tasks queued for a robot
//   tasks cancel <task-id>   Cancel a queued task
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
)

var (
	baseURL = envOr("SWARM_URL", "http://localhost:8080")
	apiKey  = envOr("SWARM_API_KEY", "")
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "robots":
		robotsCmd(os.Args[2:])
	case "skills":
		skillsCmd(os.Args[2:])
	case "fleet":
		fleetCmd(os.Args[2:])
	case "federated":
		federatedCmd(os.Args[2:])
	case "tasks":
		tasksCmd(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`swarm-ctl — SwarmOS command-line interface

Environment:
  SWARM_URL      orchestrator base URL (default: http://localhost:8080)
  SWARM_API_KEY  API key (optional)

Commands:
  robots list
  robots get <id>
  skills list
  skills upload <onnx-file> <manifest-yaml> --name NAME --version VERSION
  skills deploy <skill-id> <robot-id> [robot-id...] [--param key=value...]
  fleet status
  federated rounds
  tasks list <robot-id>
  tasks cancel <task-id>`)
}

// ── HTTP helpers ──────────────────────────────────────────────────────────────

func get(path string) ([]byte, error) {
	req, _ := http.NewRequest("GET", baseURL+path, nil)
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func post(path string, payload any) ([]byte, error) {
	b, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", baseURL+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func deleteReq(path string) ([]byte, error) {
	req, _ := http.NewRequest("DELETE", baseURL+path, nil)
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func printJSON(data []byte) {
	var v any
	json.Unmarshal(data, &v)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.Encode(v)
}

// ── Subcommands ───────────────────────────────────────────────────────────────

func robotsCmd(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: robots list | robots get <id>")
		os.Exit(1)
	}
	switch args[0] {
	case "list":
		data, err := get("/api/v1/robots")
		must(err)
		var robots []map[string]any
		json.Unmarshal(data, &robots)
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tSTATUS\tBATTERY\tCHASSIS\tSIMULATED")
		for _, r := range robots {
			fmt.Fprintf(w, "%s\t%s\t%.0f%%\t%s\t%v\n",
				str(r["id"]), str(r["status"]), num(r["battery_percent"]),
				str(r["chassis_type"]), r["is_simulated"])
		}
		w.Flush()
	case "get":
		if len(args) < 2 {
			must(fmt.Errorf("usage: robots get <id>"))
		}
		data, err := get("/api/v1/robots/" + args[1])
		must(err)
		printJSON(data)
	}
}

func skillsCmd(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: skills list | skills upload | skills deploy")
		os.Exit(1)
	}
	switch args[0] {
	case "list":
		data, err := get("/api/v1/skills")
		must(err)
		var skills []map[string]any
		json.Unmarshal(data, &skills)
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tNAME\tVERSION\tSIZE")
		for _, s := range skills {
			fmt.Fprintf(w, "%s\t%s\tv%s\t%d bytes\n",
				str(s["id"]), str(s["name"]), str(s["version"]), int(num(s["size_bytes"])))
		}
		w.Flush()

	case "upload":
		// skills upload <onnx> <manifest> --name NAME --version VERSION [--desc DESC] [--author AUTHOR]
		if len(args) < 3 {
			must(fmt.Errorf("usage: skills upload <onnx-file> <manifest-yaml> --name NAME --version VERSION"))
		}
		onnxPath := args[1]
		manifestPath := args[2]
		name, version, desc, author := "", "", "", ""
		for i := 3; i < len(args)-1; i++ {
			switch args[i] {
			case "--name":
				name = args[i+1]
			case "--version":
				version = args[i+1]
			case "--desc":
				desc = args[i+1]
			case "--author":
				author = args[i+1]
			}
		}
		if name == "" || version == "" {
			must(fmt.Errorf("--name and --version are required"))
		}

		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		addField := func(key, val string) { mw.WriteField(key, val) }
		addFile := func(field, path string) {
			fw, _ := mw.CreateFormFile(field, filepath.Base(path))
			f, err := os.Open(path)
			must(err)
			defer f.Close()
			io.Copy(fw, f)
		}
		addField("name", name)
		addField("version", version)
		addField("description", desc)
		addField("author", author)
		addFile("onnx_model", onnxPath)
		addFile("manifest", manifestPath)
		mw.Close()

		req, _ := http.NewRequest("POST", baseURL+"/api/v1/skills", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		if apiKey != "" {
			req.Header.Set("X-API-Key", apiKey)
		}
		resp, err := http.DefaultClient.Do(req)
		must(err)
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 400 {
			must(fmt.Errorf("HTTP %d: %s", resp.StatusCode, body))
		}
		fmt.Println("Skill uploaded:")
		printJSON(body)

	case "deploy":
		if len(args) < 3 {
			must(fmt.Errorf("usage: skills deploy <skill-id> <robot-id> [robot-id...] [--param key=value...]"))
		}
		skillID := args[1]
		var robotIDs []string
		params := map[string]string{}
		for i := 2; i < len(args); i++ {
			if args[i] == "--param" && i+1 < len(args) {
				i++
				kv := strings.SplitN(args[i], "=", 2)
				if len(kv) == 2 {
					params[kv[0]] = kv[1]
				}
			} else {
				robotIDs = append(robotIDs, args[i])
			}
		}
		data, err := post(fmt.Sprintf("/api/v1/skills/%s/deploy", skillID), map[string]any{
			"robot_ids": robotIDs,
			"params":    params,
		})
		must(err)
		printJSON(data)
	}
}

func fleetCmd(args []string) {
	if len(args) == 0 || args[0] == "status" {
		data, err := get("/api/v1/fleet/status")
		must(err)
		printJSON(data)
		return
	}
	fmt.Fprintf(os.Stderr, "unknown fleet subcommand: %s\n", args[0])
	os.Exit(1)
}

func federatedCmd(args []string) {
	if len(args) == 0 || args[0] == "rounds" {
		data, err := get("/api/v1/federated/rounds")
		must(err)
		var rounds []map[string]any
		json.Unmarshal(data, &rounds)
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "STATUS\tSKILL\tCONTRIBUTORS\tLOSS\tVERSION")
		for _, r := range rounds {
			fmt.Fprintf(w, "%s\t%s\t%.0f\t%.4f\t%s\n",
				str(r["status"]), truncate(str(r["skill_id"]), 12),
				num(r["num_contributors"]), num(r["aggregate_loss"]),
				truncate(str(r["new_version"]), 14))
		}
		w.Flush()
		return
	}
	fmt.Fprintf(os.Stderr, "unknown federated subcommand: %s\n", args[0])
	os.Exit(1)
}

func tasksCmd(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: tasks list <robot-id> | tasks cancel <task-id>")
		os.Exit(1)
	}
	switch args[0] {
	case "list":
		if len(args) < 2 {
			must(fmt.Errorf("usage: tasks list <robot-id>"))
		}
		data, err := get("/api/v1/robots/" + args[1] + "/tasks")
		must(err)
		var tasks []map[string]any
		json.Unmarshal(data, &tasks)
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tSKILL\tSTATUS\tPRIORITY")
		for _, t := range tasks {
			fmt.Fprintf(w, "%s\t%s\t%s\t%.0f\n",
				truncate(str(t["id"]), 12), truncate(str(t["skill_id"]), 12),
				str(t["status"]), num(t["priority"]))
		}
		w.Flush()
	case "cancel":
		if len(args) < 2 {
			must(fmt.Errorf("usage: tasks cancel <task-id>"))
		}
		// robot_id not required for delete by task ID — endpoint looks up by task ID
		fmt.Fprintf(os.Stderr, "tasks cancel: requires robot-id; usage: tasks cancel <robot-id> <task-id>\n")
		if len(args) < 3 {
			os.Exit(1)
		}
		data, err := deleteReq("/api/v1/robots/" + args[1] + "/tasks/" + args[2])
		must(err)
		printJSON(data)
	default:
		fmt.Fprintf(os.Stderr, "unknown tasks subcommand: %s\n", args[0])
		os.Exit(1)
	}
}

// ── Utilities ─────────────────────────────────────────────────────────────────

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%v", v)
}

func num(v any) float64 {
	if v == nil {
		return 0
	}
	if f, ok := v.(float64); ok {
		return f
	}
	return 0
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
