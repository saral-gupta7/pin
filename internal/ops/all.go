package ops

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/saral-gupta7/pin/internal/pdf"
)

// All is every op, in menu order.
var All = []*Op{
	mergeOp, splitOp, pagesOp, rotateOp, compressOp, lockOp, unlockOp,
	watermarkOp, numberOp, imagesOp, renderOp, layoutOp, infoOp,
}

const masked = "••••••"

// ---- merge ------------------------------------------------------------------------

var mergeOp = &Op{
	Name: "merge", Desc: "join PDFs into one, in the order you pick", MinInputs: 2, Multi: true,
	Fields: []Field{OutputField},
	Build: func(in []*pdf.Info, v Values) (*Plan, error) {
		files := make([]string, len(in))
		for i, f := range in {
			if err := needUnlocked(f); err != nil {
				return nil, err
			}
			files[i] = f.Path
		}
		out := outPath(v, in[0], "merged", "pdf")
		return &Plan{Output: out, Cmd: append([]string{"pdfcpu", "merge", out}, files...),
			Run: func(ctx context.Context) error {
				return wrap(api.MergeCreateFile(ctx, files, out, false, pdf.Conf("")))
			}}, nil
	},
}

// ---- split ------------------------------------------------------------------------

var splitOp = &Op{
	Name: "split", Desc: "break into single pages, chunks, or at page numbers",
	Fields: []Field{
		{Key: "by", Label: "split", Kind: Choice, Options: []string{"every page", "every n", "at pages"}, Default: "every page"},
		{Key: "n", Label: "pages each", Kind: Text, Default: "2", Show: func(v Values) bool { return v["by"] == "every n" }},
		{Key: "at", Label: "start new at", Kind: Text, Default: "", Hint: "page numbers that begin a new file, e.g. 5,12",
			Show: func(v Values) bool { return v["by"] == "at pages" }},
		OutputField,
	},
	Build: func(in []*pdf.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needUnlocked(src); err != nil {
			return nil, err
		}
		dir := outDir(v, src, "split")
		switch v["by"] {
		case "at pages":
			var nrs []int
			var raw []string
			for _, p := range strings.FieldsFunc(v["at"], func(r rune) bool { return r == ',' || r == ' ' }) {
				n, err := atoi(p, 2, max(2, src.Pages), "each split point")
				if err != nil {
					return nil, err
				}
				nrs = append(nrs, n)
				raw = append(raw, p)
			}
			if len(nrs) == 0 {
				return nil, fmt.Errorf("give at least one page number to split at, e.g. 5")
			}
			return &Plan{Output: dir, MkDir: true, Total: len(nrs) + 1,
				Cmd: append([]string{"pdfcpu", "split", "-m", "page", src.Path, dir}, raw...),
				Run: func(ctx context.Context) error {
					return wrap(api.SplitByPageNrFile(ctx, src.Path, dir, nrs, pdf.Conf("")))
				}}, nil
		default:
			span := 1
			if v["by"] == "every n" {
				n, err := atoi(v["n"], 1, max(1, src.Pages), "pages each")
				if err != nil {
					return nil, err
				}
				span = n
			}
			total := src.Pages
			if span > 1 {
				total = (src.Pages + span - 1) / span
			}
			return &Plan{Output: dir, MkDir: true, Total: total,
				Cmd: []string{"pdfcpu", "split", src.Path, dir, strconv.Itoa(span)},
				Run: func(ctx context.Context) error {
					return wrap(api.SplitFile(ctx, src.Path, dir, span, pdf.Conf("")))
				}}, nil
		}
	},
}

// ---- pages ------------------------------------------------------------------------

