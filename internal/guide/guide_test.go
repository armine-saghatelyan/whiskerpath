package guide

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"whiskerpath/internal/plan"
)

const testKey = "test-key-not-real"

// basePlan: JavaScript -> Node.js, and DevOps on its own.
func basePlan() plan.Plan {
	return plan.Plan{Steps: []plan.Step{
		{ID: "177", Name: "DevOps", Hours: 40, Why: "foundation skill"},
		{ID: "7", Name: "JavaScript", Hours: 40, Why: "foundation skill"},
		{ID: "33", Name: "Node.js", Prereq: "7", Hours: 20, Why: "builds on JavaScript"},
	}}
}

// reply wraps model text in a Messages API response body.
func reply(text string) string {
	b, _ := json.Marshal(map[string]any{
		"type":        "message",
		"role":        "assistant",
		"stop_reason": "end_turn",
		"content":     []map[string]any{{"type": "text", "text": text}},
	})
	return string(b)
}

const goodAnswer = `{"trail_name":"The Sunny Windowsill Route","steps":[
 {"id":"7","note":"Every cat starts with a stretch: JavaScript first."},
 {"id":"33","note":"Node.js lets your JavaScript leave the browser."},
 {"id":"177","note":"Now carry it all to production."}]}`

func serve(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func client(url string) Client {
	return Client{URL: url, Model: DefaultModel, APIKey: testKey, Timeout: 200 * time.Millisecond, HTTP: &http.Client{}}
}

func TestRunSuccessSendsExpectedRequest(t *testing.T) {
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-api-key"); got != testKey {
			t.Errorf("x-api-key = %q", got)
		}
		if r.Header.Get("anthropic-version") == "" {
			t.Error("missing anthropic-version header")
		}
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("request is not JSON: %v", err)
		}
		if req["model"] != DefaultModel {
			t.Errorf("model = %v", req["model"])
		}
		oc, _ := req["output_config"].(map[string]any)
		if f, _ := oc["format"].(map[string]any); f["type"] != "json_schema" {
			t.Errorf("output_config.format = %v, want json_schema", oc["format"])
		}
		if strings.Contains(string(body), testKey) {
			t.Error("API key leaked into the request body")
		}
		io.WriteString(w, reply(goodAnswer))
	})
	o := Run(context.Background(), client(srv.URL), Request{Goal: "Node.js and DevOps", Plan: basePlan()})
	if o.Napping {
		t.Fatalf("napping: %s", o.Reason)
	}
	if o.TrailName != "The Sunny Windowsill Route" {
		t.Errorf("TrailName = %q", o.TrailName)
	}
	if got, want := o.Plan.IDs(), []string{"7", "33", "177"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	if o.Label(0) != "Every cat starts with a stretch: JavaScript first." {
		t.Errorf("Label(0) = %q", o.Label(0))
	}
	if o.Notice() != "" {
		t.Errorf("Notice = %q, want empty", o.Notice())
	}
}

func TestRunFallsBack(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		noKey   bool
		reason  string
	}{
		{
			name:   "missing key",
			noKey:  true,
			reason: "ANTHROPIC_API_KEY is not set",
		},
		{
			name: "timeout",
			handler: func(w http.ResponseWriter, r *http.Request) {
				select {
				case <-time.After(2 * time.Second):
				case <-r.Context().Done():
				}
			},
			reason: "timed out",
		},
		{
			name: "HTTP 500",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
				io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"boom"}}`)
			},
			reason: "HTTP 500",
		},
		{
			name: "malformed body",
			handler: func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, `{"content": [`)
			},
			reason: "not valid JSON",
		},
		{
			name: "malformed model text",
			handler: func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, reply("Here is your trail! Meow."))
			},
			reason: "not valid JSON",
		},
		{
			name: "prerequisite violated",
			handler: func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, reply(`{"trail_name":"Backwards","steps":[
 {"id":"33","note":"Node first."},{"id":"7","note":"Then JS."},{"id":"177","note":"Ops."}]}`))
			},
			reason: "broke a prerequisite",
		},
		{
			name: "unknown step",
			handler: func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, reply(`{"trail_name":"Extra","steps":[
 {"id":"7","note":"a"},{"id":"33","note":"b"},{"id":"177","note":"c"},{"id":"999","note":"d"}]}`))
			},
			reason: "unknown, duplicate or missing",
		},
		{
			name: "duplicate step",
			handler: func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, reply(`{"trail_name":"Twice","steps":[
 {"id":"7","note":"a"},{"id":"7","note":"a"},{"id":"33","note":"b"},{"id":"177","note":"c"}]}`))
			},
			reason: "unknown, duplicate or missing",
		},
		{
			name: "refusal",
			handler: func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, `{"stop_reason":"refusal","content":[]}`)
			},
			reason: "declined",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := client("http://127.0.0.1:1")
			if tt.handler != nil {
				c.URL = serve(t, tt.handler).URL
			}
			if tt.noKey {
				c.APIKey = ""
			}
			o := Run(context.Background(), c, Request{Goal: "g", Plan: basePlan()})
			if !o.Napping {
				t.Fatal("expected the guide to nap")
			}
			if !strings.Contains(o.Reason, tt.reason) {
				t.Errorf("Reason = %q, want it to mention %q", o.Reason, tt.reason)
			}
			if !strings.HasPrefix(o.Notice(), "Guide is napping: using the plain route (") {
				t.Errorf("Notice = %q", o.Notice())
			}
			if !reflect.DeepEqual(o.Plan, basePlan()) {
				t.Errorf("fallback plan = %v, want the plain route", o.Plan.IDs())
			}
			if got := o.Label(2); got != "Step 3 of 3: Node.js (builds on JavaScript)" {
				t.Errorf("Label(2) = %q, want a plain label", got)
			}
			if strings.Contains(o.Reason, testKey) {
				t.Error("API key leaked into the reason")
			}
		})
	}
}

func TestCacheApply(t *testing.T) {
	base := basePlan()
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	good := Outcome{
		Plan:      plan.Plan{Steps: []plan.Step{base.Steps[1], base.Steps[2], base.Steps[0]}},
		TrailName: "Tail Trail",
		Notes:     map[string]string{"7": "a", "33": "b", "177": "c"},
	}
	cache := NewCache(base, good, now)

	if o := cache.Apply(base); o.Napping || o.Plan.IDs()[0] != "7" {
		t.Errorf("fresh cache: napping=%v order=%v", o.Napping, o.Plan.IDs())
	}
	changed := plan.Plan{Steps: base.Steps[:2]}
	if o := cache.Apply(changed); !o.Napping || !strings.Contains(o.Reason, "path changed") {
		t.Errorf("stale cache: %+v", o)
	}
	var none *Cache
	if o := none.Apply(base); !o.Napping {
		t.Error("no cache should nap")
	}
	napped := NewCache(base, Plain(base, "timed out after 10s"), now)
	if o := napped.Apply(base); !o.Napping || o.Reason != "timed out after 10s" {
		t.Errorf("napping cache: %+v", o)
	}
}
