package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/pin/internal/ops"
	"github.com/saral-gupta7/pin/internal/pdf"
)

type finishedMsg struct{ err error }

type runState struct {
	plan     *ops.Plan
	inputs   []*pdf.Info
	pct      float64 // 0..1, or -1 when unknown
	cancel   context.CancelFunc
	ch       chan tea.Msg
	started  time.Time
	elapsed  time.Duration
	err      error
	inSize   int64
	outSize  int64
	files    int
	canceled bool
	result   *pdf.Info
}

func newRun(parent context.Context, plan *ops.Plan, inputs []*pdf.Info) runState {
	ctx, cancel := context.WithCancel(parent)
	r := runState{plan: plan, inputs: inputs, cancel: cancel, ch: make(chan tea.Msg, 1), started: time.Now(), pct: -1}
	for _, i := range inputs {
		r.inSize += i.Size
	}
	go func() {
		var err error
		if plan.MkDir {
			err = os.MkdirAll(plan.Output, 0o755)
		}
		if err == nil {
			err = plan.Run(ctx)
		}
		r.ch <- finishedMsg{err}
	}()
	return r
}

func (r *runState) begin() tea.Cmd {
	ch := r.ch
	return func() tea.Msg { return <-ch }
}

// poll estimates progress for jobs that write a folder of files.
func (r *runState) poll() {
	if r.plan == nil || !r.plan.MkDir || r.plan.Total <= 0 {
		return
	}
	if des, err := os.ReadDir(r.plan.Output); err == nil {
		r.pct = min(1, float64(len(des))/float64(r.plan.Total))
	}
}

func (r *runState) stop() {
	if r.cancel != nil {
		r.canceled = true
		r.cancel()
	}
}

func (r *runState) finish(err error) {
	r.elapsed = time.Since(r.started)
	r.err = err
	if r.canceled && err != nil {
		r.err = errors.New("canceled")
	}
	if err != nil {
		if !r.plan.MkDir {
			os.Remove(r.plan.Output)
		}
		return
	}
	r.outSize, r.files = sizeOf(r.plan.Output)
	if !r.plan.MkDir && pdf.IsPDF(r.plan.Output) {
		r.result, _ = pdf.Probe(context.Background(), r.plan.Output)
	}
}

func sizeOf(p string) (int64, int) {
	st, err := os.Stat(p)
	if err != nil {
		return 0, 0
	}
	if !st.IsDir() {
		return st.Size(), 1
	}
	var n int64
	var c int
	filepath.WalkDir(p, func(_ string, d os.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			if i, err := d.Info(); err == nil {
				n += i.Size()
				c++
			}
		}
		return nil
	})
	return n, c
}

func (r *runState) view(st styles, w, tick int) string {
	var b strings.Builder
	b.WriteString(st.Title.Render(truncate(strings.Join(names(r.inputs), " + "), w)) + "\n")
	b.WriteString(st.Faint.Render("→ "+filepath.Base(r.plan.Output)) + "\n\n")
	barW := min(w, 64)
	if r.pct >= 0 {
		b.WriteString(st.bar(barW, r.pct) + "  " + st.Bold.Render(fmt.Sprintf("%3.0f%%", r.pct*100)))
	} else {
		pos := tick % (barW * 2)
		if pos >= barW {
			pos = barW*2 - pos - 1
		}
		seg := 8
		b.WriteString(st.Faint.Render(strings.Repeat("━", max(0, pos-seg/2))) +
			st.Accent.Render(strings.Repeat("━", min(seg, barW))) +
			st.Faint.Render(strings.Repeat("━", max(0, barW-max(0, pos-seg/2)-seg))))
	}
	b.WriteString("\n\n" + st.Faint.Render(time.Since(r.started).Truncate(100*time.Millisecond).String()))
	return b.String()
}

func (r *runState) doneView(st styles, w int) string {
	var b strings.Builder
	if r.err != nil {
		if r.canceled {
			b.WriteString(st.Muted.Render("✕ canceled") + st.Faint.Render(" · nothing was saved") + "\n\n")
		} else {
			b.WriteString(st.Err.Render("✕ that didn't work") + "\n\n")
			b.WriteString(st.Cmd.Width(w).BorderForeground(st.p.Err).Render(st.Fg.Render(r.err.Error())) + "\n\n")
		}
		b.WriteString(st.Cmd.Width(w).Render(commandView(st, r.plan.Cmd, w-4)))
		return b.String()
	}
	b.WriteString(st.OK.Render("✓ done") + st.Faint.Render(" in "+human(r.elapsed)) + "\n\n")
	out := r.plan.Output
	if r.plan.MkDir {
		out += string(os.PathSeparator)
	}
	b.WriteString(st.Faint.Render("saved   ") + st.Bold.Render(tildify(absPath(out))) + "\n")
	if r.plan.MkDir {
		b.WriteString(st.Faint.Render("files   ") + st.Fg.Render(fmt.Sprintf("%d", r.files)) + st.Faint.Render(" · "+pdf.HumanSize(r.outSize)) + "\n")
	} else if r.outSize > 0 {
		line := st.Faint.Render("size    ") + st.Fg.Render(pdf.HumanSize(r.inSize)) + st.Faint.Render(" → ") + st.Bold.Render(pdf.HumanSize(r.outSize))
		if r.inSize > 0 {
			d := (float64(r.outSize)/float64(r.inSize) - 1) * 100
			pct := fmt.Sprintf("  %+.0f%%", d)
			if d <= 0 {
				line += st.OK.Render(pct)
			} else {
				line += st.Muted.Render(pct)
			}
		}
		b.WriteString(line + "\n")
	}
	if r.result != nil {
		b.WriteString(st.Faint.Render("result  ") + st.Fg.Render(r.result.Summary()) + "\n")
	}
	b.WriteString("\n" + st.Cmd.Width(w).Render(commandView(st, r.plan.Cmd, w-4)))
	return b.String()
}

func human(d time.Duration) string {
	if d < time.Second {
		return d.Round(time.Millisecond).String()
	}
	return d.Round(100 * time.Millisecond).String()
}

// ---- info -------------------------------------------------------------------------

type infoModel struct {
	info   *pdf.Info
	offset int
}

func (m *infoModel) key(k string) {
	switch k {
	case "up", "k":
		m.offset = max(0, m.offset-1)
	case "down", "j":
		m.offset++
	}
}

func (m *infoModel) view(st styles, w, h int) string {
	lines := strings.Split(renderSections(st, m.info.Describe(), w), "\n")
	if m.offset > max(0, len(lines)-h) {
		m.offset = max(0, len(lines)-h)
	}
	return strings.Join(lines[m.offset:min(len(lines), m.offset+max(1, h))], "\n")
}

var _ = lipgloss.Width
