package tui

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/pin/internal/pdf"
	"github.com/saral-gupta7/pin/internal/ops"
)

// accepts reports whether the picker should list a file for the current op.
func accepts(images bool, name string) bool {
	if images {
		return pdf.IsImage(name)
	}
	return pdf.IsPDF(name)
}

type entry struct {
	name  string
	dir   bool
	size  int64
	mtime time.Time
}

type dirMsg struct {
	dir     string
	entries []entry
	err     error
}

type probeMsg struct {
	path string
	info *pdf.Info
	err  error
}

type pickerModel struct {
	dir     string
	entries []entry
	err     error
	cursor  int
	offset  int
	filter  string
	hidden  bool
	multi   bool
	min     int  // files needed before enter confirms (multi mode)
	images  bool // list images instead of PDFs
	marked  []string
	want    string // name to focus after loading
	probes  map[string]probeMsg
}

func newPicker(dir string) pickerModel {
	return pickerModel{dir: dir, probes: map[string]probeMsg{}}
}

func (p *pickerModel) focusName(name string) { p.want = name }

func (p pickerModel) load() tea.Cmd {
	dir, hidden, images := p.dir, p.hidden, p.images
	return func() tea.Msg {
		des, err := os.ReadDir(dir)
		if err != nil {
			return dirMsg{dir: dir, err: err}
		}
		var out []entry
		for _, d := range des {
			n := d.Name()
			if !hidden && strings.HasPrefix(n, ".") {
				continue
			}
			isDir := d.IsDir()
			if d.Type()&os.ModeSymlink != 0 {
				if st, err := os.Stat(filepath.Join(dir, n)); err == nil {
					isDir = st.IsDir()
				}
			}
			if !isDir && !accepts(images, n) {
				continue
			}
			e := entry{name: n, dir: isDir}
			if info, err := d.Info(); err == nil {
				e.size, e.mtime = info.Size(), info.ModTime()
			}
			out = append(out, e)
		}
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].dir != out[j].dir {
				return !out[i].dir // media first: that's what you came for
			}
			if !out[i].dir {
				return out[i].mtime.After(out[j].mtime) // newest media first
			}
			return strings.ToLower(out[i].name) < strings.ToLower(out[j].name)
		})
		return dirMsg{dir: dir, entries: out}
	}
}

func (p pickerModel) visible() []entry {
	if p.filter == "" {
		return p.entries
	}
	f := strings.ToLower(p.filter)
	var out []entry
	for _, e := range p.entries {
		if strings.Contains(strings.ToLower(e.name), f) {
			out = append(out, e)
		}
	}
	return out
}

func (p pickerModel) current() (entry, bool) {
	v := p.visible()
	if p.cursor < len(v) {
		return v[p.cursor], true
	}
	return entry{}, false
}

func (p *pickerModel) probeCurrent() tea.Cmd {
	e, ok := p.current()
	if !ok || e.dir {
		return nil
	}
	path := filepath.Join(p.dir, e.name)
	if _, done := p.probes[path]; done {
		return nil
	}
	p.probes[path] = probeMsg{path: path} // in flight
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		info, err := pdf.Probe(ctx, path)
		return probeMsg{path: path, info: info, err: err}
	}
}

func (p pickerModel) Update(msg tea.Msg) (pickerModel, tea.Cmd) {
	switch msg := msg.(type) {
	case dirMsg:
		if msg.dir != p.dir {
			return p, nil
		}
		p.entries, p.err, p.cursor, p.offset = msg.entries, msg.err, 0, 0
		if p.want != "" {
			for i, e := range p.visible() {
				if e.name == p.want {
					p.cursor = i
				}
			}
			p.want = ""
		}
		return p, p.probeCurrent()
	case probeMsg:
		p.probes[msg.path] = msg
	}
	return p, nil
}

func (p *pickerModel) isMarked(path string) int {
	for i, m := range p.marked {
		if m == path {
			return i + 1
		}
	}
	return 0
}

