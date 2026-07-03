// Package llm provides a provider-agnostic LLM client used by the mission
// planner and federated insight generator. Select a provider via LLM_PROVIDER
// (anthropic | openai | openrouter | ollama). See factory.go for auto-detect
// logic and environment variable reference.
package llm

import "context"

// Message is a single turn in a conversation.
type Message struct {
	Role    string `json:"role"`    // "system" | "user" | "assistant"
	Content string `json:"content"`
}

// ToolDef describes a function the LLM may call.
type ToolDef struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// InputSchema is a JSON Schema object describing the tool's parameters.
	InputSchema map[string]any `json:"input_schema"`
}

// ToolCall is an LLM request to invoke a tool.
type ToolCall struct {
	ID    string         `json:"id"`
	Name  string         `json:"name"`
	Input map[string]any `json:"input"`
}

// Response from the LLM.
type Response struct {
	Content   string     // text content (may be empty when ToolCalls is non-empty)
	ToolCalls []ToolCall // function-call requests from the model
	StopReason string    // "end_turn" | "tool_use" | "stop" | "length"
}

// LLMClient is the provider-agnostic interface used throughout the platform.
type LLMClient interface {
	// Complete sends a conversation turn. tools may be nil/empty.
	Complete(ctx context.Context, messages []Message, tools []ToolDef) (*Response, error)
	// Provider returns a short identifier ("anthropic", "openai", etc.)
	Provider() string
	// Model returns the model name in use.
	Model() string
}
