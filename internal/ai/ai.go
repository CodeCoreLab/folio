// Package ai holds Folio's model client and prompt rules. One request shape
// streams over the four chat protocols providers and local runners speak:
// OpenAI-compatible chat completions, Anthropic's Messages API, Google
// Gemini's generateContent, and Ollama's local chat API.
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
	"net/url"
	"strings"
)

// Message is one turn of a chat.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Config selects a provider and model.
type Config struct {
	Provider string `json:"provider"` // openai (default), anthropic, gemini or ollama
	BaseURL  string `json:"baseUrl"`
	APIKey   string `json:"apiKey"`
	Model    string `json:"model"`
}

// Provider is a protocol Stream speaks, as the settings form lists it.
type Provider struct {
	ID          string
	Name        string
	DefaultBase string
}

// Providers lists the supported protocols in the order the settings form shows
// them. The first one is the default for an empty Config.Provider.
var Providers = []Provider{
	{ID: "openai", Name: "OpenAI 兼容", DefaultBase: "https://api.openai.com/v1"},
	{ID: "anthropic", Name: "Anthropic", DefaultBase: "https://api.anthropic.com"},
	{ID: "gemini", Name: "Google Gemini", DefaultBase: "https://generativelanguage.googleapis.com"},
	{ID: "ollama", Name: "Ollama 本地", DefaultBase: "http://localhost:11434"},
}

