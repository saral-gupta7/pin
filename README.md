<div align="center">

# ● pin

**PDF chores, pinned down.**

A calm terminal UI for everyday PDF jobs: merge, split, reorder, compress,
lock, number and more. One small binary with the PDF engine built in, so
there's nothing else to install.

[Website](https://pin.srlgpta.xyz) · [Install](#install) · [Operations](#operations) · [Scripting](#scripting)

</div>

```
  ● pin                                             pdfcpu v0.16.4 ✓

  ▍ thesis.pdf  84 pages · A4 portrait · 6.2 MB

  what are we doing today?

  ▸ merge       join PDFs into one, in the order you pick
    split       break into single pages, chunks, or at page numbers
    pages       keep, remove or reorder pages
    …
```

## Install

```sh
# Script: macOS / Linux, latest release into ~/.local/bin
curl -fsSL https://pin.srlgpta.xyz/install.sh | sh

# Go (1.26+)
go install github.com/saral-gupta7/pin/cmd/pin@latest

# Or grab an archive for macOS, Linux or Windows:
# https://github.com/saral-gupta7/pin/releases
```

Everything works out of the box. Two optional helpers unlock a little more:
`brew install ghostscript` for stronger compression, and `brew install poppler`
to render pages as images. `pin doctor` shows what's available.

## Usage

```sh
pin                 # open the UI in the current folder
pin report.pdf      # open the UI with a file ready to go
pin merge           # jump straight to an operation
```

Pick an operation, pick a file (or mark several with `space`), adjust a few
options and press `enter`. The equivalent `pdfcpu` / `gs` command is shown as
you go. When it's done: `o` opens the result, `n` feeds it into another
operation, `c` copies the command.

Outputs land next to the input with a descriptive suffix (`report-merged.pdf`,
`report-numbered.pdf`) and pin never overwrites a file unless you ask it to.

## Operations

| | |
|---|---|
| `merge` | join PDFs, in the order you mark them |
| `split` | every page, every n pages, or at given page numbers |
| `pages` | keep, remove, reorder (`3,1,2,4-`) or reverse pages |
| `rotate` | 90° either way or 180°, on all or some pages |
| `compress` | lossless tidy (built in), or balanced / small / print image downsampling (ghostscript) |
| `lock` | add a password, AES-256 |
| `unlock` | remove a password you know |
| `watermark` | a quiet DRAFT or CONFIDENTIAL across pages |
| `number` | page numbers: `1`, `1 / 12`, `page 1 of 12`, in a corner or centred |
| `images` | photos and scans → one PDF, on A4, Letter or at image size |
| `render` | pages → PNG/JPG (poppler), or pull out embedded images |
| `layout` | 2-up, 4-up, or a fold-and-staple booklet |
| `info` | pages, paper size, metadata, encryption |

Page selections accept `1-3,7`, `10-` (to the end), `even`, `odd` and `all`.

## Scripting

Every operation is also a plain subcommand. Options are flags, defaults are sensible.

```sh
pin merge intro.pdf body.pdf appendix.pdf -o book.pdf
pin pages scan.pdf --action remove --pages even
pin number thesis.pdf --style "page 1 of 12" --pages 2-
pin compress *.pdf --level small          # runs once per file
pin lock contract.pdf                      # prompts for the password
pin images IMG_*.jpg --page A4 -o receipts.pdf
pin rotate deck.pdf --by "90° left" -n     # just print the command
```

Passwords can come from `--password`, the `PIN_PASSWORD` environment variable,
or a hidden prompt. Run `pin <operation> --help` for every flag.

Built on [pdfcpu](https://github.com/pdfcpu/pdfcpu) and [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## License

MIT
