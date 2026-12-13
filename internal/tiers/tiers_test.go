package tiers

import (
	"path/filepath"
	"strings"
	"testing"
)

const table = `# Stack tiers

| Home stack | Close | Medium | Far |
|---|---|---|---|
| JavaScript (Node.js) | Python, PHP | Go, Kotlin, Java | Rust, Elixir |
| Go | Java, C# (.NET) | Python, TypeScript (Node.js), PHP | Rust, Elixir |

## Tiers
`

func TestTier(t *testing.T) {
	tb, err := Parse(strings.NewReader(table))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	tests := []struct {
		home, target string
		want         Tier
	}{
		{"JavaScript", "Python", Close},
		{"JavaScript", "Golang", Medium},
		{"Node.js", "Kotlin", Medium},
		{"Golang", "C#", Close},
		{"Golang", ".NET", Close},
		{"Golang", "TypeScript", Medium},
		{"Golang", "Golang", Same},
		{"Golang", "Docker", Unknown},
		{"Python", "Golang", Unknown}, // Python has no row in this table
	}
	for _, tt := range tests {
		if got := tb.Tier(tt.home, tt.target); got != tt.want {
			t.Errorf("Tier(%q, %q) = %v, want %v", tt.home, tt.target, got, tt.want)
		}
	}
}

func TestParseWithoutTable(t *testing.T) {
	if _, err := Parse(strings.NewReader("# nothing here\n")); err == nil {
		t.Fatal("expected an error")
	}
}

func TestLoadRealFile(t *testing.T) {
	tb, err := Load(filepath.Join("..", "..", "STACK_TIERS.md"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := tb.Tier("Python", "Golang"); got != Medium {
		t.Errorf("Python -> Golang = %v, want medium", got)
	}
	if !tb.IsHomeStack("Kotlin") || tb.IsHomeStack("Docker") {
		t.Error("IsHomeStack wrong for Kotlin or Docker")
	}
}
