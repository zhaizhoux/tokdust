package tokdust

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strings"
)

// RenderText formats a dust-style terminal tree + bloat breakdown for a Report.
func RenderText(r *Report) string {
	var b strings.Builder

	fmt.Fprintf(&b, "tokdust v%s  %s\n", Version, r.Root)
	fmt.Fprintf(&b, "Model: %s (%s ctx) | Files: %d text", r.Model.Name, FormatTokens(r.Model.ContextWindow), r.TotalFiles)
	if r.SkippedBinaries > 0 {
		fmt.Fprintf(&b, ", %d binary skipped", r.SkippedBinaries)
	}
	if r.IgnoredFiles > 0 {
		fmt.Fprintf(&b, ", %d ignored", r.IgnoredFiles)
	}
	b.WriteByte('\n')

	if len(r.ActiveIgnoreFiles) > 0 {
		fmt.Fprintf(&b, "Active ignores: %s\n", strings.Join(r.ActiveIgnoreFiles, ", "))
	}

	selectedEst := findModelEstimate(r.ModelEstimates, r.Model.ID)
	fmt.Fprintf(&b, "\nTotal tokens: %s (%.1f%% of %s, est. $%.3f/pass)\n",
		FormatTokens(r.TotalTokens), selectedEst.WindowPercent, r.Model.Name, selectedEst.InputCostUSD)
	if r.DustTokens > 0 {
		fmt.Fprintf(&b, "Token dust:   %s across %d file(s) (%.1f%% reclaimable -> %s clean, %.1f%% ctx, $%.3f/pass)\n",
			FormatTokens(r.DustTokens), r.DustFiles, r.ReclaimablePct,
			FormatTokens(r.CleanTokens), selectedEst.CleanWindowPct, selectedEst.CleanCostUSD)
	} else {
		b.WriteString("Token dust:   0 (clean repository!)\n")
	}

	if r.BudgetTokens > 0 {
		status := "PASS"
		if r.BudgetExceeded {
			status = "EXCEEDED"
		}
		fmt.Fprintf(&b, "Budget gate:  %s / %s [%s]\n", FormatTokens(r.TotalTokens), FormatTokens(r.BudgetTokens), status)
	}

	// Top directories (dust-style horizontal bar chart)
	if len(r.TopDirs) > 0 {
		b.WriteString("\nTop directories by tokens:\n")
		maxDirs := min(10, len(r.TopDirs))
		for _, d := range r.TopDirs[:maxDirs] {
			bar := renderBar(d.PercentTotal, 20)
			dustNote := ""
			if d.DustTokens > 0 {
				dustNote = fmt.Sprintf("  (dust: %s)", FormatTokens(d.DustTokens))
			}
			fmt.Fprintf(&b, "  %7s  %5.1f%%  %s  %-28s  %d files%s\n",
				FormatTokens(d.Tokens), d.PercentTotal, bar, d.Path, d.Files, dustNote)
		}
	}

	// Top files
	if len(r.TopFiles) > 0 {
		b.WriteString("\nTop files by tokens:\n")
		for _, f := range r.TopFiles {
			bar := renderBar(f.PercentTotal, 16)
			tag := ""
			if f.IsDust() {
				tag = fmt.Sprintf("  [%s %s]", f.DustRuleID, f.DustCategory)
			}
			fmt.Fprintf(&b, "  %7s  %5.1f%%  %s  %s%s\n",
				FormatTokens(f.Tokens), f.PercentTotal, bar, f.Path, tag)
		}
	}

	// Dust category breakdown
	if len(r.DustCategories) > 0 {
		b.WriteString("\nToken dust breakdown:\n")
		for _, c := range r.DustCategories {
			fmt.Fprintf(&b, "  %-7s  %-29s  %7s (%5.1f%%)  %d file(s)\n",
				c.RuleID, c.Name, FormatTokens(c.Tokens), c.PercentTotal, c.Files)
		}
	}

	// Model window comparison
	if len(r.ModelEstimates) > 0 {
		b.WriteString("\nModel window fit (total -> after ignoring dust):\n")
		for _, m := range r.ModelEstimates {
			fitTag := "FITS"
			if !m.FitsWindow && m.CleanFitsWindow {
				fitTag = "OVER -> FITS"
			} else if !m.FitsWindow {
				fitTag = "OVER"
			}
			fmt.Fprintf(&b, "  %-14s  %5.1f%% -> %5.1f%%  ($%.3f -> $%.3f/pass)  [%s]\n",
				m.ModelName, m.WindowPercent, m.CleanWindowPct, m.InputCostUSD, m.CleanCostUSD, fitTag)
		}
	}

	// Suggested ignore rules
	if len(r.Suggestions) > 0 {
		b.WriteString("\nSuggested AI ignore rules (run `tokdust ignore` to export):\n")
		limit := min(8, len(r.Suggestions))
		for _, s := range r.Suggestions[:limit] {
			fmt.Fprintf(&b, "  %-30s  saves %7s tokens (%s)\n", s.Pattern, FormatTokens(s.TokensSaved), s.RuleID)
		}
	}

	return b.String()
}

