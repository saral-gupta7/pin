// Package pdf wraps pdfcpu (built in) plus the optional ghostscript and
// poppler binaries, and describes PDF files for the UI.
package pdf

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func init() { api.DisableConfigDir() } // never write config files to the user's machine

// Conf returns a fresh pdfcpu configuration (optionally with a password).
func Conf(password string) *model.Configuration {
	c := model.NewDefaultConfiguration()
	c.ValidationMode = model.ValidationRelaxed
	if password != "" {
		c.UserPW, c.OwnerPW = password, password
	}
	return c
}

// Info describes a PDF (or an image, for the images op).
type Info struct {
	Path      string
	Size      int64
	Image     bool
	Pages     int
	Version   string
	Title     string
	Author    string
	Producer  string
	PageSize  string
	Encrypted bool
	Bookmarks bool
	Forms     bool
}

var imageExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".tif": true, ".tiff": true, ".gif": true, ".bmp": true}

// IsImage reports whether path is an image pdfcpu can import.
func IsImage(path string) bool { return imageExt[strings.ToLower(filepath.Ext(path))] }

// IsPDF reports whether path looks like a PDF.
func IsPDF(path string) bool { return strings.EqualFold(filepath.Ext(path), ".pdf") }

// Probe reads basic facts about a PDF or image.
func Probe(ctx context.Context, path string) (*Info, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, fmt.Errorf("%s is a folder", path)
	}
	in := &Info{Path: path, Size: st.Size()}
	if IsImage(path) {
		in.Image = true
		return in, nil
	}
	if !IsPDF(path) {
		return nil, fmt.Errorf("%s isn't a PDF", filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	pi, err := api.PDFInfo(ctx, f, filepath.Base(path), nil, false, Conf(""))
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "password") || strings.Contains(err.Error(), "encrypt") {
			in.Encrypted = true
			return in, nil
		}
		return nil, fmt.Errorf("can't read %s: %s", filepath.Base(path), Clean(err))
	}
	in.Pages, in.Version = pi.PageCount, pi.Version
	in.Title, in.Author, in.Producer = pi.Title, pi.Author, pi.Producer
	in.Encrypted, in.Bookmarks, in.Forms = pi.Encrypted, pi.Outlines, pi.Form
	dims := pi.Dimensions
	if len(dims) == 0 {
		for d := range pi.PageDimensions {
			dims = append(dims, d)
		}
	}
	if len(dims) > 0 {
		in.PageSize = PaperName(dims[0])
		if len(dims) > 1 {
			base := map[string]bool{}
			for _, d := range dims {
				base[strings.Fields(PaperName(d))[0]] = true
			}
			in.PageSize = "mixed sizes"
			if len(base) == 1 {
				in.PageSize = strings.Fields(in.PageSize)[0]
				for b := range base {
					in.PageSize = b + ", mixed orientation"
				}
			}
		}
	}
	return in, nil
}

// PaperName turns a page size in points into "A4 portrait" or "612×792 pt".
func PaperName(d types.Dim) string {
	w, h := d.Width, d.Height
	orient := "portrait"
	if w > h {
		w, h = h, w
		orient = "landscape"
	}
	papers := []struct {
		name string
		w, h float64
	}{{"A3", 842, 1191}, {"A4", 595, 842}, {"A5", 420, 595}, {"Letter", 612, 792}, {"Legal", 612, 1008}, {"Tabloid", 792, 1224}}
	for _, p := range papers {
		if math.Abs(w-p.w) < 4 && math.Abs(h-p.h) < 4 {
			return p.name + " " + orient
		}
	}
	return fmt.Sprintf("%.0f×%.0f mm", d.Width*25.4/72, d.Height*25.4/72)
}

// Summary is a one-line description: "24 pages · A4 portrait · 3.1 MB".
func (i *Info) Summary() string {
	if i.Image {
		return "image · " + HumanSize(i.Size)
	}
	var parts []string
	if i.Encrypted && i.Pages == 0 {
		parts = append(parts, "locked")
	} else {
		parts = append(parts, plural(i.Pages, "page"))
	}
	if i.PageSize != "" {
		parts = append(parts, i.PageSize)
	}
	parts = append(parts, HumanSize(i.Size))
	return strings.Join(parts, " · ")
}

