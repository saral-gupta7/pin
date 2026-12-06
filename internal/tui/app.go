// Package tui is cue's interactive terminal UI.
package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/atotto/clipboard"

	"github.com/saral-gupta7/pin/internal/pdf"
	"github.com/saral-gupta7/pin/internal/ops"
)

type screen int

const (
	sHome screen = iota
	sPick
	sForm
	sRun
	sDone
	sInfo
)

// Options configures the TUI.
type Options struct {
	Files   []string // preselected input files
	Op      string   // preselected op
	Version string
}

// Model is the root Bubble Tea model.
type Model struct {
	ctx   context.Context
	opts  Options
	st    styles
	w, h  int
	engine string
	scr   screen
	tick  int

	home   homeModel
	pick   pickerModel
	form   formModel
	op     *ops.Op
	inputs []*pdf.Info

	run   runState
	info  infoModel
	toast string
	toastID int
}

// Run starts the TUI and blocks until it exits.
func Run(ctx context.Context, opts Options) error {
	m := New(ctx, opts)
	_, err := tea.NewProgram(m, tea.WithContext(ctx)).Run()
	m.run.stop()
	if err == tea.ErrProgramKilled && ctx.Err() != nil {
		return nil
	}
	return err
}

// New builds the root model.
func New(ctx context.Context, opts Options) *Model {
	m := &Model{ctx: ctx, opts: opts, st: newStyles(dark), engine: pdf.Engine()}
	m.home = newHome()
	cwd, _ := os.Getwd()
	m.pick = newPicker(cwd)
	for _, f := range opts.Files {
		if info, err := pdf.Probe(ctx, f); err == nil {
			m.inputs = append(m.inputs, info)
		} else {
			m.toast = err.Error()
		}
	}
	if len(m.inputs) > 0 {
		m.pick = newPicker(filepath.Dir(absPath(m.inputs[0].Path)))
		m.pick.focusName(filepath.Base(m.inputs[0].Path))
	}
	if op := ops.Find(opts.Op); op != nil {
		m.home.selectOp(op.Name)
		if len(m.inputs) == 0 { // `cue trim` with no file: go straight to the picker
			m.op = op
			m.pick.setOp(op)
			m.scr = sPick
		}
	}
	return m
}

func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

type tickMsg struct{}
type clearToastMsg struct{ id int }

func tickCmd() tea.Cmd {
	return tea.Tick(110*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *Model) flash(s string) tea.Cmd {
	m.toast = s
	m.toastID++
	id := m.toastID
	return tea.Tick(3500*time.Millisecond, func(time.Time) tea.Msg { return clearToastMsg{id} })
}

func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.RequestBackgroundColor, tickCmd(), m.pick.load()}
	if m.toast != "" {
		cmds = append(cmds, m.flash(m.toast))
	}
	if op := ops.Find(m.opts.Op); op != nil && len(m.inputs) >= max(1, op.MinInputs) {
		cmds = append(cmds, m.choose(op))
	}
	return tea.Batch(cmds...)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case tea.BackgroundColorMsg:
		if msg.IsDark() {
			m.st = newStyles(dark)
		} else {
			m.st = newStyles(light)
		}
		m.form.restyle(m.st)
		return m, nil
	case tickMsg:
		m.tick++
		if m.scr == sRun {
			m.run.poll()
		}
		return m, tickCmd()
	case clearToastMsg:
		if msg.id == m.toastID {
			m.toast = ""
		}
		return m, nil
	case dirMsg, probeMsg:
		var cmd tea.Cmd
		m.pick, cmd = m.pick.Update(msg)
		return m, cmd
	case finishedMsg:
		m.run.finish(msg.err)
		m.scr = sDone
		return m, nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			if m.scr == sRun {
				m.run.stop()
			}
			return m, tea.Quit
		}
		return m.key(msg)
	case tea.PasteMsg:
		if m.scr == sForm {
			return m, m.form.update(msg)
		}
	}
	return m, nil
}

func (m *Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch m.scr {
	case sHome:
		if (k == "q" && m.home.filter == "") || (k == "esc" && m.home.filter == "") {
			return m, tea.Quit
		}
		if op, ok := m.home.key(msg); ok {
			if len(m.inputs) >= max(1, op.MinInputs) {
				return m, m.choose(op)
			}
			m.op = op
			m.pick.setOp(op)
			m.scr = sPick
			return m, m.pick.load()
		}
	case sPick:
		if k == "esc" && m.pick.filter == "" {
			m.scr = sHome
			return m, nil
		}
		if k == "q" && m.pick.filter == "" {
			return m, tea.Quit
		}
		files, cmd := m.pick.key(msg)
		if files == nil {
			return m, cmd
		}
		m.inputs = nil
		for _, f := range files {
			info, err := pdf.Probe(m.ctx, f)
			if err != nil {
				return m, m.flash(err.Error())
			}
			m.inputs = append(m.inputs, info)
		}
		return m, m.choose(m.op)
	case sForm:
		switch k {
		case "esc":
			m.scr = sPick
			return m, m.pick.load()
		}
		run, cmd := m.form.key(msg)
		if run {
			return m, m.start()
		}
		return m, cmd
	case sRun:
		if k == "esc" || k == "q" {
			m.run.stop()
		}
	case sDone:
		switch k {
		case "q", "esc":
			return m, tea.Quit
		case "o":
			if m.run.err == nil {
				openPath(m.run.plan.Output)
				return m, m.flash("opened " + filepath.Base(m.run.plan.Output))
			}
		case "f":
			if m.run.err == nil {
				reveal(m.run.plan.Output)
			}
		case "c":
			return m, m.copy(pdf.Command(m.run.plan.Cmd))
		case "r", "enter":
			if m.run.err != nil {
				m.scr = sForm
				return m, nil
			}
			m.scr = sHome
			m.inputs = nil
			return m, nil
		case "n":
			// chain: run another op on the output
			if m.run.err == nil && !m.run.plan.MkDir && pdf.IsPDF(m.run.plan.Output) {
				if info, err := pdf.Probe(m.ctx, m.run.plan.Output); err == nil {
					m.inputs = []*pdf.Info{info}
					m.scr = sHome
					return m, m.flash("next op will use " + filepath.Base(info.Path))
				}
			}
		}
	case sInfo:
		switch k {
		case "q":
			return m, tea.Quit
		case "esc", "enter":
			m.scr = sHome
			return m, nil
		default:
			m.info.key(k)
		}
	}
	return m, nil
}

