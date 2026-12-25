package tokdust

import (
	"bufio"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// AIIgnoreFiles lists standard AI coding tool ignore files checked alongside .gitignore.
var AIIgnoreFiles = []string{
	".cursorignore",
	".claudeignore",
	".copilotignore",
	".aiignore",
	".repomixignore",
}

type ignoreRule struct {
	pattern  string
	negated  bool
	dirOnly  bool
	rooted   bool
	hasSlash bool
}

// IgnoreMatcher evaluates gitignore-style patterns from .gitignore and AI ignore files.
type IgnoreMatcher struct {
	rules       []ignoreRule
	sourceFiles []string
}

// LoadIgnoreMatcher reads .gitignore and optionally AI ignore files from root.
func LoadIgnoreMatcher(root string, respectAIIgnore bool) *IgnoreMatcher {
	m := &IgnoreMatcher{}
	// Always skip VCS metadata directories.
	m.addLine(".git/")
	m.addLine(".hg/")
	m.addLine(".svn/")

	m.loadFile(filepath.Join(root, ".gitignore"), ".gitignore")
	if respectAIIgnore {
		for _, name := range AIIgnoreFiles {
			m.loadFile(filepath.Join(root, name), name)
		}
	}
	return m
}

// SourceFiles returns the names of ignore files that were found and loaded.
func (m *IgnoreMatcher) SourceFiles() []string {
	out := make([]string, len(m.sourceFiles))
	copy(out, m.sourceFiles)
	return out
}

func (m *IgnoreMatcher) loadFile(fullPath, relName string) {
	f, err := os.Open(fullPath)
	if err != nil {
		return
	}
	defer f.Close()
	m.sourceFiles = append(m.sourceFiles, relName)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m.addLine(sc.Text())
	}
}

func (m *IgnoreMatcher) addLine(line string) {
	line = strings.TrimRight(line, "\r\n")
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return
	}

	r := ignoreRule{}
	if strings.HasPrefix(trimmed, "!") {
		r.negated = true
		trimmed = strings.TrimPrefix(trimmed, "!")
	}
	if strings.HasSuffix(trimmed, "/") {
		r.dirOnly = true
		trimmed = strings.TrimSuffix(trimmed, "/")
	}
	if strings.HasPrefix(trimmed, "/") {
		r.rooted = true
		trimmed = strings.TrimPrefix(trimmed, "/")
	}
	trimmed = strings.TrimPrefix(trimmed, "./")
	if trimmed == "" {
		return
	}
	r.hasSlash = strings.Contains(trimmed, "/")
	r.pattern = trimmed
	m.rules = append(m.rules, r)
}

// Match returns true if relPath (slash-separated, relative to root) is ignored.
func (m *IgnoreMatcher) Match(relPath string, isDir bool) bool {
	relPath = strings.TrimPrefix(filepath.ToSlash(relPath), "./")
	relPath = strings.Trim(relPath, "/")
	if relPath == "" {
		return false
	}

	ignored := false
	for _, r := range m.rules {
		if r.matches(relPath, isDir) {
			ignored = !r.negated
		}
	}
	return ignored
}

func (r ignoreRule) matches(relPath string, isDir bool) bool {
	if r.dirOnly && !isDir {
		// Check whether any ancestor directory component matches this dir-only rule.
		parts := strings.Split(relPath, "/")
		for i := 1; i < len(parts); i++ {
			anc := strings.Join(parts[:i], "/")
			if r.matchTarget(anc) {
				return true
			}
		}
		return false
	}

	if r.matchTarget(relPath) {
		return true
	}

	// If a directory pattern without trailing slash matches an ancestor directory,
	// everything inside that directory is also ignored.
	parts := strings.Split(relPath, "/")
	for i := 1; i < len(parts); i++ {
		anc := strings.Join(parts[:i], "/")
		if r.matchTarget(anc) {
			return true
		}
	}
	return false
}

func (r ignoreRule) matchTarget(target string) bool {
	if r.rooted || r.hasSlash {
		return matchGlob(r.pattern, target)
	}
	// Basename-only pattern matches either the full path or the basename.
	if matchGlob(r.pattern, target) {
		return true
	}
	return matchGlob(r.pattern, path.Base(target))
}

// matchGlob matches slash-separated paths supporting *, ?, and ** globstars.
func matchGlob(pattern, target string) bool {
	pSegs := strings.Split(pattern, "/")
	tSegs := strings.Split(target, "/")
	return matchSegments(pSegs, tSegs)
}

func matchSegments(pSegs, tSegs []string) bool {
	for len(pSegs) > 0 {
		p := pSegs[0]
		if p == "**" {
			// Collapse consecutive ** segments.
			for len(pSegs) > 1 && pSegs[1] == "**" {
				pSegs = pSegs[1:]
			}
			if len(pSegs) == 1 {
				return true
			}
			for i := 0; i <= len(tSegs); i++ {
				if matchSegments(pSegs[1:], tSegs[i:]) {
					return true
				}
			}
			return false
		}
		if len(tSegs) == 0 {
			return false
		}
		ok, err := path.Match(p, tSegs[0])
		if err != nil || !ok {
			return false
		}
		pSegs = pSegs[1:]
		tSegs = tSegs[1:]
	}
	return len(tSegs) == 0
}
