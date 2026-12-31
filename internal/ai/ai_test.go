package ai

import (
	"context"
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