// choose moves to the form (or the info view) for op with m.inputs.
func (m *Model) choose(op *ops.Op) tea.Cmd {
	m.op = op
	if op.Inspect {
		m.info = infoModel{info: m.inputs[0]}
		m.scr = sInfo
		return nil
	}
	m.form = newForm(op, m.inputs, m.st)
	m.scr = sForm
	return m.form.focus()
}

func (m *Model) start() tea.Cmd {
	plan, err := m.form.plan()
	if err != nil {
		return m.flash(err.Error())
	}
	m.run = newRun(m.ctx, plan, m.inputs)
	m.scr = sRun
	return m.run.begin()
}

func (m *Model) copy(s string) tea.Cmd {
	if err := clipboard.WriteAll(s); err != nil {
		return tea.Batch(tea.SetClipboard(s), m.flash("copied (via terminal)"))
	}
	return m.flash("copied the command")
}

func openPath(p string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", p)
	case "windows":
		c = exec.Command("cmd", "/c", "start", "", p)
	default:
		c = exec.Command("xdg-open", p)
	}
	_ = c.Start()
}

func reveal(p string) {
	if runtime.GOOS == "darwin" {
		_ = exec.Command("open", "-R", p).Start()
		return
	}
	openPath(filepath.Dir(absPath(p)))
}

// ---- view -------------------------------------------------------------------------

func (m *Model) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	v.WindowTitle = "pin"
	if m.w == 0 {
		return v
	}
	w := min(m.w-4, 96)
	var body, help string
	switch m.scr {
	case sHome:
		body, help = m.home.view(m.st, w, m.inputs), m.st.help("↑↓", "move", "type", "filter", "enter", "select", "q", "quit")
	case sPick:
		body, help = m.pick.view(m.st, w, m.h-8, m.op), m.pick.help(m.st)
	case sForm:
		body, help = m.form.view(m.st, w), m.st.help("↑↓", "move", "←→", "change", "enter", "next / run", "esc", "back")
	case sRun:
		body, help = m.run.view(m.st, w, m.tick), m.st.help("esc", "cancel")
		pct := int(max(0, m.run.pct) * 100)
		state := tea.ProgressBarDefault
		if m.run.pct < 0 {
			state = tea.ProgressBarIndeterminate
		}
		v.ProgressBar = tea.NewProgressBar(state, pct)
	case sDone:
		body = m.run.doneView(m.st, w)
		if m.run.err != nil {
			help = m.st.help("enter", "edit options", "c", "copy command", "q", "quit")
		} else {
			help = m.st.help("o", "open", "f", "show in folder", "n", "use as next input", "c", "copy cmd", "r", "again", "q", "quit")
		}
	case sInfo:
		body, help = m.info.view(m.st, w, m.h-8), m.st.help("↑↓", "scroll", "esc", "back", "q", "quit")
	}
	header := m.header(w)
	footer := help
	if m.toast != "" {
		footer = m.st.Accent.Render("● ") + m.st.Fg.Render(truncate(m.toast, w-4))
	}
	page := lipgloss.JoinVertical(lipgloss.Left, header, "", body)
	gap := m.h - lipgloss.Height(page) - 3
	if gap < 1 {
		gap = 1
	}
	page += strings.Repeat("\n", gap) + footer
	v.Content = lipgloss.NewStyle().Padding(1, 2).Render(page)
	return v
}

func (m *Model) header(w int) string {
	dot := m.st.Accent.Render("●")
	if m.scr == sRun && m.tick%8 >= 4 {
		dot = lipgloss.NewStyle().Foreground(m.st.p.AccentDim).Render("●")
	}
	left := dot + " " + m.st.Bold.Render("pin")
	if m.op != nil && m.scr != sHome {
		left += m.st.Faint.Render("  /  ") + m.st.Muted.Render(m.op.Name)
	}
	right := m.st.Faint.Render(m.engine) + " " + m.st.OK.Render("✓")
	pad := w - lipgloss.Width(left) - lipgloss.Width(right)
	if pad < 2 {
		pad = 2
	}
	return left + strings.Repeat(" ", pad) + right
}

func truncate(s string, w int) string {
	s = strings.ReplaceAll(s, "\n", " · ")
	r := []rune(s)
	if w > 1 && len(r) > w {
		return string(r[:w-1]) + "…"
	}
	return s
}