var pagesOp = &Op{
	Name: "pages", Desc: "keep, remove or reorder pages",
	Fields: []Field{
		{Key: "action", Label: "action", Kind: Choice, Options: []string{"keep", "remove", "reorder", "reverse"}, Default: "keep",
			Hint: "reorder takes a full order like 3,1,2,4-"},
		{Key: "pages", Label: "pages", Kind: Text, Default: "1", Hint: "1-3,7 · 10- · even · odd",
			Show: func(v Values) bool { return v["action"] != "reverse" }},
		OutputField,
	},
	Build: func(in []*pdf.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needUnlocked(src); err != nil {
			return nil, err
		}
		action := v["action"]
		out := outPath(v, src, map[string]string{"keep": "pages", "remove": "trimmed", "reorder": "reordered", "reverse": "reversed"}[action], "pdf")
		var sel []string
		var spec string
		if action == "reverse" {
			for p := src.Pages; p >= 1; p-- {
				sel = append(sel, strconv.Itoa(p))
			}
			spec = strings.Join(sel, ",")
			if src.Pages > 6 {
				spec = fmt.Sprintf("%d,%d,…,1", src.Pages, src.Pages-1)
			}
			action = "reorder"
		} else {
			var err error
			if sel, spec, err = pages(v, "pages"); err != nil {
				return nil, err
			}
			if sel == nil {
				return nil, fmt.Errorf("choose which pages, e.g. 1-3,7")
			}
		}
		p := &Plan{Output: out}
		switch action {
		case "keep":
			p.Cmd = []string{"pdfcpu", "trim", "-p", spec, src.Path, out}
			p.Run = func(ctx context.Context) error { return wrap(api.TrimFile(ctx, src.Path, out, sel, pdf.Conf(""))) }
		case "remove":
			p.Cmd = []string{"pdfcpu", "pages", "remove", "-p", spec, src.Path, out}
			p.Run = func(ctx context.Context) error { return wrap(api.RemovePagesFile(ctx, src.Path, out, sel, pdf.Conf(""))) }
		default:
			p.Cmd = []string{"pdfcpu", "collect", "-p", spec, src.Path, out}
			p.Run = func(ctx context.Context) error { return wrap(api.CollectFile(ctx, src.Path, out, sel, pdf.Conf(""))) }
		}
		return p, nil
	},
}

// ---- rotate -----------------------------------------------------------------------

var rotateOp = &Op{
	Name: "rotate", Desc: "turn pages 90° or 180°",
	Fields: []Field{
		{Key: "by", Label: "turn", Kind: Choice, Options: []string{"90° right", "90° left", "180°"}, Default: "90° right"},
		{Key: "pages", Label: "pages", Kind: Text, Default: "all", Hint: "all · 1-3,7 · even · odd"},
		OutputField,
	},
	Build: func(in []*pdf.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needUnlocked(src); err != nil {
			return nil, err
		}
		deg := map[string]int{"90° right": 90, "90° left": -90, "180°": 180}[v["by"]]
		if deg == 0 {
			return nil, fmt.Errorf("unknown rotation %q", v["by"])
		}
		sel, spec, err := pages(v, "pages")
		if err != nil {
			return nil, err
		}
		out := outPath(v, src, "rotated", "pdf")
		return &Plan{Output: out, Cmd: withPages2([]string{"pdfcpu", "rotate", src.Path, strconv.Itoa(deg), out}, spec),
			Run: func(ctx context.Context) error {
				return wrap(api.RotateFile(ctx, src.Path, out, deg, sel, pdf.Conf("")))
			}}, nil
	},
}

// ---- compress ---------------------------------------------------------------------

var compressOp = &Op{
	Name: "compress", Desc: "smaller files · lossless tidy or image downsampling",
	Fields: []Field{
		{Key: "level", Label: "level", Kind: Choice, Options: []string{"balanced", "lossless", "small", "print"}, Default: "balanced",
			Hint: "lossless tidies structure only · balanced/small/print resample images (needs ghostscript)"},
		OutputField,
	},
	Build: func(in []*pdf.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needUnlocked(src); err != nil {
			return nil, err
		}
		out := outPath(v, src, "small", "pdf")
		if v["level"] == "lossless" {
			return &Plan{Output: out, Cmd: []string{"pdfcpu", "optimize", src.Path, out},
				Run: func(ctx context.Context) error { return wrap(api.OptimizeFile(ctx, src.Path, out, pdf.Conf(""), nil)) }}, nil
		}
		if !pdf.Has("gs") {
			return nil, fmt.Errorf("%s compression needs ghostscript: brew install ghostscript (or pick lossless)", v["level"])
		}
		preset := map[string]string{"balanced": "/ebook", "small": "/screen", "print": "/printer"}[v["level"]]
		argv := []string{"gs", "-sDEVICE=pdfwrite", "-dCompatibilityLevel=1.5", "-dPDFSETTINGS=" + preset,
			"-dDetectDuplicateImages=true", "-dNOPAUSE", "-dQUIET", "-dBATCH", "-sOutputFile=" + out, src.Path}
		return &Plan{Output: out, Cmd: argv, Run: func(ctx context.Context) error {
			if err := pdf.Exec(ctx, argv); err != nil {
				return err
			}
			// ghostscript can make already-lean files bigger; keep the original bytes then.
			a, b := fileSize(src.Path), fileSize(out)
			if b >= a && a > 0 {
				return copyFile(src.Path, out)
			}
			return nil
		}}, nil
	},
}

