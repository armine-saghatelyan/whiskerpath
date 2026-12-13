package app

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"whiskerpath/internal/guide"
)

func testApp(t *testing.T) (*App, *bytes.Buffer, *time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	a := &App{
		Out:        &out,
		Err:        &bytes.Buffer{},
		DataDir:    filepath.Join(t.TempDir(), "data"),
		SkillsPath: filepath.Join("..", "..", "skills.json"),
		TiersPath:  filepath.Join("..", "..", "STACK_TIERS.md"),
		Now:        func() time.Time { return now },
		// No key: every guide call naps, and nothing touches the network.
		NewGuide: func() guide.Client { return guide.Client{} },
	}
	return a, &out, &now
}

func run(t *testing.T, a *App, out *bytes.Buffer, args ...string) string {
	t.Helper()
	out.Reset()
	if err := a.Run(context.Background(), args); err != nil {
		t.Fatalf("whiskerpath %s: %v", strings.Join(args, " "), err)
	}
	return out.String()
}

func TestCommandFlow(t *testing.T) {
	a, out, now := testApp(t)
	run(t, a, out, "profile", "set", "--name", "Test Cat", "--goal", "Backend work with Golang and Kubernetes",
		"--skill", "Python:advanced:4", "--skill", "Git:intermediate:2")

	got := run(t, a, out, "gap")
	for _, want := range []string{"Golang", "Kubernetes", "DevOps"} {
		if !strings.Contains(got, want) {
			t.Errorf("gap output missing %q:\n%s", want, got)
		}
	}

	got = run(t, a, out, "path")
	if !strings.Contains(got, "Total: 120 h") {
		t.Errorf("path should total 120 h (Go 60 + DevOps 40 + Kubernetes 20):\n%s", got)
	}

	if err := a.Run(context.Background(), []string{"progress", "done", "Kubernetes"}); err == nil {
		t.Error("Kubernetes before DevOps should fail")
	}
	got = run(t, a, out, "progress", "done", "177")
	if !strings.Contains(got, "Marked DevOps") || !strings.Contains(got, "Next: Kubernetes") {
		t.Errorf("progress done output:\n%s", got)
	}

	got = run(t, a, out, "gap", "--add", "Docker", "--remove", "Golang")
	for _, want := range []string{"Re-planned the path:", "dropped   1: Golang", "added     1: Docker"} {
		if !strings.Contains(got, want) {
			t.Errorf("gap re-plan missing %q:\n%s", want, got)
		}
	}
	got = run(t, a, out, "progress", "status")
	if !strings.Contains(got, "1 of 3 steps done") {
		t.Errorf("status:\n%s", got)
	}

	*now = now.Add(4 * 24 * time.Hour)
	got = run(t, a, out, "progress", "status")
	if strings.Contains(got, "Re-planned") {
		t.Errorf("unchanged path should not re-plan:\n%s", got)
	}
	if !strings.Contains(got, "z z z") {
		t.Errorf("cat should be asleep after 4 days:\n%s", got)
	}

	got = run(t, a, out, "guide")
	if !strings.Contains(got, "Guide is napping: using the plain route (ANTHROPIC_API_KEY is not set)") {
		t.Errorf("guide output:\n%s", got)
	}
}

func TestUsageErrors(t *testing.T) {
	a, _, _ := testApp(t)
	for _, args := range [][]string{nil, {"bogus"}, {"progress"}, {"profile", "set", "--skill", "Go:wizard:1"}} {
		if err := a.Run(context.Background(), args); !errors.Is(err, ErrUsage) {
			t.Errorf("Run(%q) = %v, want a usage error", args, err)
		}
	}
}
