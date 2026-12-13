// Package guide asks the Anthropic Messages API for a trail name, a purr
// note per step and a better step order, and falls back to the plain,
// deterministic route whenever the answer is missing or cannot be trusted.
//
// The API key is read from ANTHROPIC_API_KEY by the caller and only ever
// placed in the x-api-key request header. It is never stored or logged.
package guide

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"whiskerpath/internal/plan"
)

// Defaults for the one network call the app makes.
const (
	DefaultURL     = "https://api.anthropic.com/v1/messages"
	DefaultModel   = "claude-opus-5-5"
	DefaultTimeout = 10 * time.Second
	APIVersion     = "2026-10-21"
	// fallbackBeta lets the API retry a declined request on another model.
	fallbackBeta = "server-side-fallback-2026-07-01"
	maxNameLen   = 60
	maxNoteLen   = 240
)

// Errors that make the guide nap.
var (
	ErrNoKey     = errors.New("ANTHROPIC_API_KEY is not set")
	ErrTimeout   = errors.New("timed out")
	ErrMalformed = errors.New("reply was not the expected JSON")
	ErrInvalid   = errors.New("reply failed validation")
	ErrRefused   = errors.New("request was declined")
)

// HTTPError is a non-2xx answer from the API.
type HTTPError struct {
	Status int
	Type   string
}

func (e *HTTPError) Error() string {
	if e.Type != "" {
		return fmt.Sprintf("API returned HTTP %d (%s)", e.Status, e.Type)
	}
	return fmt.Sprintf("API returned HTTP %d", e.Status)
}

// Client calls the Messages API.
type Client struct {
	URL     string
	Model   string
	APIKey  string
	Timeout time.Duration
	HTTP    *http.Client
}

// NewFromEnv returns a client for the real API, with the key taken from
// the ANTHROPIC_API_KEY environment variable.
func NewFromEnv() Client {
	return Client{
		URL:     DefaultURL,
		Model:   DefaultModel,
		APIKey:  strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")),
		Timeout: DefaultTimeout,
		HTTP:    &http.Client{},
	}
}

// Request is what the guide is told about the developer and the path.
// It never includes the developer's name.
type Request struct {
	Goal  string
	Known []string
	Plan  plan.Plan
}

// Suggestion is a validated answer from the guide.
type Suggestion struct {
	TrailName string
	Notes     map[string]string
	Order     []string
}

type stepIn struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Prerequisite string  `json:"prerequisite_id,omitempty"`
	Hours        float64 `json:"hours"`
}

type answer struct {
	TrailName string `json:"trail_name"`
	Steps     []struct {
		ID   string `json:"id"`
		Note string `json:"note"`
	} `json:"steps"`
}

const systemPrompt = `You are the guide in Whiskerpath, a cozy terminal app where a small cat walks a developer's learning trail.
Given a goal, the skills the developer knows and the steps of their path, reply with:
- trail_name: a short, playful name for the trail (at most 6 words).
- steps: every step exactly once, in the order you recommend, each with a one-sentence note (at most 25 words) in a warm, lightly cat-themed voice explaining why this step comes at this point.
Every step must come after its prerequisite_id. Use only the given step ids.`

var schema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"trail_name": map[string]any{"type": "string"},
		"steps": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":   map[string]any{"type": "string"},
					"note": map[string]any{"type": "string"},
				},
				"required":             []string{"id", "note"},
				"additionalProperties": false,
			},
		},
	},
	"required":             []string{"trail_name", "steps"},
	"additionalProperties": false,
}

func (c Client) body(req Request) ([]byte, error) {
	steps := make([]stepIn, len(req.Plan.Steps))
	for i, s := range req.Plan.Steps {
		steps[i] = stepIn{ID: s.ID, Name: s.Name, Prerequisite: s.Prereq, Hours: s.Hours}
	}
	known := req.Known
	if known == nil {
		known = []string{}
	}
	user, err := json.Marshal(map[string]any{"goal": req.Goal, "known_skills": known, "steps": steps})
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"model":      c.Model,
		"max_tokens": 4000,
		"system":     systemPrompt,
		"messages":   []map[string]any{{"role": "user", "content": string(user)}},
		"output_config": map[string]any{
			"effort": "low",
			"format": map[string]any{"type": "json_schema", "schema": schema},
		},
		"fallbacks": "default",
	})
}