// RenderMarkdown formats a PR-ready Markdown report.
func RenderMarkdown(r *Report) string {
	var b strings.Builder
	est := findModelEstimate(r.ModelEstimates, r.Model.ID)

	fmt.Fprintf(&b, "## tokdust Context Audit (`%s`)\n\n", r.Root)
	fmt.Fprintf(&b, "| Metric | Value |\n| --- | --- |\n")
	fmt.Fprintf(&b, "| Total tokens | **%s** (%.1f%% of %s, ~$%.3f/pass) |\n",
		FormatTokens(r.TotalTokens), est.WindowPercent, r.Model.Name, est.InputCostUSD)
	fmt.Fprintf(&b, "| Token dust | **%s** across %d file(s) (**%.1f%% reclaimable**) |\n",
		FormatTokens(r.DustTokens), r.DustFiles, r.ReclaimablePct)
	fmt.Fprintf(&b, "| Clean tokens | **%s** (%.1f%% of %s, ~$%.3f/pass) |\n\n",
		FormatTokens(r.CleanTokens), est.CleanWindowPct, r.Model.Name, est.CleanCostUSD)

	if len(r.Findings) > 0 {
		b.WriteString("### Top Token Dust Findings\n\n")
		b.WriteString("| Rule | Severity | File | Tokens | Share | Suggested Ignore |\n| --- | --- | --- | ---: | ---: | --- |\n")
		limit := min(15, len(r.Findings))
		for _, f := range r.Findings[:limit] {
			pat := f.IgnorePattern
			if pat == "" {
				pat = "-"
			} else {
				pat = "`" + pat + "`"
			}
			fmt.Fprintf(&b, "| `%s` | %s | `%s` | %s | %.1f%% | %s |\n",
				f.RuleID, f.Severity, f.Path, FormatTokens(f.Tokens), f.PercentTotal, pat)
		}
		b.WriteByte('\n')
	}

	if len(r.Suggestions) > 0 {
		b.WriteString("### Recommended `.aiignore` / `.cursorignore` / `.claudeignore`\n\n```gitignore\n")
		b.WriteString(RenderIgnoreFile(r, "aiignore"))
		b.WriteString("```\n")
	}
	return b.String()
}

// RenderJSON encodes a Report as indented JSON.
func RenderJSON(r *Report) (string, error) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}

