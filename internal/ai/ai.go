// Package ai holds Folio's model client and prompt rules. It speaks the two
// protocols most providers and local runners expose: OpenAI-compatible chat
// completions with SSE streaming, and Ollama's chat API.
package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Message is one turn of a chat.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Config selects a provider and model.
type Config struct {
	Provider string `json:"provider"` // "openai" (default) or "ollama"
	BaseURL  string `json:"baseUrl"`
	APIKey   string `json:"apiKey"`
	Model    string `json:"model"`
}

const (
	defaultOpenAIBase = "https://api.openai.com/v1"
	defaultOllamaBase = "http://localhost:11434"
)

// Stream sends msgs and calls onDelta with each chunk of the reply. It returns
// the complete reply text.
func Stream(ctx context.Context, cfg Config, msgs []Message, onDelta func(string)) (string, error) {
	switch cfg.Provider {
	case "", "openai":
		return streamOpenAI(ctx, cfg, msgs, onDelta)
	case "ollama":
		return streamOllama(ctx, cfg, msgs, onDelta)
	default:
		return "", fmt.Errorf("ai: unknown provider %q", cfg.Provider)
	}
}

var httpClient = &http.Client{Timeout: 0}

func streamOpenAI(ctx context.Context, cfg Config, msgs []Message, onDelta func(string)) (string, error) {
	if cfg.Model == "" {
		return "", errors.New("ai: model is empty")
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = defaultOpenAIBase
	}
	url := base
	if !strings.HasSuffix(url, "/chat/completions") {
		url += "/chat/completions"
	}
	body, err := json.Marshal(map[string]any{"model": cfg.Model, "messages": msgs, "stream": true})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", httpError(resp)
	}
	var full strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" || payload == "" {
			continue
		}
		var ev struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			continue
		}
		for _, ch := range ev.Choices {
			if ch.Delta.Content != "" {
				full.WriteString(ch.Delta.Content)
				if onDelta != nil {
					onDelta(ch.Delta.Content)
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return full.String(), err
	}
	return full.String(), nil
}

func streamOllama(ctx context.Context, cfg Config, msgs []Message, onDelta func(string)) (string, error) {
	if cfg.Model == "" {
		return "", errors.New("ai: model is empty")
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = defaultOllamaBase
	}
	body, err := json.Marshal(map[string]any{"model": cfg.Model, "messages": msgs, "stream": true})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", httpError(resp)
	}
	var full strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var ev struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			Done bool `json:"done"`
		}
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		if ev.Message.Content != "" {
			full.WriteString(ev.Message.Content)
			if onDelta != nil {
				onDelta(ev.Message.Content)
			}
		}
		if ev.Done {
			break
		}
	}
	return full.String(), sc.Err()
}

func httpError(resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	msg := strings.TrimSpace(string(b))
	if msg == "" {
		msg = http.StatusText(resp.StatusCode)
	}
	return fmt.Errorf("ai: %s: %s", resp.Status, msg)
}

// SystemPrompt steers the model to return text that replaces the selection
// as-is, without commentary.
const SystemPrompt = `You edit documents in Folio, a plain-text and Markdown editor.
Reply with the revised text only: no preamble, no explanation, no code fences
unless the text itself is code. Keep the document's language, voice, Markdown
structure and indentation. Never wrap the whole answer in a fence.`

// RewriteMessages builds the chat for an inline edit of selected text.
func RewriteMessages(instruction, selected string) []Message {
	user := instruction
	if strings.TrimSpace(selected) != "" {
		user = instruction + "\n\n<TEXT>\n" + selected + "\n</TEXT>"
	}
	return []Message{{Role: "system", Content: SystemPrompt}, {Role: "user", Content: user}}
}

// ExtractReplacement cleans a reply before it replaces the selection. If the
// model wrapped the whole answer in a single fenced block, the fence is removed.
func ExtractReplacement(reply string) string {
	s := strings.TrimSpace(reply)
	if !strings.HasPrefix(s, "```") || !strings.HasSuffix(s, "```") || len(s) < 6 {
		return s
	}
	nl := strings.IndexByte(s, '\n')
	if nl < 0 {
		return s
	}
	inner := s[nl+1 : len(s)-3]
	// Only strip when the fence has no closing fence inside, which would
	// mean the reply holds several blocks.
	if strings.Contains(inner, "```") {
		return s
	}
	return strings.TrimRight(inner, "\n")
}
