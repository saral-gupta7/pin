package tui

import (
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/pin/internal/pdf"
	"github.com/saral-gupta7/pin/internal/ops"
)

type formModel struct {
	op     *ops.Op
	inputs []*pdf.Info
	vals   ops.Values
	texts  map[string]*textinput.Model
	cursor int // index into rows(); len(rows()) is the run button
}

func newForm(op *ops.Op, inputs []*pdf.Info, st styles) formModel {
	f := formModel{op: op, inputs: inputs, vals: op.Defaults(), texts: map[string]*textinput.Model{}}
	for _, fd := range op.Fields {
		if fd.Kind == ops.Choice {
			continue
		}
		ti := textinput.New()
		ti.Prompt = ""
		if fd.Kind == ops.Secret {
			ti.EchoMode = textinput.EchoPassword
			ti.EchoCharacter = '•'
		}
		ti.SetValue(f.vals[fd.Key])
		ti.SetWidth(48)
		f.texts[fd.Key] = &ti
	}
	f.restyle(st)
	return f
}

func (f *formModel) restyle(st styles) {
	for _, ti := range f.texts {
		s := ti.Styles()
		s.Focused.Text = st.Bold
		s.Blurred.Text = st.Fg
		s.Focused.Placeholder = st.Faint
		s.Blurred.Placeholder = st.Faint
		s.Cursor.Color = st.p.Accent
		ti.SetStyles(s)
	}
}

func (f *formModel) rows() []ops.Field {
	var out []ops.Field
	for _, fd := range f.op.Fields {
		if fd.Visible(f.vals) {
			out = append(out, fd)
		}
	}
	return out
}

func (f *formModel) sync() {
	for k, ti := range f.texts {
		f.vals[k] = ti.Value()
	}
}

func (f *formModel) plan() (*ops.Plan, error) {
	f.sync()
	return f.op.Build(f.inputs, f.vals)
}

// focus focuses the text input under the cursor (if any).
func (f *formModel) focus() tea.Cmd {
	rows := f.rows()
	var cmd tea.Cmd
	for k, ti := range f.texts {
		if f.cursor < len(rows) && rows[f.cursor].Key == k {
			cmd = ti.Focus()
			ti.CursorEnd()
		} else {
			ti.Blur()
		}
	}
	return cmd
}

func (f *formModel) move(d int) tea.Cmd {
	n := len(f.rows()) + 1
	f.cursor = (f.cursor + d + n) % n
	return f.focus()
}

func (f *formModel) update(msg tea.Msg) tea.Cmd {
	rows := f.rows()
	if f.cursor < len(rows) {
		if ti, ok := f.texts[rows[f.cursor].Key]; ok {
			var cmd tea.Cmd
			*ti, cmd = ti.Update(msg)
			f.sync()
			return cmd
		}
	}
	return nil
}

// key handles a key; run is true when the user hits the run button.
func (f *formModel) key(msg tea.KeyPressMsg) (run bool, cmd tea.Cmd) {
	rows := f.rows()
	onRun := f.cursor >= len(rows)
	var cur ops.Field
	if !onRun {
		cur = rows[f.cursor]
	}
	switch msg.String() {
	case "up", "shift+tab", "ctrl+p":
		return false, f.move(-1)
	case "down", "tab", "ctrl+n":
		return false, f.move(1)
	case "ctrl+r", "ctrl+enter":
		return true, nil
	case "enter":
		if onRun {
			return true, nil
		}
		return false, f.move(1)
	case "left", "right", "h", "l":
		if !onRun && cur.Kind == ops.Choice {
			d := 1
			if s := msg.String(); s == "left" || s == "h" {
				d = -1
			}
			opts := cur.Options
			i := 0
			for k, o := range opts {
				if o == f.vals[cur.Key] {
					i = k
				}
			}
			f.vals[cur.Key] = opts[(i+d+len(opts))%len(opts)]
			return false, nil
		}
	case "space":
		if !onRun && cur.Kind == ops.Choice {
			return f.key(tea.KeyPressMsg{Code: tea.KeyRight})
		}
	}
	if !onRun && cur.Kind != ops.Choice {
		return false, f.update(msg)
	}
	return false, nil
}

func (f *formModel) view(st styles, w int) string {
	f.sync()
	var b strings.Builder
	if len(f.inputs) == 1 {
		in := f.inputs[0]
		b.WriteString(st.Title.Render(filepath.Base(in.Path)) + "  " + st.Faint.Render(in.Summary()) + "\n\n")
	} else {
		b.WriteString(st.Title.Render(strings.Join(names(f.inputs), " + ")) + "\n\n")
	}
	plan, err := f.op.Build(f.inputs, f.vals)
	rows := f.rows()
	var hint string
	for i, fd := range rows {
		sel := i == f.cursor
		label := padRight(fd.Label, 14)
		if sel {
			b.WriteString(st.Accent.Render("▸ ") + st.Fg.Render(label))
			hint = fd.Hint
		} else {
			b.WriteString("  " + st.Muted.Render(label))
		}
		switch fd.Kind {
		case ops.Choice:
			b.WriteString(f.choiceView(st, fd, sel))
		default:
			ti := f.texts[fd.Key]
			if fd.Key == "output" && plan != nil {
				ti.Placeholder = filepath.Base(plan.Output)
			} else if fd.Kind == ops.Secret && ti.Placeholder == "" {
				ti.Placeholder = "type it, it stays hidden"
			}
			b.WriteString(ti.View())
		}
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	button := "  run ▸  "
	if f.cursor >= len(rows) {
		b.WriteString(lipgloss.NewStyle().Background(st.p.Accent).Foreground(lipgloss.Color("#1A1408")).Bold(true).Render(button))
		hint = "enter to start · ctrl+r runs from anywhere"
	} else {
		b.WriteString(lipgloss.NewStyle().Foreground(st.p.Muted).Render("[" + strings.Trim(button, " ") + "]"))
	}
	if hint != "" {
		b.WriteString("   " + st.Hint.Render(truncate(hint, w-16)))
	}
	b.WriteString("\n\n")
	box := st.Cmd.Width(w)
	if err != nil {
		b.WriteString(box.BorderForeground(st.p.Err).Render(st.Err.Render(err.Error())))
	} else {
		b.WriteString(box.Render(commandView(st, plan.Cmd, w-4)))
	}
	return b.String()
}

func (f *formModel) choiceView(st styles, fd ops.Field, sel bool) string {
	var parts []string
	for _, o := range fd.Options {
		if o == f.vals[fd.Key] {
			if sel {
				parts = append(parts, st.Accent.Render("● ")+st.Bold.Render(o))
			} else {
				parts = append(parts, st.Fg.Render("● "+o))
			}
		} else {
			parts = append(parts, st.Faint.Render("○ "+o))
		}
	}
	return strings.Join(parts, "  ")
}

// commandView highlights a command: program in accent, flags muted, values bright.
func commandView(st styles, argv []string, w int) string {
	if len(argv) == 0 {
		return ""
	}
	var parts []string
	parts = append(parts, st.Accent.Render(argv[0]))
	for _, a := range argv[1:] {
		q := pdf.Quote(a)
		if strings.HasPrefix(a, "-") && len(a) > 1 && (a[1] < '0' || a[1] > '9') {
			parts = append(parts, st.Muted.Render(q))
		} else {
			parts = append(parts, st.Fg.Render(q))
		}
	}
	return lipgloss.NewStyle().Width(w).Render(strings.Join(parts, " "))
}

func names(in []*pdf.Info) []string {
	out := make([]string, len(in))
	for i, x := range in {
		out[i] = filepath.Base(x.Path)
	}
	return out
}