// RenderSARIF encodes token dust findings as SARIF 2.1.0 for GitHub Code Scanning.
func RenderSARIF(r *Report) (string, error) {
	type sarifMsg struct {
		Text string `json:"text"`
	}
	type sarifRule struct {
		ID               string   `json:"id"`
		Name             string   `json:"name"`
		ShortDescription sarifMsg `json:"shortDescription"`
		Help             sarifMsg `json:"help"`
	}
	type sarifArtifactLoc struct {
		URI string `json:"uri"`
	}
	type sarifPhysLoc struct {
		ArtifactLocation sarifArtifactLoc `json:"artifactLocation"`
	}
	type sarifLoc struct {
		PhysicalLocation sarifPhysLoc `json:"physicalLocation"`
	}
	type sarifResult struct {
		RuleID    string     `json:"ruleId"`
		Level     string     `json:"level"`
		Message   sarifMsg   `json:"message"`
		Locations []sarifLoc `json:"locations"`
	}
	type sarifDriver struct {
		Name           string      `json:"name"`
		Version        string      `json:"version"`
		InformationURI string      `json:"informationUri"`
		Rules          []sarifRule `json:"rules"`
	}
	type sarifTool struct {
		Driver sarifDriver `json:"driver"`
	}
	type sarifRun struct {
		Tool    sarifTool     `json:"tool"`
		Results []sarifResult `json:"results"`
	}
	type sarifDoc struct {
		Schema  string     `json:"$schema"`
		Version string     `json:"version"`
		Runs    []sarifRun `json:"runs"`
	}

	ruleIDs := make([]string, 0, len(Rules))
	for id := range Rules {
		ruleIDs = append(ruleIDs, id)
	}
	sort.Strings(ruleIDs)

	rules := make([]sarifRule, 0, len(ruleIDs))
	for _, id := range ruleIDs {
		rl := Rules[id]
		rules = append(rules, sarifRule{
			ID:               rl.ID,
			Name:             rl.Name,
			ShortDescription: sarifMsg{Text: rl.Description},
			Help:             sarifMsg{Text: rl.Suggestion},
		})
	}

	results := make([]sarifResult, 0, len(r.Findings))
	for _, f := range r.Findings {
		lvl := "note"
		switch f.Severity {
		case SeverityError:
			lvl = "error"
		case SeverityWarning:
			lvl = "warning"
		}
		results = append(results, sarifResult{
			RuleID:  f.RuleID,
			Level:   lvl,
			Message: sarifMsg{Text: fmt.Sprintf("%s (%.1f%% of repo tokens)", f.Reason, f.PercentTotal)},
			Locations: []sarifLoc{{
				PhysicalLocation: sarifPhysLoc{
					ArtifactLocation: sarifArtifactLoc{URI: f.Path},
				},
			}},
		})
	}

	doc := sarifDoc{
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Version: "2.1.0",
		Runs: []sarifRun{{
			Tool: sarifTool{
				Driver: sarifDriver{
					Name:           "tokdust",
					Version:        Version,
					InformationURI: "https://github.com/zhaizhoux/tokdust",
					Rules:          rules,
				},
			},
			Results: results,
		}},
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}

// RenderIgnoreFile generates a clean .cursorignore / .claudeignore / .copilotignore / .aiignore block.
func RenderIgnoreFile(r *Report, target string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Generated by tokdust v%s (%s)\n", Version, target)
	fmt.Fprintf(&b, "# Reclaims ~%s tokens (%.1f%% of repository context)\n", FormatTokens(r.DustTokens), r.ReclaimablePct)
	for _, s := range r.Suggestions {
		fmt.Fprintf(&b, "%-32s # %s: saves ~%s tokens (%d file(s))\n",
			s.Pattern, s.RuleID, FormatTokens(s.TokensSaved), s.FilesMatched)
	}
	return b.String()
}

// RenderDiffText formats a git diff token delta report for terminal output.
func RenderDiffText(d *DiffReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "tokdust diff (%s) | Model: %s (%s ctx)\n", d.Target, d.Model.Name, FormatTokens(d.Model.ContextWindow))
	sign := "+"
	if d.NetTokens < 0 {
		sign = ""
	}
	fmt.Fprintf(&b, "Changed: %d file(s) | Added: +%s | Removed: -%s | Net: %s%s tokens (%+.2f%% ctx)\n",
		d.FilesChanged, FormatTokens(d.AddedTokens), FormatTokens(d.RemovedTokens), sign, FormatTokens(d.NetTokens), d.WindowDeltaPct)

	if d.DustFiles > 0 {
		fmt.Fprintf(&b, "New token dust: %d file(s) adding +%s low-signal tokens\n", d.DustFiles, FormatTokens(d.DustAdded))
	}
	if d.MaxDelta > 0 {
		status := "PASS"
		if d.BudgetExceeded {
			status = "EXCEEDED"
		}
		fmt.Fprintf(&b, "Delta gate: %s%s / +%s [%s]\n", sign, FormatTokens(d.NetTokens), FormatTokens(d.MaxDelta), status)
	}

	if len(d.Files) > 0 {
		b.WriteString("\nPer-file token delta:\n")
		for _, f := range d.Files {
			fsign := "+"
			if f.NetTokens < 0 {
				fsign = ""
			}
			tag := ""
			if f.DustRuleID != "" {
				tag = fmt.Sprintf("  [%s %s]", f.DustRuleID, f.DustCategory)
			}
			fmt.Fprintf(&b, "  %7s  (+%-6s / -%-6s)  %s%s\n",
				fsign+FormatTokens(f.NetTokens), FormatTokens(f.AddedTokens), FormatTokens(f.RemovedTokens), f.Path, tag)
		}
	}
	return b.String()
}