// ---- lock / unlock ----------------------------------------------------------------

var lockOp = &Op{
	Name: "lock", Desc: "add a password (AES-256)",
	Fields: []Field{
		{Key: "password", Label: "password", Kind: Secret},
		OutputField,
	},
	Build: func(in []*pdf.Info, v Values) (*Plan, error) {
		src := in[0]
		if src.Encrypted {
			return nil, fmt.Errorf("%s is already locked", filepath.Base(src.Path))
		}
		pw := v["password"]
		if len(pw) < 1 {
			return nil, fmt.Errorf("type a password")
		}
		out := outPath(v, src, "locked", "pdf")
		return &Plan{Output: out, Cmd: []string{"pdfcpu", "encrypt", "-mode", "aes", "-key", "256", "-upw", masked, "-opw", masked, src.Path, out},
			Run: func(ctx context.Context) error {
				c := pdf.Conf("")
				c.UserPW, c.OwnerPW = pw, pw
				c.EncryptUsingAES, c.EncryptKeyLength = true, 256
				return wrap(api.EncryptFile(ctx, src.Path, out, c))
			}}, nil
	},
}

var unlockOp = &Op{
	Name: "unlock", Desc: "remove a password you know",
	Fields: []Field{
		{Key: "password", Label: "password", Kind: Secret},
		OutputField,
	},
	Build: func(in []*pdf.Info, v Values) (*Plan, error) {
		src := in[0]
		if !src.Encrypted {
			return nil, fmt.Errorf("%s isn't locked", filepath.Base(src.Path))
		}
		pw := v["password"]
		out := outPath(v, src, "unlocked", "pdf")
		return &Plan{Output: out, Cmd: []string{"pdfcpu", "decrypt", "-upw", masked, src.Path, out},
			Run: func(ctx context.Context) error {
				err := api.DecryptFile(ctx, src.Path, out, pdf.Conf(pw))
				if err != nil && strings.Contains(strings.ToLower(err.Error()), "password") {
					return fmt.Errorf("that password didn't open it")
				}
				return wrap(err)
			}}, nil
	},
}

// ---- watermark / number -----------------------------------------------------------

var watermarkOp = &Op{
	Name: "watermark", Desc: "a quiet DRAFT or CONFIDENTIAL across pages",
	Fields: []Field{
		{Key: "text", Label: "text", Kind: Text, Default: "DRAFT"},
		{Key: "strength", Label: "strength", Kind: Choice, Options: []string{"light", "medium", "strong"}, Default: "light"},
		{Key: "angle", Label: "angle", Kind: Choice, Options: []string{"diagonal", "flat"}, Default: "diagonal"},
		{Key: "pages", Label: "pages", Kind: Text, Default: "all"},
		OutputField,
	},
	Build: func(in []*pdf.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needUnlocked(src); err != nil {
			return nil, err
		}
		text := strings.TrimSpace(v["text"])
		if text == "" {
			return nil, fmt.Errorf("type the watermark text")
		}
		sel, spec, err := pages(v, "pages")
		if err != nil {
			return nil, err
		}
		op := map[string]string{"light": ".2", "medium": ".32", "strong": ".5"}[v["strength"]]
		rot := "45"
		if v["angle"] == "flat" {
			rot = "0"
		}
		desc := "font:Helvetica-Bold, scale:.55 rel, rot:" + rot + ", op:" + op + ", fillc:#7f7f7f"
		out := outPath(v, src, "watermarked", "pdf")
		return &Plan{Output: out, Cmd: withPages3([]string{"pdfcpu", "stamp", "add", "-mode", "text", "--", text, desc, src.Path, out}, spec),
			Run: func(ctx context.Context) error {
				return wrap(api.AddTextWatermarksFile(ctx, src.Path, out, sel, true, text, desc, pdf.Conf(""))) // on top: stays visible over scans
			}}, nil
	},
}