// Suggest makes the API call and validates the answer against the plan.
func (c Client) Suggest(ctx context.Context, req Request) (Suggestion, error) {
	if c.APIKey == "" {
		return Suggestion{}, ErrNoKey
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	body, err := c.body(req)
	if err != nil {
		return Suggestion{}, fmt.Errorf("encode request: %w", err)
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return Suggestion{}, fmt.Errorf("build request: %w", err)
	}
	hreq.Header.Set("content-type", "application/json")
	hreq.Header.Set("x-api-key", c.APIKey)
	hreq.Header.Set("anthropic-version", APIVersion)
	hreq.Header.Set("anthropic-beta", fallbackBeta)

	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(hreq)
	if err != nil {
		if isTimeout(ctx, err) {
			return Suggestion{}, fmt.Errorf("%w after %s", ErrTimeout, timeout)
		}
		return Suggestion{}, fmt.Errorf("call API: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		if isTimeout(ctx, err) {
			return Suggestion{}, fmt.Errorf("%w after %s", ErrTimeout, timeout)
		}
		return Suggestion{}, fmt.Errorf("read reply: %w", err)
	}
	if resp.StatusCode/100 != 2 {
		he := &HTTPError{Status: resp.StatusCode}
		var e struct {
			Error struct {
				Type string `json:"type"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil {
			he.Type = e.Error.Type
		}
		return Suggestion{}, he
	}
	return parse(raw, req.Plan)
}

func isTimeout(ctx context.Context, err error) bool {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// parse reads a Messages API reply and validates it against p.
func parse(raw []byte, p plan.Plan) (Suggestion, error) {
	var msg struct {
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		return Suggestion{}, fmt.Errorf("%w: %v", ErrMalformed, err)
	}
	if msg.StopReason == "refusal" {
		return Suggestion{}, ErrRefused
	}
	var text string
	for _, c := range msg.Content {
		if c.Type == "text" {
			text += c.Text
		}
	}
	text = stripFences(text)
	var a answer
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return Suggestion{}, fmt.Errorf("%w: %v", ErrMalformed, err)
	}
	return validate(a, p)
}

func stripFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```json")
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	return strings.TrimSpace(s)
}

func validate(a answer, p plan.Plan) (Suggestion, error) {
	name := strings.TrimSpace(a.TrailName)
	if name == "" || len([]rune(name)) > maxNameLen {
		return Suggestion{}, fmt.Errorf("%w: trail name is empty or too long", ErrInvalid)
	}
	s := Suggestion{TrailName: name, Notes: map[string]string{}}
	for _, st := range a.Steps {
		note := strings.TrimSpace(st.Note)
		if note == "" || len([]rune(note)) > maxNoteLen {
			return Suggestion{}, fmt.Errorf("%w: note for step %q is empty or too long", ErrInvalid, st.ID)
		}
		s.Notes[st.ID] = note
		s.Order = append(s.Order, st.ID)
	}
	if _, err := plan.Reorder(p, s.Order); err != nil {
		return Suggestion{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return s, nil
}

// Reason turns a guide error into the short text shown in the napping
// notice.
func Reason(err error) string {
	var he *HTTPError
	switch {
	case errors.Is(err, ErrNoKey):
		return "ANTHROPIC_API_KEY is not set"
	case errors.Is(err, ErrTimeout):
		return err.Error()
	case errors.As(err, &he):
		return he.Error()
	case errors.Is(err, plan.ErrPrereqOrder):
		return "proposed order broke a prerequisite"
	case errors.Is(err, plan.ErrUnknownStep), errors.Is(err, plan.ErrDuplicateStep), errors.Is(err, plan.ErrMissingStep):
		return "proposed order had unknown, duplicate or missing steps"
	case errors.Is(err, ErrInvalid):
		return "reply failed validation"
	case errors.Is(err, ErrMalformed):
		return "reply was not valid JSON"
	case errors.Is(err, ErrRefused):
		return "the request was declined"
	default:
		return "could not reach the API"
	}
}
