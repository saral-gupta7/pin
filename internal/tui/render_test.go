package tui

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/saral-gupta7/pin/internal/ops"
	"github.com/saral-gupta7/pin/internal/pdf"
)

func press(m *Model, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight}
		default:
			msg = tea.KeyPressMsg{Code: rune(k[0]), Text: k}
		}
		m.Update(msg)
	}
}

// TestScreens walks the main flow headlessly. Set PIN_SHOTS=dir to dump each screen.
func TestScreens(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	// build a small 3-page PDF from a generated image so the test needs nothing external
	img := filepath.Join(dir, "page.png")
	if err := os.WriteFile(img, tinyPNGBytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := ops.Find("images").Build([]*pdf.Info{{Path: img, Image: true}, {Path: img, Image: true}, {Path: img, Image: true}}, ops.Values{"page": "A4", "output": "report.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	if err := plan.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	out := os.Getenv("PIN_SHOTS")
	shot := func(m *Model, name string) {
		v := m.View().Content
		if v == "" {
			t.Fatalf("%s: empty view", name)
		}
		if out != "" {
			os.WriteFile(filepath.Join(out, name+".ans"), []byte(v), 0o644)
		}
	}
	m := New(context.Background(), Options{Files: []string{"report.pdf"}})
	m.Update(tea.WindowSizeMsg{Width: 92, Height: 26})
	shot(m, "home")
	press(m, "down", "down", "enter") // pages
	if m.scr != sForm || m.op.Name != "pages" {
		t.Fatalf("expected pages form, got screen %d", m.scr)
	}
	press(m, "right") // keep → remove
	m.form.texts["pages"].SetValue("2")
	press(m, "down")
	shot(m, "form")
	p, err := m.form.plan()
	if err != nil {
		t.Fatal(err)
	}
	m.run = newRun(context.Background(), p, m.inputs)
	m.scr = sRun
	shot(m, "run")
	m.Update((<-m.run.ch).(finishedMsg))
	if m.run.err != nil {
		t.Fatal(m.run.err)
	}
	if m.run.result == nil || m.run.result.Pages != 2 {
		t.Fatalf("expected 2 pages after removing one, got %+v", m.run.result)
	}
	shot(m, "done")
	m.choose(ops.Find("info"))
	shot(m, "info")
}

func tinyPNGBytes() []byte {
	img := image.NewGray(image.Rect(0, 0, 40, 56))
	for i := range img.Pix {
		img.Pix[i] = 0xE8
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
