package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// openaiClient implements LLMClient using the OpenAI-compatible chat completions
// API. It works for OpenAI, OpenRouter, and Ollama — all three accept the same
// request/response format; only the base URL, API key, and model name differ.
type openaiClient struct {
	provider string
	baseURL  string
	apiKey   string
	model    string
	http     *http.Client
}

func newOpenAIClient(provider, baseURL, apiKey, model string) *openaiClient {
	if model == "" {
		switch provider {
		case "openai":
			model = "gpt-4o-mini"
		case "openrouter":
			model = "openai/gpt-4o-mini"
		default:
			model = "llama3.2"
		}
	}
	if baseURL == "" {
		switch provider {
		case "openai":
			baseURL = "https://api.openai.com/v1"
		case "openrouter":
			baseURL = "https://openrouter.ai/api/v1"
		default:
			baseURL = "http://localhost:11434/v1"
		}
	}
	return &openaiClient{
		provider: provider,
		baseURL:  baseURL,
		apiKey:   apiKey,
		model:    model,
		http:     &http.Client{},
	}
}

func (c *openaiClient) Provider() string { return c.provider }
func (c *openaiClient) Model() string    { return c.model }

func (c *openaiClient) Complete(ctx context.Context, messages []Message, tools []ToolDef) (*Response, error) {
	apiMessages := make([]map[string]any, 0, len(messages))
	for _, m := range messages {
		apiMessages = append(apiMessages, map[string]any{
			"role":    m.Role,
			"content": m.Content,
		})
	}

	body := map[string]any{
		"model":    c.model,
		"messages": apiMessages,
	}
	if len(tools) > 0 {
		apiFunctions := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			apiFunctions = append(apiFunctions, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        t.Name,
					"description": t.Description,
					"parameters":  t.InputSchema,
				},
			})
		}
		body["tools"] = apiFunctions
	}

	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("openai-compatible API %d: %s", resp.StatusCode, raw)
	}

	var result struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content   *string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("parsing openai response: %w", err)
	}
	if len(result.Choices) == 0 {
		return nil, fmt.Errorf("openai returned no choices")
	}

	choice := result.Choices[0]
	out := &Response{StopReason: choice.FinishReason}
	if choice.Message.Content != nil {
		out.Content = *choice.Message.Content
	}
	for _, tc := range choice.Message.ToolCalls {
		var input map[string]any
		json.Unmarshal([]byte(tc.Function.Arguments), &input)
		out.ToolCalls = append(out.ToolCalls, ToolCall{
			ID:    tc.ID,
			Name:  tc.Function.Name,
			Input: input,
		})
	}
	return out, nil
}