func plural(n int, s string) string {
	if n == 1 {
		return "1 " + s
	}
	return fmt.Sprintf("%d %ss", n, s)
}

// Section is a titled group of label/value rows.
type Section struct {
	Title string
	Rows  [][2]string
}

// Describe returns readable sections for the info view.
func (i *Info) Describe() []Section {
	file := Section{Title: "file", Rows: [][2]string{{"name", filepath.Base(i.Path)}, {"size", HumanSize(i.Size)}}}
	if i.Image {
		return []Section{file}
	}
	if i.Version != "" {
		file.Rows = append(file.Rows, [2]string{"pdf version", i.Version})
	}
	doc := Section{Title: "document"}
	if i.Encrypted && i.Pages == 0 {
		doc.Rows = append(doc.Rows, [2]string{"status", "locked · unlock it with pin unlock"})
		return []Section{file, doc}
	}
	doc.Rows = append(doc.Rows, [2]string{"pages", fmt.Sprint(i.Pages)})
	if i.PageSize != "" {
		doc.Rows = append(doc.Rows, [2]string{"page size", i.PageSize})
	}
	for _, r := range [][2]string{{"title", i.Title}, {"author", i.Author}, {"made with", i.Producer}} {
		if strings.TrimSpace(r[1]) != "" {
			doc.Rows = append(doc.Rows, r)
		}
	}
	var flags []string
	if i.Encrypted {
		flags = append(flags, "encrypted")
	}
	if i.Bookmarks {
		flags = append(flags, "bookmarks")
	}
	if i.Forms {
		flags = append(flags, "form fields")
	}
	if len(flags) > 0 {
		doc.Rows = append(doc.Rows, [2]string{"has", strings.Join(flags, ", ")})
	}
	return []Section{file, doc}
}

// Brief is a compact section for the picker preview.
func (i *Info) Brief() Section {
	s := Section{Title: "preview"}
	if i.Image {
		s.Rows = [][2]string{{"type", "image"}, {"size", HumanSize(i.Size)}}
		return s
	}
	if i.Encrypted && i.Pages == 0 {
		s.Rows = [][2]string{{"status", "locked"}, {"size", HumanSize(i.Size)}}
		return s
	}
	s.Rows = [][2]string{{"pages", fmt.Sprint(i.Pages)}}
	if i.PageSize != "" {
		s.Rows = append(s.Rows, [2]string{"paper", i.PageSize})
	}
	s.Rows = append(s.Rows, [2]string{"size", HumanSize(i.Size)})
	if t := strings.TrimSpace(i.Title); t != "" {
		s.Rows = append(s.Rows, [2]string{"title", t})
	}
	return s
}

// HumanSize formats bytes as "3.1 MB".
func HumanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	v := float64(n) / float64(div)
	if v >= 100 {
		return fmt.Sprintf("%.0f %cB", v, "KMGTPE"[exp])
	}
	return fmt.Sprintf("%.1f %cB", v, "KMGTPE"[exp])
}

var safeArg = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// Quote shell-quotes s when needed.
func Quote(s string) string {
	if s != "" && safeArg.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Command renders argv as a shell command line.
func Command(argv []string) string {
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = Quote(a)
	}
	return strings.Join(q, " ")
}

// Clean trims pdfcpu's error prefixes into something readable.
func Clean(err error) string {
	s := err.Error()
	for _, p := range []string{"pdfcpu: ", "pdfcpu:"} {
		s = strings.ReplaceAll(s, p, "")
	}
	return strings.TrimSpace(s)
}

// Has reports whether an optional helper binary is installed.
func Has(bin string) bool { _, err := exec.LookPath(bin); return err == nil }

// Exec runs an external command, returning its stderr on failure.
func Exec(ctx context.Context, argv []string) error {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return context.Canceled
	}
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if lines := strings.Split(msg, "\n"); len(lines) > 3 {
			msg = strings.Join(lines[len(lines)-3:], "\n")
		}
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s: %s", argv[0], msg)
	}
	return nil
}

// Version is pin's engine description for the header.
func Engine() string { return "pdfcpu " + model.VersionStr }
