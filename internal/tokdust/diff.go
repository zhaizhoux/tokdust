package tokdust

import (
	"bytes"
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

// DiffOptions configures git diff token analysis.
type DiffOptions struct {
	Root     string
	Staged   bool
	Base     string
	ModelID  string
	MaxDelta int
}

// AnalyzeGitDiff runs git diff and computes per-file and total token deltas.
func AnalyzeGitDiff(opts DiffOptions) (*DiffReport, error) {
	root := opts.Root
	if root == "" {
		root = "."
	}
	model, _ := LookupModel(opts.ModelID)

	args := []string{"diff", "--unified=0", "--no-color"}
	target := "working tree"
	switch {
	case opts.Staged:
		args = append(args, "--cached")
		target = "staged"
	case opts.Base != "":
		args = append(args, opts.Base+"...HEAD")
		target = opts.Base + "...HEAD"
	}

	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git %s failed: %s", strings.Join(args, " "), msg)
	}

	return ParseUnifiedDiff(stdout.Bytes(), target, model, opts.MaxDelta), nil
}

// ParseUnifiedDiff parses unified git diff text into a DiffReport.
func ParseUnifiedDiff(diffBytes []byte, target string, model ModelSpec, maxDelta int) *DiffReport {
	if model.ContextWindow == 0 {
		model = DefaultModels[0]
	}

	type fileAcc struct {
		path         string
		addedBuf     bytes.Buffer
		removedBuf   bytes.Buffer
		addedLines   int
		removedLines int
	}

	var accs []*fileAcc
	var cur *fileAcc

	lines := bytes.Split(diffBytes, []byte("\n"))
	for _, rawLine := range lines {
		line := string(rawLine)
		if strings.HasPrefix(line, "diff --git ") {
			p := parseDiffHeaderPath(line)
			cur = &fileAcc{path: p}
			accs = append(accs, cur)
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(line, "+++ b/") {
			cur.path = strings.TrimPrefix(line, "+++ b/")
			continue
		}
		if strings.HasPrefix(line, "+++ ") || strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "@@ ") {
			continue
		}
		if strings.HasPrefix(line, "+") {
			cur.addedBuf.WriteString(line[1:])
			cur.addedBuf.WriteByte('\n')
			cur.addedLines++
		} else if strings.HasPrefix(line, "-") {
			cur.removedBuf.WriteString(line[1:])
			cur.removedBuf.WriteByte('\n')
			cur.removedLines++
		}
	}

	report := &DiffReport{
		Target:   target,
		Model:    model,
		MaxDelta: maxDelta,
	}

	for _, a := range accs {
		if a.path == "" {
			continue
		}
		added := EstimateTokens(a.addedBuf.Bytes())
		removed := EstimateTokens(a.removedBuf.Bytes())
		net := added - removed

		fs := DiffFileStat{
			Path:          a.path,
			AddedTokens:   added,
			RemovedTokens: removed,
			NetTokens:     net,
			AddedLines:    a.addedLines,
			RemovedLines:  a.removedLines,
		}

		// Classify added content for token dust (catches newly added lockfiles, bundles, fixtures).
		if added > 0 {
			addedData := a.addedBuf.Bytes()
			lnCount, maxLen := lineMetrics(addedData)
			probe := FileStat{
				Path:       a.path,
				Bytes:      int64(len(addedData)),
				Lines:      lnCount,
				MaxLineLen: maxLen,
				Tokens:     added,
			}
			ruleID, reason, _ := classifyDust(a.path, addedData, probe, defaultMaxFileTokens)
			if ruleID != "" {
				rule := Rules[ruleID]
				fs.DustRuleID = rule.ID
				fs.DustCategory = rule.Name
				fs.DustSeverity = rule.Severity
				fs.DustReason = reason
				report.DustFiles++
				report.DustAdded += added
			}
		}

		report.Files = append(report.Files, fs)
		report.AddedTokens += added
		report.RemovedTokens += removed
		report.NetTokens += net
	}

	sort.Slice(report.Files, func(i, j int) bool {
		if report.Files[i].AddedTokens != report.Files[j].AddedTokens {
			return report.Files[i].AddedTokens > report.Files[j].AddedTokens
		}
		return report.Files[i].Path < report.Files[j].Path
	})

	report.FilesChanged = len(report.Files)
	report.WindowDeltaPct = float64(report.NetTokens) * 100 / float64(model.ContextWindow)
	report.BudgetExceeded = maxDelta > 0 && report.NetTokens > maxDelta
	return report
}

func parseDiffHeaderPath(line string) string {
	// Format: diff --git a/foo/bar b/foo/bar
	parts := strings.Split(line, " b/")
	if len(parts) >= 2 {
		return strings.TrimSpace(parts[len(parts)-1])
	}
	return ""
}
