package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"

	"gardener/internal/analyze"
	"gardener/internal/report"
)

func main() {
	jsonOut := flag.Bool("json", false, "emit machine-readable JSON instead of the Markdown report")
	staleMonths := flag.Int("stale-months", 6, "notes not modified for this many months are stale")
	top := flag.Int("top", 20, "maximum stubs and stale notes to list (0 lists all)")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [flags] [vault-path]\n\n", os.Args[0])
		fmt.Fprintln(flag.CommandLine.Output(), "Report the health of an Obsidian-style Markdown vault:")
		fmt.Fprintln(flag.CommandLine.Output(), "orphans, dead links, stubs, stale notes, and singleton tags.")
		fmt.Fprintln(flag.CommandLine.Output(), "The path may be absolute or relative; the default is the current directory.")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}
	if *staleMonths < 0 {
		fmt.Fprintf(os.Stderr, "gardener: --stale-months must not be negative\n")
		os.Exit(2)
	}
	root := "."
	if flag.NArg() == 1 {
		root = flag.Arg(0)
	}

	result, err := analyze.Run(root, analyze.Options{
		StaleMonths: *staleMonths,
		Top:         *top,
		Now:         time.Now(),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "gardener: %v\n", err)
		os.Exit(1)
	}

	if *jsonOut {
		data, err := report.JSON(result)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gardener: %v\n", err)
			os.Exit(1)
		}
		if _, err := os.Stdout.Write(data); err != nil {
			fmt.Fprintf(os.Stderr, "gardener: %v\n", err)
			os.Exit(1)
		}
		return
	}

	isTerminal := term.IsTerminal(os.Stdout.Fd())
	width := 80
	dark := false
	if isTerminal {
		if terminalWidth, _, err := term.GetSize(os.Stdout.Fd()); err == nil && terminalWidth > 0 {
			width = terminalWidth
		}
		dark = lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
	}

	if err := report.Render(report.Markdown(result), os.Stdout, report.RenderOptions{
		TTY:   isTerminal,
		Width: width,
		Dark:  dark,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "gardener: %v\n", err)
		os.Exit(1)
	}
}
