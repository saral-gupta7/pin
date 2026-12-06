package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// palette is pin's single theme: quiet paper greys and one pin-head red.
type palette struct {
	Accent, AccentDim, Fg, Muted, Faint, Border, Sel, OK, Err color.Color
}

var dark = palette{
	Accent: lipgloss.Color("#F2766B"), AccentDim: lipgloss.Color("#6E3631"),
	Fg: lipgloss.Color("#ECE8E1"), Muted: lipgloss.Color("#9B978E"), Faint: lipgloss.Color("#5B5851"),
	Border: lipgloss.Color("#34322E"), Sel: lipgloss.Color("#22211E"),
	OK: lipgloss.Color("#9BD88A"), Err: lipgloss.Color("#FF7A6B"),
}

var light = palette{
	Accent: lipgloss.Color("#C0392B"), AccentDim: lipgloss.Color("#EDB8B0"),
	Fg: lipgloss.Color("#1F1D1A"), Muted: lipgloss.Color("#6E6A62"), Faint: lipgloss.Color("#A9A59C"),
	Border: lipgloss.Color("#DEDAD2"), Sel: lipgloss.Color("#F1EEE7"),
	OK: lipgloss.Color("#2F7D32"), Err: lipgloss.Color("#C2362B"),
}

// styles are derived from the palette once per background change.
type styles struct {
	p                                 palette
	Accent, Fg, Muted, Faint, Bold    lipgloss.Style
	OK, Err                           lipgloss.Style
	Sel, Key, Box, Cmd, Title, Hint   lipgloss.Style
}

func newStyles(p palette) styles {
	s := styles{p: p}
	s.Accent = lipgloss.NewStyle().Foreground(p.Accent)
	s.Fg = lipgloss.NewStyle().Foreground(p.Fg)
	s.Muted = lipgloss.NewStyle().Foreground(p.Muted)
	s.Faint = lipgloss.NewStyle().Foreground(p.Faint)
	s.Bold = lipgloss.NewStyle().Foreground(p.Fg).Bold(true)
	s.OK = lipgloss.NewStyle().Foreground(p.OK)
	s.Err = lipgloss.NewStyle().Foreground(p.Err)
	s.Sel = lipgloss.NewStyle().Foreground(p.Fg).Background(p.Sel).Bold(true)
	s.Key = lipgloss.NewStyle().Foreground(p.Muted)
	s.Box = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(p.Border).Padding(0, 2)
	s.Cmd = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(p.Border).Foreground(p.Muted).Padding(0, 1)
	s.Title = lipgloss.NewStyle().Foreground(p.Fg).Bold(true)
	s.Hint = lipgloss.NewStyle().Foreground(p.Faint).Italic(true)
	return s
}

// help renders "key action · key action".
func (s styles) help(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, s.Fg.Render(pairs[i])+" "+s.Faint.Render(pairs[i+1]))
	}
	return strings.Join(parts, s.Faint.Render("  ·  "))
}

// bar draws a progress bar of width w filled to pct (0..1) with a soft head.
func (s styles) bar(w int, pct float64) string {
	if w < 4 {
		w = 4
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}
	exact := pct * float64(w)
	full := int(exact)
	var b strings.Builder
	b.WriteString(s.Accent.Render(strings.Repeat("━", full)))
	if full < w {
		head := "╸"
		if exact-float64(full) < 0.5 {
			head = s.Faint.Render("━")
		} else {
			head = s.Accent.Render(head)
		}
		b.WriteString(head)
		b.WriteString(s.Faint.Render(strings.Repeat("━", w-full-1)))
	}
	return b.String()
}
