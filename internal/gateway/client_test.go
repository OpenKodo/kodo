package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpenAIReasoningOmitsTemperatureAndSetsCacheKey(t *testing.T) {
	var captured map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&captured)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	c := NewClient(srv.URL, srv.URL, "test-openai-key")
	res, err := c.StreamChatWithOptions(context.Background(), ChatOptions{
		ProviderID:        "openai",
		ProviderName:      "OpenAI",
		APIFormat:         "openai-chat",
		BaseURL:           srv.URL,
		APIKey:            "test-openai-key",
		Model:             "o3-mini",
		CacheKey:          "kodo_cache_1",
		ReasoningEffort:   "high",
		SupportsReasoning: true,
	}, []Message{{Role: "user", Content: "hi"}}, nil, StreamCallbacks{})
	if err != nil {
		t.Fatalf("StreamChatWithOptions failed: %v", err)
	}
	if res.Content != "ok" {
		t.Fatalf("expected content 'ok', got %q", res.Content)
	}
	if _, hasTemp := captured["temperature"]; hasTemp {
		t.Fatalf("expected temperature omitted for reasoning model o3-mini, got %v", captured["temperature"])
	}
	if got := captured["prompt_cache_key"]; got != "kodo_cache_1" {
		t.Fatalf("expected prompt_cache_key 'kodo_cache_1' for openai provider, got %v", got)
	}
}

func TestAnthropicPreservesThinkingSignatureAndToolCacheControl(t *testing.T) {
	var captured map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&captured)
		w.Header().Set("Content-Type", "text/event-stream")
		events := []string{
			`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"step 1"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"sig_123"}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"done"}}`,
		}
		for _, ev := range events {
			fmt.Fprintf(w, "data: %s\n\n", ev)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, srv.URL, "test-anthropic-key")
	res, err := c.StreamChatWithOptions(context.Background(), ChatOptions{
		ProviderID:        "anthropic",
		ProviderName:      "Anthropic",
		APIFormat:         "anthropic-messages",
		BaseURL:           srv.URL,
		APIKey:            "test-anthropic-key",
		Model:             "claude-sonnet-4-6",
		ReasoningEffort:   "medium",
		SupportsReasoning: true,
	}, []Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "go"},
		{
			Role:              "assistant",
			Thinking:          "prior thought",
			ThinkingSignature: "sig_prev",
			ToolCalls:         []ToolCall{{ID: "toolu_1", Type: "function", Function: FunctionCall{Name: "read_file", Arguments: `{"path":"a.go"}`}}},
		},
		{Role: "tool", ToolCallID: "toolu_1", Name: "read_file", Content: "ok"},
	}, []ToolDef{
		{Type: "function", Function: FunctionDef{Name: "read_file", Description: "read", Parameters: map[string]any{"type": "object"}}},
	}, StreamCallbacks{})
	if err != nil {
		t.Fatalf("anthropic stream failed: %v", err)
	}
	if res.Reasoning != "step 1" || res.ThinkingSignature != "sig_123" || res.Content != "done" {
		t.Fatalf("unexpected stream result: %+v", res)
	}

	toolsRaw, ok := captured["tools"].([]any)
	if !ok || len(toolsRaw) != 1 {
		t.Fatalf("expected 1 tool in request, got %v", captured["tools"])
	}
	lastTool, _ := toolsRaw[0].(map[string]any)
	cc, _ := lastTool["cache_control"].(map[string]any)
	if cc["type"] != "ephemeral" {
		t.Fatalf("expected ephemeral cache_control on last tool, got %v", lastTool["cache_control"])
	}

	msgsRaw, _ := captured["messages"].([]any)
	if len(msgsRaw) < 2 {
		t.Fatalf("expected assistant message in payload, got %v", captured["messages"])
	}
	asst, _ := msgsRaw[1].(map[string]any)
	blocks, _ := asst["content"].([]any)
	if len(blocks) == 0 {
		t.Fatalf("expected assistant content blocks, got %v", asst["content"])
	}
	firstBlock, _ := blocks[0].(map[string]any)
	if firstBlock["type"] != "thinking" || firstBlock["thinking"] != "prior thought" || firstBlock["signature"] != "sig_prev" {
		t.Fatalf("expected preserved thinking block with signature, got %v", firstBlock)
	}
}
