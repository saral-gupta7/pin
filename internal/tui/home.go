package tui

import (
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/saral-gupta7/pin/internal/pdf"
	"github.com/saral-gupta7/pin/internal/ops"
)

type homeModel struct {
	cursor int
	filter string
}

func newHome() homeModel { return homeModel{} }

func (h *homeModel) items() []*ops.Op {
	if h.filter == "" {
		return ops.All
	}
	var out []*ops.Op
	f := strings.ToLower(h.filter)
	for _, o := range ops.All {
		if strings.Contains(o.Name, f) || strings.Contains(strings.ToLower(o.Desc), f) {
			out = append(out, o)
		}
	}
	return out
}

func (h *homeModel) selectOp(name string) {
	for i, o := range ops.All {
		if o.Name == name {
			h.cursor = i
		}
	}
}

// key handles a key; it returns the chosen op when enter is pressed.
func (h *homeModel) key(msg tea.KeyPressMsg) (*ops.Op, bool) {
	items := h.items()
	switch msg.String() {
	case "up", "ctrl+p", "shift+tab":
		h.cursor = (h.cursor - 1 + len(items)) % max(1, len(items))
	case "down", "ctrl+n", "tab":
		h.cursor = (h.cursor + 1) % max(1, len(items))
	case "enter", "right":
		if h.cursor < len(items) {
			return items[h.cursor], true
		}
	case "backspace":
		if h.filter != "" {
			h.filter = h.filter[:len(h.filter)-1]
			h.cursor = 0
		}
	case "esc":
		h.filter, h.cursor = "", 0
	default:
		t := msg.Key().Text
		if t == "" || t == " " {
			break
		}
		if h.filter == "" && (t == "j" || t == "k") && len(items) > 0 {
			if t == "j" {
				h.cursor = (h.cursor + 1) % len(items)
			} else {
				h.cursor = (h.cursor - 1 + len(items)) % len(items)
			}
			return nil, false
		}
		h.filter += t
		h.cursor = 0
	}
	if n := len(h.items()); h.cursor >= n {
		h.cursor = max(0, n-1)
	}
	return nil, false
}

func (h *homeModel) view(st styles, w int, inputs []*pdf.Info) string {
	var b strings.Builder
	if len(inputs) > 0 {
		names := make([]string, len(inputs))
		for i, in := range inputs {
			names[i] = filepath.Base(in.Path)
		}
		b.WriteString(st.Accent.Render("▍ ") + st.Bold.Render(truncate(strings.Join(names, ", "), w-30)))
		if len(inputs) == 1 {
			b.WriteString("  " + st.Faint.Render(inputs[0].Summary()))
		}
		b.WriteString("\n\n")
	}
	title := "what are we doing today?"
	if h.filter != "" {
		title = st.Fg.Render("filter ") + st.Accent.Render(h.filter) + st.Accent.Render("▏")
	} else {
		title = st.Title.Render(title)
	}
	b.WriteString(title + "\n\n")
	items := h.items()
	if len(items) == 0 {
		b.WriteString(st.Faint.Render("  nothing matches · esc to clear"))
	}
	for i, o := range items {
		name := padRight(o.Name, 11)
		if i == h.cursor {
			b.WriteString(st.Accent.Render("▸ ") + st.Bold.Render(name) + " " + st.Muted.Render(truncate(o.Desc, w-16)))
		} else {
			b.WriteString("  " + st.Fg.Render(name) + " " + st.Faint.Render(truncate(o.Desc, w-16)))
		}
		if i < len(items)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func padRight(s string, n int) string {
	if r := len([]rune(s)); r < n {
		return s + strings.Repeat(" ", n-r)
	}
	return s
}
