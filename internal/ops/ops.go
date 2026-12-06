// Package ops defines every action pin can perform. Each op describes its
// options once; the TUI turns them into a form and the CLI into flags.
package ops

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"

	"github.com/saral-gupta7/pin/internal/pdf"
)

// Kind is how a field is edited.
type Kind int

const (
	Text   Kind = iota // free text
	Choice             // one of Options, cycled with ←/→
	Secret             // a password: masked
)

// Field is one option of an op.
type Field struct {
	Key     string // also the CLI flag name
	Label   string
	Kind    Kind
	Options []string
	Default string
	Hint    string
	Free    bool              // Options are suggestions; any value is accepted from flags
	Show    func(Values) bool // nil = always shown
}

// Visible reports whether the field applies given the current values.
func (f Field) Visible(v Values) bool { return f.Show == nil || f.Show(v) }

// Values holds the chosen option values by key.
type Values map[string]string

// Plan is a ready-to-run job.
type Plan struct {
	Output string   // file, or folder when MkDir
	MkDir  bool     // Output is a folder that is created first
	Cmd    []string // the equivalent command line, shown to the user
	Run    func(ctx context.Context) error
	Total  int // pages to produce, for progress when Output is a folder
}

// Accept is what kind of files an op takes.
type Accept int

const (
	PDFs Accept = iota
	Images
)

// Op is one action.
type Op struct {
	Name      string
	Desc      string
	Fields    []Field
	Accept    Accept
	MinInputs int  // merge needs 2+
	Multi     bool // picker allows marking several files
	Inspect   bool // info: shows details instead of running
	Build     func(in []*pdf.Info, v Values) (*Plan, error)
}

// Defaults returns the default values of every field.
func (o *Op) Defaults() Values {
	v := Values{}
	for _, f := range o.Fields {
		v[f.Key] = f.Default
	}
	return v
}

// Find returns the op with the given name.
func Find(name string) *Op {
	for _, o := range All {
		if o.Name == name {
			return o
		}
	}
	return nil
}

// ---- helpers ----------------------------------------------------------------------

// OutputField is appended to every op that writes something.
var OutputField = Field{Key: "output", Label: "output", Kind: Text, Hint: "leave empty for an automatic name"}

func outPath(v Values, in *pdf.Info, suffix, ext string) string {
	if o := strings.TrimSpace(v["output"]); o != "" {
		if filepath.Ext(o) == "" && ext != "" {
			o += "." + ext
		}
		return o
	}
	return Unique(strings.TrimSuffix(in.Path, filepath.Ext(in.Path)) + "-" + suffix + "." + ext)
}

func outDir(v Values, in *pdf.Info, suffix string) string {
	if o := strings.TrimSpace(v["output"]); o != "" {
		return o
	}
	return Unique(strings.TrimSuffix(in.Path, filepath.Ext(in.Path)) + "-" + suffix)
}

// Unique returns p, or p with -2, -3, … before the extension if p exists.
func Unique(p string) string {
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return p
	}
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		c := fmt.Sprintf("%s-%d%s", base, i, ext)
		if _, err := os.Stat(c); os.IsNotExist(err) {
			return c
		}
	}
}

// pages parses a page selection like "1-3,7,10-" or "all"/"even"/"odd".
func pages(v Values, key string) ([]string, string, error) {
	s := strings.ReplaceAll(strings.TrimSpace(strings.ToLower(v[key])), " ", "")
	if s == "" || s == "all" {
		return nil, "", nil
	}
	sel, err := api.ParsePageSelection(s)
	if err != nil || len(sel) == 0 {
		return nil, "", fmt.Errorf("pages: can't read %q (try 1-3,7 or even / odd)", v[key])
	}
	return sel, s, nil
}

func needUnlocked(in *pdf.Info) error {
	if in.Encrypted && in.Pages == 0 {
		return fmt.Errorf("%s is locked; run unlock first", filepath.Base(in.Path))
	}
	return nil
}

func wrap(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s", pdf.Clean(err))
}

// withPages inserts "-p spec" after the first n command words.
func withPages(argv []string, n int, spec string) []string {
	if spec == "" {
		return argv
	}
	return append(argv[:n:n], append([]string{"-p", spec}, argv[n:]...)...)
}

func atoi(s string, lo, hi int, what string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s must be a whole number from %d to %d", what, lo, hi)
	}
	return n, nil
}