// RenderDiffJSON encodes a DiffReport as JSON.
func RenderDiffJSON(d *DiffReport) (string, error) {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}

// RenderHTML generates a self-contained, zero-CDN offline interactive HTML dashboard.
func RenderHTML(r *Report) (string, error) {
	est := findModelEstimate(r.ModelEstimates, r.Model.ID)
	filesJSON, err := json.Marshal(r.AllFiles)
	if err != nil {
		return "", err
	}
	// Escape </script> inside embedded JSON safely.
	safeJSON := bytes.ReplaceAll(filesJSON, []byte("</"), []byte("<\\/"))
	ignoreText := RenderIgnoreFile(r, "aiignore")

	var bars strings.Builder
	maxDirs := min(10, len(r.TopDirs))
	for _, d := range r.TopDirs[:maxDirs] {
		w := d.PercentTotal
		if w > 100 {
			w = 100
		}
		dustPct := 0.0
		if r.TotalTokens > 0 {
			dustPct = float64(d.DustTokens) * 100 / float64(r.TotalTokens)
		}
		if dustPct > w {
			dustPct = w
		}
		cleanW := w - dustPct
		fmt.Fprintf(&bars,
			`<div class="bar-row"><div class="bar-label" title="%s">%s</div><div class="bar-track"><div class="bar-clean" style="width:%.2f%%"></div><div class="bar-dust" style="width:%.2f%%"></div></div><div class="bar-val">%s (%.1f%%)</div></div>`+"\n",
			html.EscapeString(d.Path), html.EscapeString(d.Path), cleanW, dustPct,
			html.EscapeString(FormatTokens(d.Tokens)), d.PercentTotal)
	}

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>tokdust Report — `)
	b.WriteString(html.EscapeString(r.Root))
	b.WriteString(`</title>
<style>
:root{--bg:#0d1117;--card:#161b22;--border:#30363d;--fg:#e6edf3;--muted:#8b949e;--accent:#58a6ff;--dust:#f85149;--clean:#3fb950;--warn:#d29922}
body.light{--bg:#f6f8fa;--card:#ffffff;--border:#d0d7de;--fg:#1f2328;--muted:#656d76;--accent:#0969da;--dust:#cf222e;--clean:#1a7f37;--warn:#9a6700}
*{box-sizing:border-box}body{margin:0;padding:24px;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;background:var(--bg);color:var(--fg);line-height:1.5}
.wrap{max-width:1120px;margin:0 auto}header{display:flex;justify-content:space-between;align-items:center;gap:12px;margin-bottom:20px;flex-wrap:wrap}
h1{margin:0;font-size:22px}button{background:var(--card);color:var(--fg);border:1px solid var(--border);border-radius:8px;padding:6px 12px;cursor:pointer;font-size:13px}
.kpis{display:grid;grid-template-columns:repeat(auto-fit,minmax(210px,1fr));gap:14px;margin-bottom:20px}
.card{background:var(--card);border:1px solid var(--border);border-radius:12px;padding:16px}
.kpi-title{font-size:12px;color:var(--muted);text-transform:uppercase;letter-spacing:.05em}.kpi-num{font-size:28px;font-weight:700;margin-top:4px}.kpi-sub{font-size:12px;color:var(--muted);margin-top:2px}
.dust-num{color:var(--dust)}.clean-num{color:var(--clean)}
.section{margin-bottom:20px}h2{font-size:16px;margin:0 0 12px 0}
.bar-row{display:grid;grid-template-columns:220px 1fr 120px;gap:10px;align-items:center;margin:7px 0;font-size:13px}
.bar-label{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-family:ui-monospace,SFMono-Regular,Menlo,monospace}
.bar-track{height:14px;background:var(--bg);border:1px solid var(--border);border-radius:6px;display:flex;overflow:hidden}
.bar-clean{background:var(--clean);height:100%}.bar-dust{background:var(--dust);height:100%}.bar-val{text-align:right;font-family:ui-monospace,monospace;color:var(--muted)}
.controls{display:flex;gap:10px;margin-bottom:12px;flex-wrap:wrap}
input,select{background:var(--bg);color:var(--fg);border:1px solid var(--border);border-radius:8px;padding:7px 10px;font-size:13px}
table{width:100%;border-collapse:collapse;font-size:13px}th,td{padding:8px 10px;border-bottom:1px solid var(--border);text-align:left}
th{color:var(--muted);font-weight:600}td.num,th.num{text-align:right;font-family:ui-monospace,monospace}
.badge{display:inline-block;padding:2px 7px;border-radius:999px;font-size:11px;font-weight:600}
.badge-error{background:rgba(248,81,73,.18);color:var(--dust)}.badge-warning{background:rgba(210,153,34,.2);color:var(--warn)}.badge-info{background:rgba(88,166,255,.18);color:var(--accent)}.badge-clean{background:rgba(63,185,80,.15);color:var(--clean)}
pre{margin:0;padding:12px;background:var(--bg);border:1px solid var(--border);border-radius:8px;overflow:auto;font-size:12px}
</style>
</head>
<body>
<div class="wrap">
<header>
  <div><h1>tokdust — `)
	b.WriteString(html.EscapeString(r.Root))
	b.WriteString(`</h1><div class="kpi-sub">Model: `)
	b.WriteString(html.EscapeString(r.Model.Name))
	fmt.Fprintf(&b, ` (%s window) · %d files scanned</div></div>`, html.EscapeString(FormatTokens(r.Model.ContextWindow)), r.TotalFiles)
	b.WriteString(`
  <button onclick="document.body.classList.toggle('light')">Toggle Theme</button>
</header>
<div class="kpis">`)
	fmt.Fprintf(&b, `<div class="card"><div class="kpi-title">Total Context</div><div class="kpi-num">%s</div><div class="kpi-sub">%.1f%% of %s · $%.3f/pass</div></div>`,
		html.EscapeString(FormatTokens(r.TotalTokens)), est.WindowPercent, html.EscapeString(r.Model.Name), est.InputCostUSD)
	fmt.Fprintf(&b, `<div class="card"><div class="kpi-title">Token Dust</div><div class="kpi-num dust-num">%s</div><div class="kpi-sub">%.1f%% reclaimable · %d dust file(s)</div></div>`,
		html.EscapeString(FormatTokens(r.DustTokens)), r.ReclaimablePct, r.DustFiles)
	fmt.Fprintf(&b, `<div class="card"><div class="kpi-title">Clean Context</div><div class="kpi-num clean-num">%s</div><div class="kpi-sub">%.1f%% of %s · $%.3f/pass</div></div>`,
		html.EscapeString(FormatTokens(r.CleanTokens)), est.CleanWindowPct, html.EscapeString(r.Model.Name), est.CleanCostUSD)
	b.WriteString(`</div>
<div class="card section"><h2>Top Directories (Clean vs Token Dust)</h2>`)
	b.WriteString(bars.String())
	b.WriteString(`</div>
<div class="card section">
  <h2>Files Explorer</h2>
  <div class="controls">
    <input id="q" placeholder="Filter by path or language..." oninput="render()">
    <select id="mode" onchange="render()">
      <option value="all">All files</option>
      <option value="dust">Dust only</option>
      <option value="clean">Clean only</option>
    </select>
  </div>
  <table><thead><tr><th>Path</th><th>Lang</th><th class="num">Tokens</th><th class="num">Share</th><th>Status</th></tr></thead><tbody id="rows"></tbody></table>
</div>
<div class="card section">
  <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px">
    <h2 style="margin:0">Generated .aiignore</h2>
    <button onclick="navigator.clipboard&&navigator.clipboard.writeText(document.getElementById('ig').textContent)">Copy</button>
  </div>
  <pre id="ig">`)
	b.WriteString(html.EscapeString(ignoreText))
	b.WriteString(`</pre>
</div>
</div>
<script>
const FILES = `)
	b.Write(safeJSON)
	b.WriteString(`;
function fmt(n){if(n>=1e6)return(n/1e6).toFixed(2)+'M';if(n>=1e4)return(n/1e3).toFixed(1)+'k';if(n>=1e3)return(n/1e3).toFixed(2)+'k';return String(n);}
function esc(s){return String(s).replace(/[&<>"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));}
function render(){
  const q=document.getElementById('q').value.toLowerCase();
  const mode=document.getElementById('mode').value;
  const body=document.getElementById('rows');
  const list=FILES.filter(f=>{
    if(mode==='dust'&&!f.dust_rule_id)return false;
    if(mode==='clean'&&f.dust_rule_id)return false;
    return !q||f.path.toLowerCase().includes(q)||f.language.toLowerCase().includes(q)||(f.dust_category||'').toLowerCase().includes(q);
  }).slice(0,200);
  body.innerHTML=list.map(f=>{
    const badge=f.dust_rule_id?'<span class="badge badge-'+esc(f.dust_severity)+'">'+esc(f.dust_rule_id)+' '+esc(f.dust_category)+'</span>':'<span class="badge badge-clean">clean</span>';
    return '<tr><td><code>'+esc(f.path)+'</code></td><td>'+esc(f.language)+'</td><td class="num">'+fmt(f.tokens)+'</td><td class="num">'+f.percent_total.toFixed(1)+'%</td><td>'+badge+'</td></tr>';
  }).join('');
}
render();
</script>
</body>
</html>
`)
	return b.String(), nil
}

func renderBar(pct float64, width int) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := int((pct/100)*float64(width) + 0.5)
	if pct > 0 && filled == 0 {
		filled = 1
	}
	if filled > width {
		filled = width
	}
	return "[" + strings.Repeat("#", filled) + strings.Repeat(".", width-filled) + "]"
}

func findModelEstimate(list []ModelEstimate, id string) ModelEstimate {
	for _, m := range list {
		if m.ModelID == id {
			return m
		}
	}
	if len(list) > 0 {
		return list[0]
	}
	return ModelEstimate{}
}
