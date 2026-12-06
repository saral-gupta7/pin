// Package cli wires pin's commands together.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/saral-gupta7/pin/internal/ops"
	"github.com/saral-gupta7/pin/internal/pdf"
	"github.com/saral-gupta7/pin/internal/tui"
)

var (
	accent = lipgloss.NewStyle().Foreground(lipgloss.Color("#F2766B"))
	faint  = lipgloss.NewStyle().Foreground(lipgloss.Color("#5B5851"))
	bold   = lipgloss.NewStyle().Bold(true)
	okS    = lipgloss.NewStyle().Foreground(lipgloss.Color("#9BD88A"))
	errS   = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF7A6B"))
)

// NewRoot builds the command tree.
func NewRoot(version string) *cobra.Command {
	root := &cobra.Command{
		Use:   "pin [files…]",
		Short: "PDF chores, pinned down.",
		Long: "pin is a calm terminal UI for everyday PDF jobs: merge, split, reorder,\n" +
			"compress, lock, number and more. One binary, nothing else to install.\n" +
			"Run it bare for the interactive UI, or use a subcommand to script it.",
		Example: "  pin                               # open the UI\n" +
			"  pin report.pdf                    # open the UI with a file ready\n" +
			"  pin merge a.pdf b.pdf c.pdf -o all.pdf\n" +
			"  pin pages thesis.pdf --action keep --pages 1-3,10-\n" +
			"  pin images scan-*.jpg --page A4",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return tui.Run(cmd.Context(), tui.Options{Files: args, Version: version})
		},
	}
	root.AddGroup(&cobra.Group{ID: "ops", Title: "Operations"}, &cobra.Group{ID: "misc", Title: "More"})
	for _, op := range ops.All {
		root.AddCommand(opCommand(op))
	}
	root.AddCommand(doctorCmd())
	return root
}

func interactive() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

func opCommand(op *ops.Op) *cobra.Command {
	use := op.Name + " <file.pdf>"
	switch {
	case op.Accept == ops.Images:
		use = op.Name + " <image> [image…]"
	case op.MinInputs > 1:
		use = op.Name + " <file.pdf> <file.pdf> [file.pdf…]"
	}
	var dry, force bool
	vals := map[string]*string{}
	cmd := &cobra.Command{
		Use:     use,
		Short:   op.Desc,
		GroupID: "ops",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				if !interactive() {
					return fmt.Errorf("give %s a file", op.Name)
				}
				return tui.Run(cmd.Context(), tui.Options{Op: op.Name})
			}
			if len(args) < max(1, op.MinInputs) {
				return fmt.Errorf("%s needs at least %d files", op.Name, op.MinInputs)
			}
			if !op.Multi && len(args) > 1 {
				for _, a := range args { // same op on each file
					if err := runOp(cmd.Context(), op, []string{a}, vals, dry, force); err != nil {
						return fmt.Errorf("%s: %w", a, err)
					}
				}
				return nil
			}
			return runOp(cmd.Context(), op, args, vals, dry, force)
		},
	}
	if op.Inspect {
		cmd.Short = "show pages, paper size and metadata"
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.New("give info a file")
			}
			for i, a := range args {
				info, err := pdf.Probe(cmd.Context(), a)
				if err != nil {
					return err
				}
				if i > 0 {
					fmt.Println()
				}
				printInfo(info)
			}
			return nil
		}
		return cmd
	}
	for _, f := range op.Fields {
		v := new(string)
		vals[f.Key] = v
		usage := f.Label
		if len(f.Options) > 0 {
			usage += " (" + strings.Join(f.Options, " | ") + ")"
		}
		if f.Hint != "" {
			usage += ": " + f.Hint
		}
		switch {
		case f.Key == "output":
			cmd.Flags().StringVarP(v, "output", "o", "", "output path (default: next to the input, never overwrites)")
		case f.Kind == ops.Secret:
			cmd.Flags().StringVar(v, f.Key, "", "password (or set PIN_PASSWORD; prompted if missing)")
		default:
			cmd.Flags().StringVar(v, f.Key, f.Default, usage)
		}
	}
	cmd.Flags().BoolVarP(&dry, "dry-run", "n", false, "print the equivalent command instead of running it")
	cmd.Flags().BoolVarP(&force, "yes", "y", false, "overwrite the output if it exists")
	return cmd
}

