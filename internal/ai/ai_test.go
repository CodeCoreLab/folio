package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStreamOpenAICollectsDeltas(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-test" {
			t.Errorf("auth = %q", got)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hel\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"lo\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	var streamed string
	full, err := Stream(context.Background(), Config{Provider: "openai", BaseURL: srv.URL + "/v1", APIKey: "sk-test", Model: "m"},
		RewriteMessages("润色", "hello"), func(d string) { streamed += d })
	if err != nil {
		t.Fatal(err)
	}
	if full != "Hello" || streamed != "Hello" {
		t.Errorf("full=%q streamed=%q", full, streamed)
	}
}

func TestStreamOllamaCollectsLines(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("path = %s", r.URL.Path)
		}
		fmt.Fprint(w, "{\"message\":{\"content\":\"你\"},\"done\":false}\n")
		fmt.Fprint(w, "{\"message\":{\"content\":\"好\"},\"done\":true}\n")
	}))
	defer srv.Close()

	full, err := Stream(context.Background(), Config{Provider: "ollama", BaseURL: srv.URL, Model: "qwen"}, RewriteMessages("x", "y"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if full != "你好" {
		t.Errorf("full=%q", full)
	}
}

func TestStreamAnthropicSendsSystemAndReadsDeltas(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("x-api-key"); got != "sk-ant" {
			t.Errorf("key = %q", got)
		}
		if got := r.Header.Get("anthropic-version"); got == "" {
			t.Error("missing anthropic-version")
		}
		var body struct {
			Model    string    `json:"model"`
			System   string    `json:"system"`
			Stream   bool      `json:"stream"`
			Messages []Message `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("body: %v", err)
		}
		if body.Model != "claude" || !body.Stream || body.System != SystemPrompt {
			t.Errorf("body = %+v", body)
		}
		if len(body.Messages) != 1 || body.Messages[0].Role != "user" {
			t.Errorf("messages = %+v", body.Messages)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"你好\"}}\n\n")
		fmt.Fprint(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	defer srv.Close()

	var streamed string
	full, err := Stream(context.Background(), Config{Provider: "anthropic", BaseURL: srv.URL, APIKey: "sk-ant", Model: "claude"},
		RewriteMessages("润色", "hi"), func(d string) { streamed += d })
	if err != nil {
		t.Fatal(err)
	}
	if full != "你好" || streamed != "你好" {
		t.Errorf("full=%q streamed=%q", full, streamed)
	}
}

func TestStreamGeminiSendsSystemInstructionAndReadsParts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta/models/gemini-pro:streamGenerateContent" || r.URL.Query().Get("alt") != "sse" {
			t.Errorf("url = %s", r.URL.String())
		}
		if got := r.Header.Get("x-goog-api-key"); got != "AIza" {
			t.Errorf("key = %q", got)
		}
		var body struct {
			SystemInstruction struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"systemInstruction"`
			Contents []struct {
				Role  string `json:"role"`
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"contents"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("body: %v", err)
		}
		if len(body.SystemInstruction.Parts) != 1 || body.SystemInstruction.Parts[0].Text != SystemPrompt {
			t.Errorf("system = %+v", body.SystemInstruction)
		}
		if len(body.Contents) != 1 || body.Contents[0].Role != "user" {
			t.Errorf("contents = %+v", body.Contents)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Hel\"}]}}]}\n\n")
		fmt.Fprint(w, "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"lo\"}]}}]}\n\n")
	}))
	defer srv.Close()

	full, err := Stream(context.Background(), Config{Provider: "gemini", BaseURL: srv.URL, APIKey: "AIza", Model: "gemini-pro"},
		RewriteMessages("润色", "hi"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if full != "Hello" {
		t.Errorf("full=%q", full)
	}
}

func TestProvidersCoverStreamDispatch(t *testing.T) {
	if len(Providers) != 4 {
		t.Fatalf("providers = %d, want 4", len(Providers))
	}
	for _, p := range Providers {
		if p.ID == "" || p.Name == "" || p.DefaultBase == "" {
			t.Errorf("incomplete provider %+v", p)
		}
		if got, ok := ProviderByID(p.ID); !ok || got != p {
			t.Errorf("ProviderByID(%q) = %+v, %v", p.ID, got, ok)
		}
		// Every advertised provider must reach a real protocol rather than the
		// unknown-provider error; an unreachable host fails later, not here.
		if _, err := Stream(context.Background(), Config{Provider: p.ID}, nil, nil); err == nil || err.Error() == fmt.Sprintf("ai: unknown provider %q", p.ID) {
			t.Errorf("provider %q not dispatched: %v", p.ID, err)
		}
	}
}

func TestStreamReportsHTTPFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer srv.Close()

	_, err := Stream(context.Background(), Config{Provider: "openai", BaseURL: srv.URL, APIKey: "k", Model: "m"}, nil, nil)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestStreamRejectsEmptyModel(t *testing.T) {
	if _, err := Stream(context.Background(), Config{}, nil, nil); err == nil {
		t.Fatal("expected error for empty model")
	}
}

func TestRewriteMessagesCarriesSelection(t *testing.T) {
	msgs := RewriteMessages("翻译成英文", "你好")
	if len(msgs) != 2 || msgs[0].Role != "system" {
		t.Fatalf("messages = %+v", msgs)
	}
	if msgs[1].Content != "翻译成英文\n\n<TEXT>\n你好\n</TEXT>" {
		t.Errorf("user content = %q", msgs[1].Content)
	}
}

func TestExtractReplacement(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"plain", "  hello  ", "hello"},
		{"fenced", "```go\nfmt.Println()\n```", "fmt.Println()"},
		{"fenced plain", "```\nline1\nline2\n```", "line1\nline2"},
		{"two blocks kept", "```a\nx\n```\n```b\ny\n```", "```a\nx\n```\n```b\ny\n```"},
		{"inline fence kept", "a ```b``` c", "a ```b``` c"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractReplacement(tc.in); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