// ProviderByID finds a provider in Providers; the zero value and false mean
// the ID is unknown.
func ProviderByID(id string) (Provider, bool) {
	for _, p := range Providers {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

const defaultAnthropicBase = "https://api.anthropic.com"

// Stream sends msgs and calls onDelta with each chunk of the reply. It returns
// the complete reply text.
func Stream(ctx context.Context, cfg Config, msgs []Message, onDelta func(string)) (string, error) {
	switch cfg.Provider {
	case "", "openai":
		return streamOpenAI(ctx, cfg, msgs, onDelta)
	case "anthropic":
		return streamAnthropic(ctx, cfg, msgs, onDelta)
	case "gemini":
		return streamGemini(ctx, cfg, msgs, onDelta)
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
	endpoint := resolveBase(cfg.BaseURL, Providers[0].DefaultBase)
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}
	headers := map[string]string{}
	if cfg.APIKey != "" {
		headers["Authorization"] = "Bearer " + cfg.APIKey
	}
	resp, err := postJSON(ctx, endpoint, headers, map[string]any{"model": cfg.Model, "messages": msgs, "stream": true})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var full strings.Builder
	err = eachSSEData(resp.Body, func(data string) (bool, error) {
		var ev struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			return false, nil
		}
		for _, ch := range ev.Choices {
			if ch.Delta.Content != "" {
				full.WriteString(ch.Delta.Content)
				if onDelta != nil {
					onDelta(ch.Delta.Content)
				}
			}
		}
		return false, nil
	})
	return full.String(), err
}

func streamAnthropic(ctx context.Context, cfg Config, msgs []Message, onDelta func(string)) (string, error) {
	if cfg.Model == "" {
		return "", errors.New("ai: model is empty")
	}
	endpoint := resolveBase(cfg.BaseURL, defaultAnthropicBase)
	if !strings.HasSuffix(endpoint, "/messages") {
		if !strings.HasSuffix(endpoint, "/v1") {
			endpoint += "/v1"
		}
		endpoint += "/messages"
	}
	system, chat := splitSystem(msgs)
	turns := make([]Message, 0, len(chat))
	for _, m := range chat {
		role := "user"
		if m.Role == "assistant" {
			role = "assistant"
		}
		turns = append(turns, Message{Role: role, Content: m.Content})
	}
	payload := map[string]any{"model": cfg.Model, "max_tokens": 4096, "stream": true, "messages": turns}
	if system != "" {
		payload["system"] = system
	}
	headers := map[string]string{"anthropic-version": "2023-06-01"}
	if cfg.APIKey != "" {
		headers["x-api-key"] = cfg.APIKey
	}
	resp, err := postJSON(ctx, endpoint, headers, payload)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var full strings.Builder
	err = eachSSEData(resp.Body, func(data string) (bool, error) {
		var ev struct {
			Type  string `json:"type"`
			Delta struct {
				Text string `json:"text"`
			} `json:"delta"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			return false, nil
		}
		if ev.Type == "error" {
			return true, fmt.Errorf("ai: %s", ev.Error.Message)
		}
		if ev.Delta.Text != "" {
			full.WriteString(ev.Delta.Text)
			if onDelta != nil {
				onDelta(ev.Delta.Text)
			}
		}
		return false, nil
	})
	return full.String(), err
}

func streamGemini(ctx context.Context, cfg Config, msgs []Message, onDelta func(string)) (string, error) {
	if cfg.Model == "" {
		return "", errors.New("ai: model is empty")
	}
	base := resolveBase(cfg.BaseURL, Providers[2].DefaultBase)
	if !strings.HasSuffix(base, "/v1beta") && !strings.HasSuffix(base, "/v1") {
		base += "/v1beta"
	}
	endpoint := base + "/models/" + url.PathEscape(cfg.Model) + ":streamGenerateContent?alt=sse"
	system, chat := splitSystem(msgs)
	contents := make([]map[string]any, 0, len(chat))
	for _, m := range chat {
		role := "user"
		if m.Role == "assistant" {
			role = "model"
		}
		contents = append(contents, map[string]any{
			"role":  role,
			"parts": []map[string]string{{"text": m.Content}},
		})
	}
	payload := map[string]any{"contents": contents}
	if system != "" {
		payload["systemInstruction"] = map[string]any{"parts": []map[string]string{{"text": system}}}
	}
	headers := map[string]string{}
	if cfg.APIKey != "" {
		headers["x-goog-api-key"] = cfg.APIKey
	}
	resp, err := postJSON(ctx, endpoint, headers, payload)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var full strings.Builder
	err = eachSSEData(resp.Body, func(data string) (bool, error) {
		var ev struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			return false, nil
		}
		if ev.Error.Message != "" {
			return true, fmt.Errorf("ai: %s", ev.Error.Message)
		}
		for _, cand := range ev.Candidates {
			for _, part := range cand.Content.Parts {
				if part.Text != "" {
					full.WriteString(part.Text)
					if onDelta != nil {
						onDelta(part.Text)
					}
				}
			}
		}
		return false, nil
	})
	return full.String(), err
}

func streamOllama(ctx context.Context, cfg Config, msgs []Message, onDelta func(string)) (string, error) {
	if cfg.Model == "" {
		return "", errors.New("ai: model is empty")
	}
	endpoint := resolveBase(cfg.BaseURL, Providers[3].DefaultBase) + "/api/chat"
	resp, err := postJSON(ctx, endpoint, nil, map[string]any{"model": cfg.Model, "messages": msgs, "stream": true})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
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
		if json.Unmarshal([]byte(line), &ev) != nil {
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

// resolveBase trims the configured base and falls back to def when it is empty.
func resolveBase(base, def string) string {
	base = strings.TrimRight(base, "/")
	if base == "" {
		return def
	}
	return base
}

// splitSystem lifts the system turns out of msgs for providers that carry the
// system prompt in a field of its own.
func splitSystem(msgs []Message) (system string, chat []Message) {
	var sys []string
	for _, m := range msgs {
		if m.Role == "system" {
			if m.Content != "" {
				sys = append(sys, m.Content)
			}
			continue
		}
		chat = append(chat, m)
	}
	return strings.Join(sys, "\n\n"), chat
}

// postJSON posts payload as JSON and returns the response when it succeeded.
// Any other status becomes an error carrying the body's message.
func postJSON(ctx context.Context, endpoint string, headers map[string]string, payload any) (*http.Response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, httpError(resp)
	}
	return resp, nil
}

// eachSSEData calls fn with the payload of every server-sent event in r,
// skipping keep-alive comments, empty data and the [DONE] marker. A true stop
// ends the scan; an error stops it and is returned.
func eachSSEData(r io.Reader, fn func(data string) (stop bool, err error)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		stop, err := fn(payload)
		if err != nil {
			return err
		}
		if stop {
			return nil
		}
	}
	return sc.Err()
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