func (p *pickerModel) toggle(path string) {
	if i := p.isMarked(path); i > 0 {
		p.marked = append(p.marked[:i-1], p.marked[i:]...)
		return
	}
	p.marked = append(p.marked, path)
}

// key handles a key press; it returns the chosen files once the user confirms.
func (p *pickerModel) key(msg tea.KeyPressMsg) ([]string, tea.Cmd) {
	vis := p.visible()
	n := len(vis)
	switch msg.String() {
	case "up", "ctrl+p":
		if n > 0 {
			p.cursor = (p.cursor - 1 + n) % n
		}
	case "down", "ctrl+n", "tab":
		if n > 0 {
			p.cursor = (p.cursor + 1) % n
		}
	case "pgup":
		p.cursor = max(0, p.cursor-10)
	case "pgdown":
		p.cursor = min(max(0, n-1), p.cursor+10)
	case "left":
		return nil, p.up()
	case "backspace":
		if p.filter != "" {
			p.filter = p.filter[:len(p.filter)-1]
			p.cursor = 0
			break
		}
		return nil, p.up()
	case "esc":
		p.filter, p.cursor = "", 0
	case "ctrl+h", "ctrl+.":
		p.hidden = !p.hidden
		return nil, p.load()
	case "space":
		if e, ok := p.current(); ok && !e.dir && p.multi {
			p.toggle(filepath.Join(p.dir, e.name))
		}
	case "enter", "right":
		e, ok := p.current()
		if !ok {
			if p.multi && len(p.marked) >= p.min {
				return relAll(p.marked), nil
			}
			break
		}
		if e.dir {
			p.dir = filepath.Join(p.dir, e.name)
			p.filter = ""
			return nil, p.load()
		}
		if msg.String() == "right" {
			break
		}
		path := filepath.Join(p.dir, e.name)
		if !p.multi {
			return []string{Rel(path)}, nil
		}
		if len(p.marked) >= p.min && p.isMarked(path) > 0 {
			return relAll(p.marked), nil
		}
		p.toggle(path)
		if p.isMarked(path) > 0 && p.cursor < n-1 {
			p.cursor++
		}
	default:
		t := msg.Key().Text
		if t == "" || t == " " {
			break
		}
		if p.filter == "" && (t == "j" || t == "k") && n > 0 {
			if t == "j" {
				p.cursor = (p.cursor + 1) % n
			} else {
				p.cursor = (p.cursor - 1 + n) % n
			}
			break
		}
		if t == "~" && p.filter == "" {
			if home, err := os.UserHomeDir(); err == nil {
				p.dir = home
				return nil, p.load()
			}
		}
		p.filter += t
		p.cursor = 0
	}
	return nil, p.probeCurrent()
}

func (p *pickerModel) up() tea.Cmd {
	parent := filepath.Dir(p.dir)
	if parent == p.dir {
		return nil
	}
	p.want = filepath.Base(p.dir)
	p.dir = parent
	p.filter = ""
	return p.load()
}

func (p pickerModel) help(st styles) string {
	if p.multi {
		return st.help("space", "mark", "enter", "mark · done", "←", "up a folder", "type", "filter", "esc", "back")
	}
	return st.help("↑↓", "move", "enter", "choose", "←", "up a folder", "~", "home", "type", "filter", "esc", "back")
}

