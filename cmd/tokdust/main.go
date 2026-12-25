package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zhaizhoux/tokdust/internal/tokdust"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return runScan(args, false, stdout, stderr)
	}

	switch args[0] {
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "tokdust v%s\n", tokdust.Version)
		return 0
	case "models":
		printModels(stdout)
		return 0
	case "scan":
		return runScan(args[1:], false, stdout, stderr)
	case "check":
		return runScan(args[1:], true, stdout, stderr)
	case "diff":
		return runDiff(args[1:], stdout, stderr)
	case "ignore":
		return runIgnore(args[1:], stdout, stderr)
	default:
		// Allow `tokdust .` or `tokdust --demo` directly without typing `scan`.
		return runScan(args, false, stdout, stderr)
	}
}

func runScan(args []string, checkMode bool, stdout, stderr io.Writer) int {
	cmdName := "scan"
	if checkMode {
		cmdName = "check"
	}
	fs := flag.NewFlagSet(cmdName, flag.ContinueOnError)
	fs.SetOutput(stderr)

	modelID := fs.String("model", "claude-sonnet", "Target model preset (claude-sonnet, claude-opus, gpt-5, gemini-pro, deepseek)")
	budgetRaw := fs.String("budget", "", "Maximum total token budget (e.g. 120k, 1m)")
	maxFileRaw := fs.String("max-file-tokens", "8k", "Per-file token threshold for DUST008 (e.g. 8k, 16k)")
	topN := fs.Int("top", 15, "Number of top directories/files to display")
	format := fs.String("format", "text", "Output format: text, json, markdown, sarif")
	htmlOut := fs.String("html", "", "Write interactive offline HTML dashboard to file")
	noAIIgnore := fs.Bool("no-ai-ignore", false, "Do not apply .cursorignore/.claudeignore/.aiignore when scanning")
	failOnDust := fs.Bool("fail-on-dust", false, "Exit non-zero if any token dust finding is detected")
	demo := fs.Bool("demo", false, "Run on built-in realistic multi-language demo repository")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if _, ok := tokdust.LookupModel(*modelID); !ok {
		fmt.Fprintf(stderr, "error: unknown model %q (run `tokdust models` to list presets)\n", *modelID)
		return 2
	}

	budget, err := tokdust.ParseTokenBudget(*budgetRaw)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	maxFile, err := tokdust.ParseTokenBudget(*maxFileRaw)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	root := "."
	if fs.NArg() > 0 {
		root = fs.Arg(0)
	}

	report, err := tokdust.Scan(tokdust.ScanOptions{
		Root:            root,
		ModelID:         *modelID,
		MaxFileTokens:   maxFile,
		BudgetTokens:    budget,
		TopN:            *topN,
		RespectAIIgnore: !*noAIIgnore,
		Demo:            *demo,
	})
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	if *htmlOut != "" {
		htmlDoc, err := tokdust.RenderHTML(report)
		if err != nil {
			fmt.Fprintf(stderr, "error rendering html: %v\n", err)
			return 2
		}
		if err := os.WriteFile(*htmlOut, []byte(htmlDoc), 0o644); err != nil {
			fmt.Fprintf(stderr, "error writing html report: %v\n", err)
			return 2
		}
	}

	switch strings.ToLower(*format) {
	case "text":
		fmt.Fprint(stdout, tokdust.RenderText(report))
	case "json":
		out, err := tokdust.RenderJSON(report)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		fmt.Fprint(stdout, out)
	case "markdown", "md":
		fmt.Fprint(stdout, tokdust.RenderMarkdown(report))
	case "sarif":
		out, err := tokdust.RenderSARIF(report)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		fmt.Fprint(stdout, out)
	default:
		fmt.Fprintf(stderr, "error: unsupported format %q (use text, json, markdown, sarif)\n", *format)
		return 2
	}

	if report.BudgetExceeded {
		return 1
	}
	if (*failOnDust || (checkMode && budget == 0)) && len(report.Findings) > 0 {
		// In `check` mode without an explicit --budget, fail on error-severity dust findings.
		if *failOnDust {
			return 1
		}
		for _, f := range report.Findings {
			if f.Severity == tokdust.SeverityError {
				return 1
			}
		}
	}
	return 0
}

