package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	RulePosixHeader = "c-posix-header"
	RuleUHeader     = "c-u-before-libc"
	RuleNull        = "c-null"
	RulePrintf      = "c-printf"
	RuleExitZero    = "c-exit-zero"
	RulePlatform    = "c-platform-ifdef"
	RuleSpaceIndent = "c-space-indent"
	RuleSlash       = "c-slash-comment"
	RuleCmpZero     = "c-cmp-zero"

	RuleRcShebang   = "rc-shebang"
	RuleRcExport    = "rc-export"
	RuleRcDollarPar = "rc-dollar-paren"
	RuleRcBracket   = "rc-bracket"
	RuleRcBashWord  = "rc-bash-keyword"
	RuleRcStatus    = "rc-status"
	RuleRcArgs      = "rc-args"
	RuleRcBraceVar  = "rc-brace-var"
	RuleRcRedirect  = "rc-redirect"
	RuleRcFHS       = "rc-fhs-path"
	RuleRcDquote    = "rc-dquote"
	RuleRcDangling  = "rc-dangling"
	RuleRcPrintf    = "rc-printf"

	RuleMkIfeq   = "mk-ifeq"
	RuleMkShell  = "mk-shell"
	RuleMkPhony  = "mk-phony"
	RuleMkTarget = "mk-target"
	RuleMkPrereq = "mk-prereq"
	RuleMkVar    = "mk-dollar-paren"
	RuleMkPosix  = "mk-posix-unauthorized"
)

type Range struct {
	Start int
	End   int
}

type Spec struct {
	Path   string
	Ranges []Range
}

func (s Spec) covers(line int) bool {
	if len(s.Ranges) == 0 {
		return true
	}
	for _, r := range s.Ranges {
		if line >= r.Start && (r.End == 0 || line <= r.End) {
			return true
		}
	}
	return false
}

type Diagnostic struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

func (d Diagnostic) String() string {
	return fmt.Sprintf("%s:%d: %s: %s", d.Path, d.Line, d.Rule, d.Message)
}

type Config struct {
	Root         string
	Upstream     map[string]bool
	testdata     bool
	noExceptions bool

	posixDirs  map[string]posixDecl
	sources    *sourcedIndex
	allowlist  map[string]bool
	exceptions map[string]string
}

// posixDecl records how a directory's mkfile opts into the APE POSIX
// environment: `APE=` plus the `<$APE/config` it pulls in, or pcc, the ISO C
// compiler that exists to target APE.  Both switch POSIX C from slop into the
// right thing, and both are exempt only for a directory that already had them
// upstream or that a reviewed entry added to tools/p9lint/ape-allowlist.txt.
type posixDecl struct {
	ape     bool
	apeLine int
	pcc     bool
	pccLine int
}

func (d posixDecl) any() bool { return d.ape || d.pcc }

type fileKind int

const (
	kindOther fileKind = iota
	kindC
	kindRc
	kindMk
)

var exemptTrees = []string{
	"sys/src/ape",
	"sys/src/cmd/unix",
	"boot/u9fs",
}

var rcByPath = map[string]bool{
	"boot/profile": true,
}

// dataDumps carry a `#!/bin/rc` updater head over a plain-text database, so the
// shebang names the generator and the rest of the file is registry text.  They
// are the only exception to "an rc shebang means rc": linting their bodies as
// shell would report tens of thousands of lines of data as syntax.
var dataDumps = map[string]bool{
	"lib/oui": true,
	"lib/pci": true,
}

// Exempt reports whether rel is deliberately outside the lint: vendored APE and
// UNIX trees, the fixtures, host-side boot scripts, and ODD task records.  It is
// exported so ./boot/check decides what to parse inside the guest by the same
// rule the linter applies, instead of a second copy that could drift.
func (c *Config) Exempt(rel string, k fileKind) bool {
	for _, t := range exemptTrees {
		if rel == t || strings.HasPrefix(rel, t+"/") {
			return true
		}
	}
	if !c.testdata && (rel == "tools/p9lint/testdata" || strings.HasPrefix(rel, "tools/p9lint/testdata/")) {
		return true
	}
	// boot/ is the host harness, written for the host shell (qemu is bash,
	// check and test are python), so it is exempt by path.  boot/profile is
	// the one rc file there: boot/mkdirs installs it as the guest's profile.
	if !rcByPath[rel] && (rel == "boot" || strings.HasPrefix(rel, "boot/")) {
		return true
	}
	if strings.HasPrefix(rel, "odd/") {
		return true
	}
	return false
}

// posixFor returns the nearest build directory of rel, and how that directory
// opted into APE.
func (c *Config) posixFor(rel string) (string, posixDecl) {
	for dir := path.Dir(rel); dir != "." && dir != "/" && dir != ""; dir = path.Dir(dir) {
		if _, err := os.Stat(filepath.Join(c.Root, filepath.FromSlash(dir), "mkfile")); err != nil {
			continue
		}
		return dir, c.posixDecl(dir)
	}
	return "", posixDecl{}
}

// authorized reports whether a directory may build for APE: it must both opt in
// and be pre-existing upstream (the merge-base list ./boot/check computes) or
// listed in tools/p9lint/ape-allowlist.txt, so neither `APE=` nor `CC=pcc` can
// be written by an agent to silence its own findings.
func (c *Config) authorized(dir string) bool {
	return c.Upstream[dir] || c.Allowlist()[dir]
}

func usesPcc(line string) bool {
	code := line
	if i := strings.IndexByte(code, '#'); i >= 0 {
		code = code[:i]
	}
	for _, f := range strings.FieldsFunc(code, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '=' || r == '\''
	}) {
		if f == "pcc" {
			return true
		}
	}
	return false
}

