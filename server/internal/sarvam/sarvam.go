// Package sarvam is the only code that talks to Sarvam AI. Nothing else in the service
// knows the vendor, so models and endpoints can change here alone.
package sarvam

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"
)

type Client struct {
	key  string
	base string
	http *http.Client
}

func New(apiKey string) *Client {
	return &Client{key: apiKey, base: "https://api.sarvam.ai", http: &http.Client{Timeout: 60 * time.Second}}
}

// WithBaseURL points the client at another server (used by tests).
func (c *Client) WithBaseURL(u string) *Client { c.base = strings.TrimRight(u, "/"); return c }

// Error is a failed call. The body is kept short and never contains the key.
type Error struct {
	Status int
	Body   string
}

func (e *Error) Error() string { return fmt.Sprintf("sarvam: HTTP %d: %s", e.Status, e.Body) }

func (c *Client) do(req *http.Request, out any) error {
	req.Header.Set("api-subscription-key", c.key)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("sarvam: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return fmt.Errorf("sarvam: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		msg := string(body)
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return &Error{Status: resp.StatusCode, Body: msg}
	}
	return json.Unmarshal(body, out)
}

// Transcript is speech turned into text, in the language it was spoken.
type Transcript struct {
	Text         string `json:"transcript"`
	LanguageCode string `json:"language_code"` // e.g. "hi-IN"; detected by the service
}

// Transcribe sends one clip (30 seconds at most) and lets the service detect the language.
func (c *Client) Transcribe(ctx context.Context, audio []byte, contentType string) (Transcript, error) {
	var t Transcript
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	ext := "webm"
	switch {
	case strings.Contains(contentType, "wav"):
		ext = "wav"
	case strings.Contains(contentType, "mp4"), strings.Contains(contentType, "m4a"), strings.Contains(contentType, "aac"):
		ext = "mp4"
	case strings.Contains(contentType, "ogg"):
		ext = "ogg"
	case strings.Contains(contentType, "mpeg"):
		ext = "mp3"
	}
	h.Set("Content-Disposition", `form-data; name="file"; filename="clip.`+ext+`"`)
	h.Set("Content-Type", contentType)
	part, err := w.CreatePart(h)
	if err != nil {
		return t, err
	}
	part.Write(audio)
	w.WriteField("model", "saaras:v4")
	w.WriteField("language_code", "unknown")
	w.WriteField("mode", "codemix") // most owners mix English into their language: keep English words in English
	w.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/speech-to-text", &buf)
	if err != nil {
		return t, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	return t, c.do(req, &t)
}

type usageKey struct{}

// WithUsage makes ChatJSON calls under this context report the tokens the service says a call
// used (what it was sent, what it wrote). The spending budget charges by these numbers.
func WithUsage(ctx context.Context, report func(input, output int)) context.Context {
	return context.WithValue(ctx, usageKey{}, report)
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatJSON asks the model for an answer that must fit the given JSON schema, and decodes it into out.
func (c *Client) ChatJSON(ctx context.Context, model string, messages []Message, schemaName string, schema json.RawMessage, maxTokens int, out any) error {
	body, _ := json.Marshal(map[string]any{
		"model":       model,
		"messages":    messages,
		"max_tokens":  maxTokens,
		"temperature": 0.2,
		"response_format": map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": schemaName, "strict": true, "schema": schema},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v2/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	var resp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := c.do(req, &resp); err != nil {
		return err
	}
	// the service answered, so it has billed these tokens, whether or not the answer can be used
	if report, ok := ctx.Value(usageKey{}).(func(input, output int)); ok && report != nil {
		report(resp.Usage.PromptTokens, resp.Usage.CompletionTokens)
	}
	if len(resp.Choices) == 0 || strings.TrimSpace(resp.Choices[0].Message.Content) == "" {
		return fmt.Errorf("sarvam: empty answer")
	}
	if err := json.Unmarshal([]byte(resp.Choices[0].Message.Content), out); err != nil {
		return fmt.Errorf("sarvam: answer is not valid JSON (finish reason %q): %w", resp.Choices[0].FinishReason, err)
	}
	return nil
}

// Translate turns text from source into target (codes like "hi-IN"). An empty source
// asks the service to detect the language; the detected code is returned.
func (c *Client) Translate(ctx context.Context, text, source, target string) (string, string, error) {
	model := "sarvam-translate:v1"
	if source == "" {
		source, model = "auto", "mayura:v1" // only this model detects the language
	}
	body, _ := json.Marshal(map[string]any{
		"input": text, "source_language_code": source, "target_language_code": target, "model": model,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/translate", bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	var out struct {
		Text   string `json:"translated_text"`
		Source string `json:"source_language_code"`
	}
	if err := c.do(req, &out); err != nil {
		return "", "", err
	}
	return out.Text, out.Source, nil
}

// Speak turns text into speech in the given language (e.g. "hi-IN") and returns MP3 audio.
func (c *Client) Speak(ctx context.Context, text, language string) ([]byte, error) {
	body, _ := json.Marshal(map[string]any{"text": text, "target_language_code": language, "output_audio_codec": "mp3"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/text-to-speech", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	var out struct {
		Audios []string `json:"audios"`
	}
	if err := c.do(req, &out); err != nil {
		return nil, err
	}
	if len(out.Audios) == 0 {
		return nil, fmt.Errorf("sarvam: no audio returned")
	}
	return base64.StdEncoding.DecodeString(out.Audios[0])
}

// Embed turns texts into 768-number vectors of length 1 (EmbeddingGemma 2), in input order.
// The caller adds the task prefix the model expects (see catalog.DocPrefix and catalog.QueryPrefix).
func (c *Client) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	body, _ := json.Marshal(map[string]any{"model": "embeddinggemma-2", "input": inputs})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v2/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := c.do(req, &out); err != nil {
		return nil, err
	}
	if len(out.Data) != len(inputs) {
		return nil, fmt.Errorf("sarvam: asked for %d embeddings, got %d", len(inputs), len(out.Data))
	}
	vecs := make([][]float32, len(inputs))
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= len(vecs) {
			return nil, fmt.Errorf("sarvam: embedding index out of range")
		}
		vecs[d.Index] = d.Embedding
	}
	return vecs, nil
}