func runDiff(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	fs.SetOutput(stderr)

	staged := fs.Bool("staged", false, "Inspect staged git changes (--cached)")
	base := fs.String("base", "", "Compare against base git ref (e.g. main)")
	modelID := fs.String("model", "claude-sonnet", "Target model preset")
	maxDeltaRaw := fs.String("max-delta", "", "Fail if net added tokens exceed this threshold (e.g. 5k)")
	format := fs.String("format", "text", "Output format: text, json")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	if _, ok := tokdust.LookupModel(*modelID); !ok {
		fmt.Fprintf(stderr, "error: unknown model %q\n", *modelID)
		return 2
	}
	maxDelta, err := tokdust.ParseTokenBudget(*maxDeltaRaw)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	root := "."
	if fs.NArg() > 0 {
		root = fs.Arg(0)
	}

	diffReport, err := tokdust.AnalyzeGitDiff(tokdust.DiffOptions{
		Root:     root,
		Staged:   *staged,
		Base:     *base,
		ModelID:  *modelID,
		MaxDelta: maxDelta,
	})
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	switch strings.ToLower(*format) {
	case "text":
		fmt.Fprint(stdout, tokdust.RenderDiffText(diffReport))
	case "json":
		out, err := tokdust.RenderDiffJSON(diffReport)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
		fmt.Fprint(stdout, out)
	default:
		fmt.Fprintf(stderr, "error: unsupported format %q (use text, json)\n", *format)
		return 2
	}

	if diffReport.BudgetExceeded {
		return 1
	}
	return 0
}

func runIgnore(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("ignore", flag.ContinueOnError)
	fs.SetOutput(stderr)

	target := fs.String("target", "aiignore", "Target file format: aiignore, cursor, claude, copilot, repomix")
	writeFile := fs.Bool("write", false, "Write generated rules to the target ignore file")
	demo := fs.Bool("demo", false, "Generate ignore rules for built-in demo repository")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	targetMap := map[string]string{
		"aiignore": ".aiignore",
		"cursor":   ".cursorignore",
		"claude":   ".claudeignore",
		"copilot":  ".copilotignore",
		"repomix":  ".repomixignore",
	}
	fileName, ok := targetMap[strings.ToLower(*target)]
	if !ok {
		fmt.Fprintf(stderr, "error: unknown target %q (use aiignore, cursor, claude, copilot, repomix)\n", *target)
		return 2
	}

	root := "."
	if fs.NArg() > 0 {
		root = fs.Arg(0)
	}

	report, err := tokdust.Scan(tokdust.ScanOptions{
		Root:            root,
		RespectAIIgnore: true,
		Demo:            *demo,
	})
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	content := tokdust.RenderIgnoreFile(report, fileName)
	if *writeFile {
		if *demo {
			fmt.Fprintln(stderr, "error: cannot combine --write with --demo")
			return 2
		}
		outPath := filepath.Join(root, fileName)
		if err := os.WriteFile(outPath, []byte(content), 0o644); err != nil {
			fmt.Fprintf(stderr, "error writing %s: %v\n", outPath, err)
			return 2
		}
		fmt.Fprintf(stdout, "Wrote %s (%d rules, saves ~%s tokens)\n", outPath, len(report.Suggestions), tokdust.FormatTokens(report.DustTokens))
		return 0
	}

	fmt.Fprint(stdout, content)
	return 0
}

func printModels(w io.Writer) {
	fmt.Fprintln(w, "Built-in model presets:")
	for _, m := range tokdust.DefaultModels {
		fmt.Fprintf(w, "  %-14s  %-15s  %7s ctx  $%.2f / 1M input tokens\n",
			m.ID, m.Name, tokdust.FormatTokens(m.ContextWindow), m.InputPerMillion)
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `tokdust v%s — dust/ncdu for LLM context tokens

Usage:
  tokdust [scan] [flags] [path]     Profile token hotspots & detect context dust
  tokdust check  [flags] [path]     Enforce CI context budget or dust gates
  tokdust diff   [flags] [path]     Measure git diff / PR token delta
  tokdust ignore [flags] [path]     Generate .cursorignore / .claudeignore / .aiignore
  tokdust models                    List built-in LLM context window & cost presets
  tokdust version                   Print version

Quick examples:
  tokdust --demo
  tokdust . --model claude-sonnet --html tokdust-report.html
  tokdust check . --budget 150k --format sarif
  tokdust diff --staged --max-delta 5k
  tokdust ignore --target cursor --write
`, tokdust.Version)
}