var numberOp = &Op{
	Name: "number", Desc: "page numbers in a corner or centred",
	Fields: []Field{
		{Key: "style", Label: "style", Kind: Choice, Options: []string{"1", "1 / 12", "page 1", "page 1 of 12"}, Default: "1"},
		{Key: "where", Label: "where", Kind: Choice, Options: []string{"bottom centre", "bottom right", "top right"}, Default: "bottom centre"},
		{Key: "pages", Label: "pages", Kind: Text, Default: "all", Hint: "e.g. 2- to skip a cover page"},
		OutputField,
	},
	Build: func(in []*pdf.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needUnlocked(src); err != nil {
			return nil, err
		}
		sel, spec, err := pages(v, "pages")
		if err != nil {
			return nil, err
		}
		text := map[string]string{"1": "%p", "1 / 12": "%p / %P", "page 1": "page %p", "page 1 of 12": "page %p of %P"}[v["style"]]
		pos := map[string]string{"bottom centre": "pos:bc, off:0 22", "bottom right": "pos:br, off:-36 22", "top right": "pos:tr, off:-36 -22"}[v["where"]]
		if text == "" || pos == "" {
			return nil, fmt.Errorf("unknown number style")
		}
		desc := "font:Helvetica, points:9, scale:1 abs, rot:0, fillc:#555555, " + pos
		out := outPath(v, src, "numbered", "pdf")
		return &Plan{Output: out, Cmd: withPages3([]string{"pdfcpu", "stamp", "add", "-mode", "text", "--", text, desc, src.Path, out}, spec),
			Run: func(ctx context.Context) error {
				return wrap(api.AddTextWatermarksFile(ctx, src.Path, out, sel, true, text, desc, pdf.Conf("")))
			}}, nil
	},
}

// ---- images in / out --------------------------------------------------------------

var imagesOp = &Op{
	Name: "images", Desc: "photos and scans → one PDF", Accept: Images, MinInputs: 1, Multi: true,
	Fields: []Field{
		{Key: "page", Label: "page size", Kind: Choice, Options: []string{"A4", "Letter", "fit image"}, Default: "A4"},
		OutputField,
	},
	Build: func(in []*pdf.Info, v Values) (*Plan, error) {
		files := make([]string, len(in))
		for i, f := range in {
			if !f.Image {
				return nil, fmt.Errorf("%s isn't an image", filepath.Base(f.Path))
			}
			files[i] = f.Path
		}
		out := outPath(v, in[0], "scan", "pdf")
		if len(in) > 1 && strings.TrimSpace(v["output"]) == "" {
			out = Unique(filepath.Join(filepath.Dir(in[0].Path), "images.pdf"))
		}
		desc := ""
		if v["page"] != "fit image" {
			desc = "form:" + v["page"] + ", pos:c, sc:.92 rel"
		}
		return &Plan{Output: out, Cmd: append([]string{"pdfcpu", "import", "--", desc, out}, files...),
			Run: func(ctx context.Context) error {
				imp := api.DefaultImportConfig()
				if desc != "" {
					var err error
					if imp, err = api.Import(desc, types.POINTS); err != nil {
						return wrap(err)
					}
				}
				os.Remove(out) // import appends to an existing file; start fresh
				return wrap(api.ImportImagesFile(ctx, files, out, imp, pdf.Conf("")))
			}}, nil
	},
}