func (c *Config) posixDecl(dir string) posixDecl {
	if d, ok := c.posixDirs[dir]; ok {
		return d
	}
	d := posixDecl{}
	if src, err := os.ReadFile(filepath.Join(c.Root, filepath.FromSlash(dir), "mkfile")); err == nil {
		for i, line := range strings.Split(string(src), "\n") {
			if isAPEDecl(line) && !d.ape {
				d.ape = true
				d.apeLine = i + 1
			}
			if !d.pcc && usesPcc(line) {
				d.pcc = true
				d.pccLine = i + 1
			}
		}
	}
	if c.posixDirs == nil {
		c.posixDirs = map[string]posixDecl{}
	}
	c.posixDirs[dir] = d
	return d
}

func (c *Config) Check(spec Spec) ([]Diagnostic, error) {
	info, err := os.Stat(spec.Path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file")
	}
	src, err := os.ReadFile(spec.Path)
	if err != nil {
		return nil, err
	}
	rel := c.rel(spec.Path)
	kind := classify(rel, src)
	if c.Exempt(rel, kind) {
		return nil, nil
	}
	if kind == kindC {
		if dir, d := c.posixFor(rel); d.any() && c.authorized(dir) {
			return nil, nil
		}
	}
	var diags []Diagnostic
	switch kind {
	case kindC:
		diags = lintC(c, spec.Path, rel, src)
	case kindRc:
		diags = lintRc(c, spec.Path, rel, src, info.Mode())
	case kindMk:
		diags = lintMk(c, spec.Path, rel, src)
	}
	exceptions := c.Exceptions()
	kept := diags[:0]
	for _, d := range diags {
		if !spec.covers(d.Line) {
			continue
		}
		if !c.noExceptions && exceptions[d.Rule+" "+rel] != "" {
			continue
		}
		kept = append(kept, d)
	}
	sort.SliceStable(kept, func(i, j int) bool {
		if kept[i].Line != kept[j].Line {
			return kept[i].Line < kept[j].Line
		}
		return kept[i].Rule < kept[j].Rule
	})
	return kept, nil
}

// Exceptions reads tools/p9lint/exceptions.txt, which records findings that are
// real but deliberately not fixed because they live in upstream 9front sources a
// fork must not rewrite unasked.  The file is part of the protected gate set, so
// adding an entry is a reviewed change, and every entry must still match a
// finding (see the test that refuses stale entries).
func (c *Config) Exceptions() map[string]string {
	if c.exceptions != nil {
		return c.exceptions
	}
	out := map[string]string{}
	data, err := os.ReadFile(filepath.Join(c.Root, "tools", "p9lint", "exceptions.txt"))
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.SplitN(line, " ", 3)
			if len(fields) < 2 {
				continue
			}
			reason := ""
			if len(fields) == 3 {
				reason = fields[2]
			}
			out[fields[0]+" "+cleanRel(fields[1])] = reason
		}
	}
	c.exceptions = out
	return out
}

func (c *Config) rel(p string) string {
	root, err := filepath.Abs(c.Root)
	if err != nil {
		return cleanRel(p)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return cleanRel(p)
	}
	r, err := filepath.Rel(root, abs)
	if err != nil || r == ".." || strings.HasPrefix(r, "../") {
		return cleanRel(p)
	}
	return filepath.ToSlash(r)
}

// classify decides which dialect a file is written in.  The shebang decides it
// wherever the file lives: a `#!/bin/rc` first line is the interpreter rc(1)
// runs, so a script in an odd directory is still rc and must be linted as such.
// A `#!/bin/sh` file is rc-shaped too, so lintRc can report the shebang; another
// interpreter names itself and is not ours.  The data dumps above are the one
// exception, because there the shebang heads an updater over a database body.
func classify(rel string, src []byte) fileKind {
	base := path.Base(rel)
	switch path.Ext(base) {
	case ".c", ".h":
		return kindC
	}
	if base == "mkfile" || strings.HasPrefix(base, "mkfile.") || base == "mkone" || base == "mkmany" {
		return kindMk
	}
	if path.Ext(base) == ".rc" {
		// Windows resource scripts and C fragments carry a .rc suffix upstream
		// (sys/src/cmd/gs/src), and they open with a C comment or #include.
		switch head := strings.TrimSpace(rcBody(src)); {
		case strings.HasPrefix(head, "/*"), strings.HasPrefix(head, "#include"):
			return kindOther
		}
	}
	if dataDumps[rel] {
		return kindOther
	}
	switch sh := shebang(src); {
	case sh == "/bin/rc":
		return kindRc
	case unixShells[sh]:
		return kindRc // the wrong shell for this tree, but a shell script: report it
	case sh != "":
		return kindOther // another interpreter names itself; not ours to lint
	}
	if path.Ext(base) == ".rc" || rcByPath[rel] ||
		strings.HasPrefix(rel, "rc/bin/") || strings.HasSuffix(rel, ".namespace") {
		return kindRc
	}
	return kindOther
}

func rcBody(src []byte) string {
	for _, line := range strings.Split(string(src), "\n") {
		if strings.TrimSpace(line) != "" {
			return line
		}
	}
	return ""
}

func shebang(src []byte) string {
	line := strings.TrimSpace(firstLine(src))
	if !strings.HasPrefix(line, "#!") {
		return ""
	}
	f := strings.Fields(line[2:])
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

func firstLine(src []byte) string {
	end := len(src)
	for i, c := range src {
		if c == '\n' {
			end = i
			break
		}
	}
	return strings.TrimSuffix(string(src[:end]), "\r")
}

func isAPEDecl(line string) bool {
	t := strings.TrimSpace(line)
	if strings.HasPrefix(t, "#") || !strings.HasPrefix(t, "APE") {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(t[len("APE"):]), "=")
}
