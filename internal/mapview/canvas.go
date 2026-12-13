package mapview

import (
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// ink names a style on the canvas.
type ink uint8

const (
	inkNone ink = iota
	inkTrail
	inkPaw
	inkPawFaded
	inkKnown
	inkDone
	inkMissing
	inkSelected
	inkMoved
	inkCat
	inkZzz
	inkSun
	inkWindow
	inkLabel
	inkCount
)

// glyphs are the characters that differ between fancy and plain output.
type glyphs struct {
	Paw, PawFaded, TrailH, TrailV, Cozy, Unknown string
}

var (
	fancyGlyphs = glyphs{Paw: "∴", PawFaded: ".", TrailH: "╌", TrailV: "╎", Cozy: "∴", Unknown: "?"}
	plainGlyphs = glyphs{Paw: "o", PawFaded: ".", TrailH: "-", TrailV: "|", Cozy: "::", Unknown: "?"}
)

// theme holds the glyphs and styles for one colour mode.
type theme struct {
	plain  bool
	g      glyphs
	styles [inkCount]lipgloss.Style
	notice lipgloss.Style
	title  lipgloss.Style
	dim    lipgloss.Style
}

// detectPlain reports whether the terminal should get plain ASCII.
func detectPlain() bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return true
	}
	return termenv.EnvColorProfile() == termenv.Ascii
}

func newTheme(plain bool) theme {
	t := theme{plain: plain, g: fancyGlyphs}
	for i := range t.styles {
		t.styles[i] = lipgloss.NewStyle()
	}
	t.notice, t.title, t.dim = lipgloss.NewStyle(), lipgloss.NewStyle(), lipgloss.NewStyle()
	if plain {
		t.g = plainGlyphs
		return t
	}
	c := func(s string) lipgloss.Color { return lipgloss.Color(s) }
	t.styles[inkTrail] = lipgloss.NewStyle().Foreground(c("244"))
	t.styles[inkPaw] = lipgloss.NewStyle().Foreground(c("216")).Bold(true)
	t.styles[inkPawFaded] = lipgloss.NewStyle().Foreground(c("240")).Faint(true)
	t.styles[inkKnown] = lipgloss.NewStyle().Foreground(c("223"))
	t.styles[inkDone] = lipgloss.NewStyle().Foreground(c("150")).Bold(true)
	t.styles[inkMissing] = lipgloss.NewStyle().Foreground(c("245")).Faint(true)
	t.styles[inkSelected] = lipgloss.NewStyle().Reverse(true).Bold(true)
	t.styles[inkMoved] = lipgloss.NewStyle().Foreground(c("226")).Bold(true)
	t.styles[inkCat] = lipgloss.NewStyle().Foreground(c("255")).Bold(true)
	t.styles[inkZzz] = lipgloss.NewStyle().Foreground(c("111"))
	t.styles[inkSun] = lipgloss.NewStyle().Foreground(c("220")).Bold(true)
	t.styles[inkWindow] = lipgloss.NewStyle().Foreground(c("180"))
	t.styles[inkLabel] = lipgloss.NewStyle().Foreground(c("223")).Italic(true)
	t.notice = lipgloss.NewStyle().Foreground(c("214")).Bold(true)
	t.title = lipgloss.NewStyle().Foreground(c("216")).Bold(true)
	t.dim = lipgloss.NewStyle().Foreground(c("244"))
	return t
}

type cell struct {
	r   rune
	ink ink
}

// canvas is a grid of styled single-width runes.
type canvas struct {
	w, h  int
	cells [][]cell
}

func newCanvas(w, h int) *canvas {
	c := &canvas{w: w, h: h, cells: make([][]cell, h)}
	for y := range c.cells {
		c.cells[y] = make([]cell, w)
		for x := range c.cells[y] {
			c.cells[y][x] = cell{r: ' '}
		}
	}
	return c
}

func (c *canvas) blank(x, y int) bool {
	return x >= 0 && y >= 0 && x < c.w && y < c.h && c.cells[y][x].r == ' '
}

// put writes s starting at (x, y), clipping at the edges. If transparent,
// spaces in s leave the canvas untouched.
func (c *canvas) put(x, y int, s string, k ink, transparent bool) {
	if y < 0 || y >= c.h {
		return
	}
	for _, r := range s {
		if x >= 0 && x < c.w && !(transparent && r == ' ') {
			c.cells[y][x] = cell{r: r, ink: k}
		}
		x++
	}
}

// render returns the window of the canvas starting at (ox, oy).
func (c *canvas) render(t theme, ox, oy, w, h int) string {
	var b strings.Builder
	for y := oy; y < oy+h && y < c.h; y++ {
		if y < 0 {
			continue
		}
		var run strings.Builder
		cur := inkNone
		flush := func() {
			if run.Len() > 0 {
				b.WriteString(t.styles[cur].Render(run.String()))
				run.Reset()
			}
		}
		for x := ox; x < ox+w && x < c.w; x++ {
			if x < 0 {
				continue
			}
			cl := c.cells[y][x]
			if cl.ink != cur {
				flush()
				cur = cl.ink
			}
			run.WriteRune(cl.r)
		}
		flush()
		if y < oy+h-1 && y < c.h-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}