func tildify(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

func (p *pickerModel) view(st styles, w, h int, op *ops.Op) string {
	title := "pick a PDF"
	switch {
	case p.images:
		title = "pick images, in page order"
	case p.multi:
		title = "pick the PDFs to merge, in order"
	}
	head := st.Title.Render(title) + "  " + st.Faint.Render(truncate(tildify(p.dir), w-lipgloss.Width(title)-4))
	if p.filter != "" {
		head += "\n" + st.Fg.Render("filter ") + st.Accent.Render(p.filter+"▏")
	} else if p.multi {
		need := ""
		if len(p.marked) < p.min {
			need = " · need at least " + strconv.Itoa(p.min)
		} else {
			need = " · enter on a marked file to continue"
		}
		head += "\n" + st.Muted.Render(strconv.Itoa(len(p.marked))+" marked") + st.Faint.Render(need)
	}
	listW := w
	showSide := w >= 72
	if showSide {
		listW = w * 55 / 100
	}
	rows := max(3, h-4)
	vis := p.visible()
	if p.cursor < p.offset {
		p.offset = p.cursor
	}
	if p.cursor >= p.offset+rows {
		p.offset = p.cursor - rows + 1
	}
	var lines []string
	if p.err != nil {
		lines = append(lines, st.Err.Render(p.err.Error()))
	} else if len(vis) == 0 {
		msg := "no PDFs here · ← to go up"
		if p.images {
			msg = "no images here · ← to go up"
		}
		if p.filter != "" {
			msg = "nothing matches · esc to clear"
		}
		lines = append(lines, st.Faint.Render(msg))
	}
	for i := p.offset; i < len(vis) && i < p.offset+rows; i++ {
		e := vis[i]
		mark := "  "
		if n := p.isMarked(filepath.Join(p.dir, e.name)); n > 0 {
			mark = st.Accent.Render(strconv.Itoa(n)) + " "
			if n > 9 {
				mark = st.Accent.Render("•") + " "
			}
		}
		name, meta := e.name, pdf.HumanSize(e.size)
		if e.dir {
			name, meta = e.name+"/", ""
		}
		nameW := listW - 14
		line := padRight(truncate(name, nameW), nameW)
		if i == p.cursor {
			line = st.Accent.Render("▸") + mark + st.Bold.Render(line) + " " + st.Muted.Render(padLeft(meta, 9))
		} else if e.dir {
			line = " " + mark + st.Muted.Render(line) + " " + st.Faint.Render(padLeft(meta, 9))
		} else {
			line = " " + mark + st.Fg.Render(line) + " " + st.Faint.Render(padLeft(meta, 9))
		}
		lines = append(lines, line)
	}
	list := strings.Join(lines, "\n")
	if !showSide {
		return head + "\n\n" + list
	}
	side := p.side(st, w-listW-4)
	return head + "\n\n" + lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(listW).Render(list), "    ", side)
}

func (p *pickerModel) side(st styles, w int) string {
	e, ok := p.current()
	if !ok {
		return ""
	}
	if e.dir {
		return st.Faint.Render("folder")
	}
	pr, ok := p.probes[filepath.Join(p.dir, e.name)]
	switch {
	case !ok || (pr.info == nil && pr.err == nil):
		return st.Faint.Render("reading…")
	case pr.err != nil:
		return st.Err.Render(truncate(pr.err.Error(), w))
	}
	return renderSections(st, []pdf.Section{pr.info.Brief()}, w)
}

func padLeft(s string, n int) string {
	if r := len([]rune(s)); r < n {
		return strings.Repeat(" ", n-r) + s
	}
	return s
}

// renderSections draws label/value groups.
func renderSections(st styles, secs []pdf.Section, w int) string {
	var b strings.Builder
	for i, s := range secs {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(st.Accent.Render(s.Title) + "\n")
		for _, r := range s.Rows {
			b.WriteString(st.Faint.Render(padRight(r[0], 12)) + st.Fg.Render(truncate(r[1], max(8, w-12))) + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// Rel shortens path to be relative to the working directory when it lives
// inside it, so commands stay readable and copy-pasteable.
func Rel(path string) string {
	cwd, err := os.Getwd()
	if err != nil {
		return path
	}
	if r, err := filepath.Rel(cwd, path); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return path
}

func relAll(ps []string) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = Rel(p)
	}
	return out
}

func (p *pickerModel) setOp(op *ops.Op) {
	p.multi = op.Multi
	p.min = max(1, op.MinInputs)
	p.images = op.Accept == ops.Images
	p.marked = nil
	p.filter = ""
}