var renderOp = &Op{
	Name: "render", Desc: "pages → PNG / JPG, or pull out embedded images",
	Fields: []Field{
		{Key: "what", Label: "make", Kind: Choice, Options: []string{"page images", "embedded images"}, Default: "page images",
			Hint: "embedded pulls out photos already inside the PDF, at full quality"},
		{Key: "format", Label: "format", Kind: Choice, Options: []string{"png", "jpg"}, Default: "png", Show: func(v Values) bool { return v["what"] == "page images" }},
		{Key: "dpi", Label: "sharpness", Kind: Choice, Options: []string{"150", "72", "300"}, Default: "150", Free: true,
			Hint: "dpi: 72 screen · 150 everyday · 300 print", Show: func(v Values) bool { return v["what"] == "page images" }},
		OutputField,
	},
	Build: func(in []*pdf.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needUnlocked(src); err != nil {
			return nil, err
		}
		if v["what"] == "embedded images" {
			dir := outDir(v, src, "images")
			return &Plan{Output: dir, MkDir: true, Cmd: []string{"pdfcpu", "extract", "-mode", "image", src.Path, dir},
				Run: func(ctx context.Context) error {
					return wrap(api.ExtractImagesFile(ctx, src.Path, dir, nil, pdf.Conf("")))
				}}, nil
		}
		if !pdf.Has("pdftoppm") {
			return nil, fmt.Errorf("rendering pages needs poppler: brew install poppler (or pick embedded images)")
		}
		dpi, err := atoi(v["dpi"], 30, 1200, "sharpness")
		if err != nil {
			return nil, err
		}
		dir := outDir(v, src, "pages")
		dev := "-png"
		if v["format"] == "jpg" {
			dev = "-jpeg"
		}
		argv := []string{"pdftoppm", "-r", strconv.Itoa(dpi), dev, src.Path, filepath.Join(dir, "page")}
		return &Plan{Output: dir, MkDir: true, Total: src.Pages, Cmd: argv,
			Run: func(ctx context.Context) error { return pdf.Exec(ctx, argv) }}, nil
	},
}

// ---- layout -----------------------------------------------------------------------

var layoutOp = &Op{
	Name: "layout", Desc: "2-up, 4-up or a fold-and-staple booklet",
	Fields: []Field{
		{Key: "as", Label: "layout", Kind: Choice, Options: []string{"2-up", "4-up", "booklet"}, Default: "2-up",
			Hint: "booklet orders pages so a double-sided print folds into a little book"},
		OutputField,
	},
	Build: func(in []*pdf.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needUnlocked(src); err != nil {
			return nil, err
		}
		out := outPath(v, src, strings.TrimSuffix(v["as"], "-up")+"up", "pdf")
		if v["as"] == "booklet" {
			out = outPath(v, src, "booklet", "pdf")
			return &Plan{Output: out, Cmd: []string{"pdfcpu", "booklet", "--", "", out, "2", src.Path},
				Run: func(ctx context.Context) error {
					c := pdf.Conf("")
					nup, err := api.PDFBookletConfig(2, "", c)
					if err != nil {
						return wrap(err)
					}
					return wrap(api.BookletFile(ctx, []string{src.Path}, out, nil, nup, c))
				}}, nil
		}
		n := 2
		if v["as"] == "4-up" {
			n = 4
		}
		return &Plan{Output: out, Cmd: []string{"pdfcpu", "nup", out, strconv.Itoa(n), src.Path},
			Run: func(ctx context.Context) error {
				c := pdf.Conf("")
				nup, err := api.PDFNUpConfig(n, "", c)
				if err != nil {
					return wrap(err)
				}
				return wrap(api.NUpFile(ctx, []string{src.Path}, out, nil, nup, c))
			}}, nil
	},
}

// ---- info -------------------------------------------------------------------------

var infoOp = &Op{Name: "info", Desc: "pages, paper size, metadata", Inspect: true}

// ---- file helpers -----------------------------------------------------------------

func fileSize(p string) int64 {
	if st, err := os.Stat(p); err == nil {
		return st.Size()
	}
	return 0
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

func withPages2(argv []string, spec string) []string { return withPages(argv, 2, spec) }
func withPages3(argv []string, spec string) []string { return withPages(argv, 3, spec) }