func runOp(ctx context.Context, op *ops.Op, files []string, flags map[string]*string, dry, force bool) error {
	var inputs []*pdf.Info
	for _, f := range files {
		info, err := pdf.Probe(ctx, f)
		if err != nil {
			return err
		}
		inputs = append(inputs, info)
	}
	v := ops.Values{}
	for k, p := range flags {
		v[k] = *p
	}
	for _, f := range op.Fields {
		if f.Kind == ops.Choice && !f.Free && f.Visible(v) && !contains(f.Options, v[f.Key]) {
			return fmt.Errorf("--%s must be one of: %s", f.Key, strings.Join(f.Options, ", "))
		}
		if f.Kind == ops.Secret && v[f.Key] == "" {
			pw, err := password()
			if err != nil {
				return err
			}
			v[f.Key] = pw
		}
	}
	plan, err := op.Build(inputs, v)
	if err != nil {
		return err
	}
	if dry {
		fmt.Println(pdf.Command(plan.Cmd))
		return nil
	}
	if _, err := os.Stat(plan.Output); err == nil && !force && v["output"] != "" && !plan.MkDir {
		return fmt.Errorf("%s already exists (use -y to overwrite)", plan.Output)
	}
	if plan.MkDir {
		if err := os.MkdirAll(plan.Output, 0o755); err != nil {
			return err
		}
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	start := time.Now()
	tty := term.IsTerminal(os.Stderr.Fd())
	if tty {
		fmt.Fprint(os.Stderr, accent.Render("● ")+op.Name+" "+faint.Render(filepath.Base(files[0])+"…"))
	}
	err = plan.Run(ctx)
	if tty {
		fmt.Fprint(os.Stderr, "\r\033[K")
	}
	if err != nil {
		if !plan.MkDir {
			os.Remove(plan.Output)
		}
		if errors.Is(err, context.Canceled) {
			return errors.New("canceled")
		}
		return err
	}
	var in int64
	for _, i := range inputs {
		in += i.Size
	}
	detail := ""
	if st, err := os.Stat(plan.Output); err == nil {
		if st.IsDir() {
			des, _ := os.ReadDir(plan.Output)
			detail = faint.Render(fmt.Sprintf("  %d files", len(des)))
		} else {
			detail = faint.Render("  "+pdf.HumanSize(in)+" → ") + bold.Render(pdf.HumanSize(st.Size()))
		}
	}
	fmt.Fprintln(os.Stderr, okS.Render("✓ ")+bold.Render(plan.Output)+detail+faint.Render("  "+time.Since(start).Round(time.Millisecond).String()))
	return nil
}

// password reads PIN_PASSWORD or prompts without echo.
func password() (string, error) {
	if pw := os.Getenv("PIN_PASSWORD"); pw != "" {
		return pw, nil
	}
	if !term.IsTerminal(os.Stdin.Fd()) {
		return "", errors.New("give a password with --password or PIN_PASSWORD")
	}
	fmt.Fprint(os.Stderr, "password: ")
	b, err := term.ReadPassword(os.Stdin.Fd())
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func contains(xs []string, x string) bool {
	for _, s := range xs {
		if s == x {
			return true
		}
	}
	return false
}

func printInfo(info *pdf.Info) {
	for i, s := range info.Describe() {
		if i > 0 {
			fmt.Println()
		}
		fmt.Println(accent.Render(s.Title))
		for _, r := range s.Rows {
			fmt.Println("  " + faint.Render(fmt.Sprintf("%-12s", r[0])) + r[1])
		}
	}
}

func doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "doctor",
		Short:   "check the optional helpers pin can use",
		GroupID: "misc",
		RunE: func(cmd *cobra.Command, args []string) error {
			check := func(ok bool, name, note string) {
				mark := okS.Render("✓")
				if !ok {
					mark = errS.Render("·")
				}
				fmt.Printf("  %s %-14s %s\n", mark, name, faint.Render(note))
			}
			fmt.Println(accent.Render("●") + bold.Render(" pin doctor") + "\n")
			check(true, "pdfcpu", pdf.Engine()+" · built in: everything except the two below")
			check(pdf.Has("gs"), "ghostscript", "compress balanced/small/print · brew install ghostscript")
			check(pdf.Has("pdftoppm"), "poppler", "render pages to images · brew install poppler")
			return nil
		},
	}
}
