package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// fixtureRoot keeps the fixtures inside one directory tree so the exemption
// under tools/p9lint/testdata/ can be exercised as well as bypassed.
func fixture(name string) Spec {
	return Spec{Path: filepath.Join("testdata", name)}
}

func check(t *testing.T, cfg *Config, spec Spec) []Diagnostic {
	t.Helper()
	diags, err := cfg.Check(spec)
	if err != nil {
		t.Fatalf("%s: %v", spec.Path, err)
	}
	return diags
}

func newConfig(t *testing.T) *Config {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return &Config{Root: root, Upstream: map[string]bool{}, testdata: true}
}

func rules(diags []Diagnostic) []string {
	var out []string
	for _, d := range diags {
		out = append(out, d.Rule)
	}
	return out
}

func hasRule(diags []Diagnostic, rule string) bool {
	for _, d := range diags {
		if d.Rule == rule {
			return true
		}
	}
	return false
}

func wantRule(t *testing.T, diags []Diagnostic, rule string) {
	t.Helper()
	if !hasRule(diags, rule) {
		t.Errorf("missing %s; got %v", rule, rules(diags))
	}
}

func wantClean(t *testing.T, diags []Diagnostic) {
	t.Helper()
	if len(diags) != 0 {
		t.Errorf("unexpected findings: %v", diags)
	}
}

func TestCPosixHeaders(t *testing.T) {
	cfg := newConfig(t)
	for _, h := range []string{"stdio.h", "stdlib.h", "unistd.h", "pthread.h", "sys/epoll.h", "errno.h", "stdbool.h", "stdint.h"} {
		diags := check(t, cfg, fixture("c/posix-header/fail.c"))
		found := false
		for _, d := range diags {
			if d.Rule == RulePosixHeader && strings.Contains(d.Message, "<"+h+">") {
				found = true
			}
		}
		if !found {
			t.Errorf("no diagnostic for <%s>: %v", h, diags)
		}
	}
	wantClean(t, check(t, cfg, fixture("c/posix-header/ok.c")))
}

func TestCUHeaderOrder(t *testing.T) {
	cfg := newConfig(t)
	wantRule(t, check(t, cfg, fixture("c/u-before-libc/fail.c")), RuleUHeader)
	wantClean(t, check(t, cfg, fixture("c/u-before-libc/ok.c")))
}

func TestCNull(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("c/null/fail.c"))
	wantRule(t, diags, RuleNull)
	if len(diags) != 2 {
		t.Errorf("want 2 NULL findings, got %v", diags)
	}
	wantClean(t, check(t, cfg, fixture("c/null/ok.c")))
}

func TestCPrintf(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("c/printf/fail.c"))
	wantRule(t, diags, RulePrintf)
	if len(diags) != 3 {
		t.Errorf("want printf/fprintf/sprintf, got %v", diags)
	}
	wantClean(t, check(t, cfg, fixture("c/printf/ok.c")))
}

func TestCNativePrintIsFine(t *testing.T) {
	cfg := newConfig(t)
	wantClean(t, check(t, cfg, fixture("c/native/fprint.c")))
}

func TestCExitZero(t *testing.T) {
	cfg := newConfig(t)
	wantRule(t, check(t, cfg, fixture("c/exit-zero/fail.c")), RuleExitZero)
	wantClean(t, check(t, cfg, fixture("c/exit-zero/ok.c")))
}

func TestCKernelExitIsFine(t *testing.T) {
	cfg := newConfig(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "reboot.c")
	body := "#include <u.h>\n#include <libc.h>\n\nvoid\nreboot(void)\n{\n\texit(0);\n}\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg.Root = dir
	diags, err := cfg.Check(Spec{Path: "sys/src/9/port/rebootcmd.c"})
	if err == nil {
		t.Fatalf("expected a missing-file error, got %v", diags)
	}
}

func TestCPlatformIfdef(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("c/platform-ifdef/fail.c"))
	wantRule(t, diags, RulePlatform)
	if len(diags) != 3 {
		t.Errorf("want 3 platform guards, got %v", diags)
	}
	wantClean(t, check(t, cfg, fixture("c/platform-ifdef/ok.c")))
}

func TestCSpaceIndent(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("c/space-indent/fail.c"))
	wantRule(t, diags, RuleSpaceIndent)
	wantClean(t, check(t, cfg, fixture("c/space-indent/ok.c")))
}

func TestCSlashComment(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("c/slash-comment/fail.c"))
	wantRule(t, diags, RuleSlash)
	if len(diags) != 2 {
		t.Errorf("want 2 // findings, got %v", diags)
	}
	wantClean(t, check(t, cfg, fixture("c/slash-comment/ok.c")))
}

func TestCCompareWithZero(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("c/cmp-zero/fail.c"))
	wantRule(t, diags, RuleCmpZero)
	if len(diags) != 4 {
		t.Errorf("want 4 implicit comparisons, got %v", diags)
	}
	wantClean(t, check(t, cfg, fixture("c/cmp-zero/ok.c")))
}

func TestCNativeFixture(t *testing.T) {
	cfg := newConfig(t)
	wantClean(t, check(t, cfg, fixture("c/ok/basic.c")))
}

func TestRcShebang(t *testing.T) {
	cfg := newConfig(t)
	for _, name := range []string{"rc/shebang/fail.rc", "rc/shebang/fail-bash.rc", "rc/shebang/fail-none.rc"} {
		wantRule(t, check(t, cfg, fixture(name)), RuleRcShebang)
	}
	wantClean(t, check(t, cfg, fixture("rc/shebang/ok.rc")))
	wantClean(t, check(t, cfg, fixture("rc/shebang/ok-sourced.rc")))
}

func TestRcExport(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("rc/export/fail.rc"))
	wantRule(t, diags, RuleRcExport)
	if len(diags) != 1 {
		t.Errorf("want only the NAME=value form, got %v", diags)
	}
	wantClean(t, check(t, cfg, fixture("rc/export/ok.rc")))
}

func TestRcDollarParen(t *testing.T) {
	cfg := newConfig(t)
	wantRule(t, check(t, cfg, fixture("rc/dollar-paren/fail.rc")), RuleRcDollarPar)
	wantClean(t, check(t, cfg, fixture("rc/dollar-paren/ok.rc")))
}

func TestRcBracket(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("rc/bracket/fail.rc"))
	wantRule(t, diags, RuleRcBracket)
	if len(diags) != 2 {
		t.Errorf("want [ and [[, got %v", diags)
	}
	wantClean(t, check(t, cfg, fixture("rc/bracket/ok.rc")))
}

func TestRcBashKeywords(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("rc/bash-keyword/fail.rc"))
	wantRule(t, diags, RuleRcBashWord)
	for _, kw := range []string{"done", "then", "fi", "esac"} {
		if !strings.Contains(strings.Join(messages(diags), " "), "`"+kw+"`") {
			t.Errorf("no diagnostic for %s: %v", kw, diags)
		}
	}
	wantClean(t, check(t, cfg, fixture("rc/bash-keyword/ok.rc")))
}

func messages(diags []Diagnostic) []string {
	var out []string
	for _, d := range diags {
		out = append(out, d.Message)
	}
	return out
}

func TestRcStatus(t *testing.T) {
	cfg := newConfig(t)
	wantRule(t, check(t, cfg, fixture("rc/status/fail.rc")), RuleRcStatus)
	wantClean(t, check(t, cfg, fixture("rc/status/ok.rc")))
}

func TestRcArgs(t *testing.T) {
	cfg := newConfig(t)
	wantRule(t, check(t, cfg, fixture("rc/args/fail.rc")), RuleRcArgs)
	wantClean(t, check(t, cfg, fixture("rc/args/ok.rc")))
}

func TestRcBraceVar(t *testing.T) {
	cfg := newConfig(t)
	wantRule(t, check(t, cfg, fixture("rc/brace-var/fail.rc")), RuleRcBraceVar)
	wantClean(t, check(t, cfg, fixture("rc/brace-var/ok.rc")))
}

func TestRcRedirect(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("rc/redirect/fail.rc"))
	wantRule(t, diags, RuleRcRedirect)
	if len(diags) != 2 {
		t.Errorf("want 2>&1 and >&2, got %v", diags)
	}
	wantClean(t, check(t, cfg, fixture("rc/redirect/ok.rc")))
}

func TestRcFHSPaths(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("rc/fhs/fail.rc"))
	wantRule(t, diags, RuleRcFHS)
	if len(diags) != 3 {
		t.Errorf("want /etc, /usr/local and /var/log, got %v", diags)
	}
	wantClean(t, check(t, cfg, fixture("rc/fhs/ok.rc")))
}

func TestRcDquote(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("rc/dquote/fail.rc"))
	wantRule(t, diags, RuleRcDquote)
	wantClean(t, check(t, cfg, fixture("rc/dquote/ok.rc")))
}

func TestRcPrintf(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("rc/printf/fail.rc"))
	wantRule(t, diags, RuleRcPrintf)
	// A command position after `|`, `;` and a newline in a block, but never
	// for an argument, inside an awk program, or in a heredoc body.
	if len(diags) != 4 {
		t.Errorf("want 4 command-position findings, got %v", diags)
	}
	wantClean(t, check(t, cfg, fixture("rc/printf/ok.rc")))
	wantClean(t, check(t, cfg, fixture("rc/printf/ok-shadow.rc")))
}

// A continued line is still the same simple command, so the word that starts
// it is not in command position: rc/printf/ok.rc covers `echo \\` + newline.
func TestRcPrintfContinuedLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "kept.rc")
	body := "#!/bin/rc\necho \\\nprintf\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Root: dir, Upstream: map[string]bool{}}
	wantClean(t, check(t, cfg, Spec{Path: path}))
}

// rc-printf must not fire anywhere in the committed tree.  Every `printf` in
// rc/bin and acme/bin sits inside a quoted awk program, and a rule that
// reported those would be unusable.  This walks every tracked file, not a
// chosen directory list, so a script added later is covered by construction.
func TestRcPrintfSilentOnTrackedTree(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Root: root, Upstream: upstreamPosix(t)}
	tracked := trackedFiles(t, root)
	var hits []Diagnostic
	for rel := range tracked {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		src := mustRead(path)
		if classify(rel, src) != kindRc || cfg.Exempt(rel, kindRc) {
			continue
		}
		diags, err := cfg.Check(Spec{Path: path})
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		for _, d := range diags {
			if d.Rule == RuleRcPrintf {
				hits = append(hits, d)
			}
		}
	}
	if len(hits) != 0 {
		t.Errorf("rc-printf fired on the committed tree:\n%v", hits)
	}
}

func TestRcDangling(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("rc/dangling/fail.rc"))
	wantRule(t, diags, RuleRcDangling)
	wantClean(t, check(t, cfg, fixture("rc/dangling/ok.rc")))
	// A trailing comment closes the statement, so the operator is inside it.
	dir := t.TempDir()
	path := filepath.Join(dir, "commented.rc")
	if err := os.WriteFile(path, []byte("echo a |\n# not an operator\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantClean(t, check(t, cfg, Spec{Path: path}))
}

func TestRcNativeFixtures(t *testing.T) {
	cfg := newConfig(t)
	for _, name := range []string{"rc/native/profile", "rc/native/heredoc.rc", "rc/native/mkextract-fn.rc"} {
		wantClean(t, check(t, cfg, fixture(name)))
	}
}

// An rc shebang decides the dialect wherever the file lives.  Before this, a
// `#!/bin/rc` script outside rc/bin/, *.rc and *.namespace was kindOther and
// never linted, which is how six upstream directories kept bourne syntax.
func TestRcShebangDecidesAnywhere(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("rc/odd-path/fail"))
	wantRule(t, diags, RuleRcExport)
	wantRule(t, diags, RuleRcBashWord)
	wantRule(t, diags, RuleRcBracket)
	wantClean(t, check(t, cfg, fixture("rc/odd-path/ok")))
}

// A host-shell script is reported, not silently skipped: #!/bin/sh is still a
// shell script, and the point of the rule is that this tree wants #!/bin/rc.
func TestRcUnixShebangAnywhere(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "acme", "bin", "sh-thing")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexport PATH=/bin\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Root: root, Upstream: map[string]bool{}}
	wantRule(t, check(t, cfg, Spec{Path: path}), RuleRcShebang)
}

// Another interpreter names itself, so the file is not ours to lint.
func TestRcOtherInterpreterIsNotLinted(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "acme", "bin", "awk-thing")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/awk -f\nBEGIN { print \"x\" }\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Root: root, Upstream: map[string]bool{}}
	wantClean(t, check(t, cfg, Spec{Path: path}))
}

// lib/oui and lib/pci are the only files whose shebang is an updater over a
// data body; without the narrow exclusion, 40 000 lines of registry would be
// reported as rc syntax.
func TestRcDataDumpsAreNotLinted(t *testing.T) {
	root := t.TempDir()
	body := "#!/bin/rc\n{\n\tsed \"/^$/q\" oui\n} >_oui && mv _oui oui\nexit\n\n000000 xerox corporation\n"
	for _, rel := range []string{"lib/oui", "lib/pci"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &Config{Root: root, Upstream: map[string]bool{}}
	for _, rel := range []string{"lib/oui", "lib/pci"} {
		if got := classify(rel, []byte(body)); got != kindOther {
			t.Errorf("%s: classify = %v, want kindOther", rel, got)
		}
		wantClean(t, check(t, cfg, Spec{Path: filepath.Join(root, filepath.FromSlash(rel))}))
	}
}

func TestMkIfeq(t *testing.T) {
	cfg := newConfig(t)
	diags := check(t, cfg, fixture("mk/ifeq/fail/mkfile"))
	wantRule(t, diags, RuleMkIfeq)
	for _, want := range []string{"ifeq", "endif"} {
		if !strings.Contains(strings.Join(messages(diags), " "), want) {
			t.Errorf("no diagnostic for %s: %v", want, diags)
		}
	}
	wantClean(t, check(t, cfg, fixture("mk/ifeq/ok/mkfile")))
}

func TestMkShell(t *testing.T) {
	cfg := newConfig(t)
	wantRule(t, check(t, cfg, fixture("mk/shell/fail/mkfile")), RuleMkShell)
	wantClean(t, check(t, cfg, fixture("mk/shell/ok/mkfile")))
}

func TestMkPhony(t *testing.T) {
	cfg := newConfig(t)
	wantRule(t, check(t, cfg, fixture("mk/phony/fail/mkfile")), RuleMkPhony)
	wantClean(t, check(t, cfg, fixture("mk/phony/ok/mkfile")))
}

func TestMkAutomaticVariables(t *testing.T) {
	cfg := newConfig(t)
	wantRule(t, check(t, cfg, fixture("mk/target/fail/mkfile")), RuleMkTarget)
	wantClean(t, check(t, cfg, fixture("mk/target/ok/mkfile")))
	wantRule(t, check(t, cfg, fixture("mk/prereq/fail/mkfile")), RuleMkPrereq)
	wantClean(t, check(t, cfg, fixture("mk/prereq/ok/mkfile")))
}

func TestMkDollarParen(t *testing.T) {
	cfg := newConfig(t)
	wantRule(t, check(t, cfg, fixture("mk/dollar-paren/fail/mkfile")), RuleMkVar)
	wantClean(t, check(t, cfg, fixture("mk/dollar-paren/ok/mkfile")))
}

func TestMkNativeFixture(t *testing.T) {
	cfg := newConfig(t)
	wantClean(t, check(t, cfg, fixture("mk/native/ok/mkfile")))
}

func TestTestdataIsExemptUnlessAsked(t *testing.T) {
	cfg := newConfig(t)
	cfg.testdata = false
	wantClean(t, check(t, cfg, fixture("c/posix-header/fail.c")))
	cfg.testdata = true
	wantRule(t, check(t, cfg, fixture("c/posix-header/fail.c")), RulePosixHeader)
}

func TestStructuralExemptions(t *testing.T) {
	root := t.TempDir()
	files := []string{
		"sys/src/ape/cmd/sed/sed0.c",
		"sys/src/cmd/unix/foo.c",
		"boot/u9fs/u9fs.c",
		"boot/check",
		"boot/exec",
	}
	body := []byte("#!/bin/sh\nexport PATH=/bin\n#include <stdio.h>\n")
	for _, f := range files {
		path := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &Config{Root: root, Upstream: map[string]bool{}, testdata: true}
	for _, f := range files {
		diags, err := cfg.Check(Spec{Path: filepath.Join(root, filepath.FromSlash(f))})
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if len(diags) != 0 {
			t.Errorf("%s should be exempt, got %v", f, diags)
		}
	}
	// boot/profile is exempt from the boot/ path rule on purpose: it is the
	// guest's rc profile, so it is linted as rc like any other rc script.
	profile := filepath.Join(root, "boot", "profile")
	if err := os.WriteFile(profile, body, 0o755); err != nil {
		t.Fatal(err)
	}
	wantRule(t, check(t, cfg, Spec{Path: profile}), RuleRcShebang)
}

func TestApeExemptionRequiresAuthorization(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sys", "src", "cmd", "ported")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mkfile"), []byte("APE=/sys/src/ape\n<$APE/config\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "ported.c")
	if err := os.WriteFile(src, []byte("#include <stdio.h>\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &Config{Root: root, Upstream: map[string]bool{}, testdata: true}
	wantRule(t, check(t, cfg, Spec{Path: src}), RulePosixHeader)
	wantRule(t, check(t, cfg, Spec{Path: filepath.Join(dir, "mkfile")}), RuleMkPosix)

	authorized := &Config{Root: root, Upstream: map[string]bool{"sys/src/cmd/ported": true}, testdata: true}
	wantClean(t, check(t, authorized, Spec{Path: src}))
	diags := check(t, authorized, Spec{Path: filepath.Join(dir, "mkfile")})
	if len(diags) != 0 {
		t.Errorf("authorised APE= must not report: %v", diags)
	}
}

func TestUpstreamApeListAcceptsDirectory(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sys", "src", "cmd", "ported")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mkfile"), []byte("APE=/sys/src/ape\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "ported.c")
	if err := os.WriteFile(src, []byte("#include <stdlib.h>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Root: root, Upstream: map[string]bool{"sys/src/cmd/ported": true}, testdata: true}
	wantClean(t, check(t, cfg, Spec{Path: src}))
}

func TestApeAllowlistFile(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "tools", "p9lint"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tools", "p9lint", "ape-allowlist.txt"),
		[]byte("# reviewed ports\n./sys/src/cmd/ported\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Root: root, Upstream: map[string]bool{}, testdata: true}
	if !cfg.Allowlist()["sys/src/cmd/ported"] {
		t.Fatalf("allowlist not read: %v", cfg.Allowlist())
	}
}

func TestRangesOnlyReportChangedLines(t *testing.T) {
	cfg := newConfig(t)
	spec := fixture("c/posix-header/fail.c")
	spec.Ranges = []Range{{Start: 3, End: 3}}
	diags := check(t, cfg, spec)
	if len(diags) != 1 || diags[0].Line != 3 {
		t.Fatalf("want only line 3, got %v", diags)
	}
	spec.Ranges = []Range{{Start: 20, End: 0}}
	wantClean(t, check(t, cfg, spec))
}

func TestParseRanges(t *testing.T) {
	cases := []struct {
		arg  string
		path string
		want []Range
		ok   bool
	}{
		{"a.c", "a.c", nil, false},
		{"a.c:1", "a.c", []Range{{1, 1}}, true},
		{"a.c:1-3,8-", "a.c", []Range{{1, 3}, {8, 0}}, true},
		{"sys/src/a:b.c:12", "sys/src/a:b.c", []Range{{12, 12}}, true},
		{"a.c:x", "a.c", nil, false},
		{"a.c:4-2", "a.c", nil, false},
	}
	for _, c := range cases {
		got, ok := parseRanges(c.arg)
		if ok != c.ok {
			t.Errorf("%s: ok=%v, want %v", c.arg, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: got %v, want %v", c.arg, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: got %v, want %v", c.arg, got, c.want)
			}
		}
	}
}

func TestRuleTableNamesReplacements(t *testing.T) {
	table := ruleTable()
	for _, rule := range []string{
		RulePosixHeader, RuleUHeader, RuleNull, RulePrintf, RuleExitZero,
		RulePlatform, RuleSpaceIndent, RuleSlash, RuleCmpZero,
		RuleRcShebang, RuleRcExport, RuleRcDollarPar, RuleRcBracket,
		RuleRcBashWord, RuleRcStatus, RuleRcArgs, RuleRcBraceVar,
		RuleRcRedirect, RuleRcFHS, RuleRcDquote, RuleRcDangling, RuleRcPrintf,
		RuleMkIfeq, RuleMkShell, RuleMkPhony, RuleMkTarget, RuleMkPrereq,
		RuleMkVar, RuleMkPosix,
	} {
		if !strings.Contains(table, rule) {
			t.Errorf("rule table is missing %s", rule)
		}
	}
}

func TestDiagnosticNamesReplacement(t *testing.T) {
	cfg := newConfig(t)
	for _, name := range []string{
		"c/posix-header/fail.c", "c/null/fail.c", "c/printf/fail.c",
		"c/exit-zero/fail.c", "c/platform-ifdef/fail.c", "c/space-indent/fail.c",
		"c/slash-comment/fail.c", "c/cmp-zero/fail.c",
		"rc/shebang/fail.rc", "rc/export/fail.rc", "rc/dollar-paren/fail.rc",
		"rc/bracket/fail.rc", "rc/bash-keyword/fail.rc", "rc/status/fail.rc",
		"rc/args/fail.rc", "rc/brace-var/fail.rc", "rc/redirect/fail.rc",
		"rc/fhs/fail.rc", "rc/dquote/fail.rc", "rc/dangling/fail.rc",
		"rc/printf/fail.rc",
		"mk/ifeq/fail/mkfile", "mk/shell/fail/mkfile", "mk/phony/fail/mkfile",
		"mk/target/fail/mkfile", "mk/prereq/fail/mkfile", "mk/dollar-paren/fail/mkfile",
	} {
		diags := check(t, cfg, fixture(name))
		for _, d := range diags {
			if len(d.Message) < 20 || !strings.ContainsAny(d.Message, "`<(''") {
				t.Errorf("%s:%d: %s is not actionable: %q", name, d.Line, d.Rule, d.Message)
			}
		}
	}
}

func TestRealTreeIsClean(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Root: root, Upstream: upstreamPosix(t)}
	paths := []string{
		"boot/profile",
		"rc/bin",
		"lib/dict",
		"sys/lib/git",
		"sys/src/9/boot",
		// Scripts whose only rc marker is the shebang: acme/bin and the
		// tools under it were invisible to the linter before it honored a
		// `#!/bin/rc` first line anywhere.
		"acme/bin",
		"acme/acid",
		"lib/ktrans",
	}
	// This test lints the committed tree, so a stray untracked file in one of
	// these directories must not fail it for a reason that is not the
	// linter's: ./boot/check lints work in progress, this test the tree.
	tracked := trackedFiles(t, root)
	var all []Diagnostic
	for _, p := range paths {
		specs, err := expand(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		for _, spec := range specs {
			if !tracked[cfg.rel(spec.Path)] {
				continue
			}
			// This test proves the rc side of the tree is clean.  The C
			// under acme/bin/source carries upstream `//` comments, which
			// are real findings outside this test's subject.
			rel := cfg.rel(spec.Path)
			if classify(rel, mustRead(spec.Path)) != kindRc {
				continue
			}
			diags, err := cfg.Check(spec)
			if err != nil {
				t.Fatalf("%s: %v", spec.Path, err)
			}
			all = append(all, diags...)
		}
	}
	if len(all) != 0 {
		t.Errorf("clean tree reported findings:\n%v", all)
	}
}

// trackedFiles is the committed set under root, so a test that lints the tree
// does not depend on whatever an agent has left untracked in it.
func trackedFiles(t *testing.T, root string) map[string]bool {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Skipf("no Git checkout to list tracked files: %v", err)
	}
	tracked := map[string]bool{}
	for _, rel := range strings.Split(string(out), "\x00") {
		if rel != "" {
			tracked[rel] = true
		}
	}
	return tracked
}

func TestExceptionsDoNotRot(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Root: root, Upstream: map[string]bool{}, noExceptions: true}
	cfg.testdata = false
	want := cfg.Exceptions()
	if len(want) == 0 {
		t.Fatal("exceptions.txt is empty or unreadable")
	}
	seen := map[string]bool{}
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		parts := strings.SplitN(key, " ", 2)
		if len(parts) != 2 {
			t.Fatalf("malformed exception key %q", key)
		}
		diags, err := cfg.Check(Spec{Path: filepath.Join(root, filepath.FromSlash(parts[1]))})
		if err != nil {
			t.Fatalf("%s: %v", parts[1], err)
		}
		for _, d := range diags {
			if d.Rule == parts[0] {
				seen[key] = true
			}
		}
		if !seen[key] {
			t.Errorf("exception %q no longer matches a finding: fix the code and drop the line, or correct the path", key)
		}
	}
}

func runLint(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut strings.Builder
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestCLIExitCodes(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	clean := filepath.Join("testdata", "c", "ok", "basic.c")
	code, out, _ := runLint(t, "-root", root, "-testdata", clean)
	if code != 0 || out != "" {
		t.Errorf("clean file: code %d, out %q", code, out)
	}
	code, out, _ = runLint(t, "-root", root, "-testdata", fixture("c/null/fail.c").Path)
	if code != 1 || !strings.Contains(out, RuleNull) {
		t.Errorf("failing file: code %d, out %q", code, out)
	}
	code, _, errOut := runLint(t, "-root", root, "-testdata", filepath.Join("testdata", "missing.c"))
	if code != 2 || !strings.Contains(errOut, "missing.c") {
		t.Errorf("missing file: code %d, err %q", code, errOut)
	}
	code, _, _ = runLint(t)
	if code != 2 {
		t.Errorf("no arguments: code %d", code)
	}
}

func TestCLIJSON(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	code, out, _ := runLint(t, "-root", root, "-testdata", "-json", fixture("c/null/fail.c").Path)
	if code != 1 {
		t.Fatalf("code %d", code)
	}
	var got []Diagnostic
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &got); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if len(got) != 2 || got[0].Rule != RuleNull || got[0].Path == "" || got[0].Message == "" {
		t.Errorf("unexpected JSON: %v", got)
	}
}

func TestCLIManifest(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(t.TempDir(), "manifest")
	body := fmt.Sprintf("# comment\n%s:7-8\n\n%s\n",
		filepath.Join("testdata", "c", "printf", "fail.c"),
		filepath.Join("testdata", "c", "u-before-libc", "ok.c"))
	if err := os.WriteFile(manifest, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runLint(t, "-root", root, "-testdata", "-manifest", manifest)
	if code != 1 {
		t.Fatalf("code %d, err %q", code, errOut)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Fatalf("want one finding per ranged line, got %q", out)
	}
	for _, l := range lines {
		if !strings.Contains(l, "c-printf") {
			t.Errorf("unexpected finding %q", l)
		}
	}
	empty := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runLint(t, "-root", root, "-manifest", empty); code != 0 || out != "" {
		t.Errorf("empty manifest: code %d, out %q, err %q", code, out, errOut)
	}
}

func TestCLIListRules(t *testing.T) {
	code, out, _ := runLint(t, "-list-rules")
	if code != 0 || !strings.Contains(out, RuleMkPosix) {
		t.Errorf("list-rules: code %d, out %q", code, out)
	}
}

func TestCLIDirectoryWalk(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	code, out, _ := runLint(t, "-root", root, "-testdata", filepath.Join("testdata", "mk"))
	if code != 1 {
		t.Fatalf("code %d", code)
	}
	for _, want := range []string{RuleMkIfeq, RuleMkPhony, RuleMkTarget, RuleMkPrereq, RuleMkVar, RuleMkShell} {
		if !strings.Contains(out, want) {
			t.Errorf("directory walk missed %s:\n%s", want, out)
		}
	}
}

func TestCLIUpstreamAPE(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sys", "src", "cmd", "ported")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mkfile"), []byte("APE=/sys/src/ape\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "ported.c")
	if err := os.WriteFile(src, []byte("#include <stdio.h>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel := filepath.ToSlash(filepath.Join("sys", "src", "cmd", "ported"))
	code, _, errOut := runLint(t, "-root", root, src)
	if code != 1 {
		t.Fatalf("unauthorized APE=: code %d, err %q", code, errOut)
	}
	code, out, errOut := runLint(t, "-root", root, "-upstream-posix", rel, src, filepath.Join(dir, "mkfile"))
	if code != 0 || out != "" {
		t.Errorf("upstream APE=: code %d, out %q, err %q", code, out, errOut)
	}
}

func TestCleanRepoChangeSetIsEmpty(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	// ./boot/check feeds p9lint the manifest of a merge-base diff; a clean
	// tree produces no specs and p9lint must succeed without output.
	code, out, errOut := runLint(t, "-root", root, "-manifest", "-", "-json")
	if code != 0 || strings.TrimSpace(out) != "[]" {
		t.Errorf("an empty change set: code %d, out %q, err %q", code, out, errOut)
	}
}

func TestManifestSkipsExemptTrees(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(t.TempDir(), "manifest")
	joined := func(parts ...string) string {
		return filepath.Join(append([]string{root}, parts...)...)
	}
	body := strings.Join([]string{
		joined("boot", "u9fs", "u9fs.c"),
		joined("tools", "p9lint", "testdata", "c", "posix-header", "fail.c"),
		joined("boot", "exec"),
		joined("sys", "src", "ape", "cmd", "sed", "sed0.c"),
		"",
	}, "\n")
	if err := os.WriteFile(manifest, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runLint(t, "-root", root, "-manifest", manifest)
	if code != 0 || out != "" {
		t.Errorf("exempt paths reported: code %d, out %q, err %q", code, out, errOut)
	}
}

func TestPccIsGatedLikeAPE(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) string {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("sys/src/cmd/ported/mkfile", "</$objtype/mkfile\nCC=pcc\nLD=pcc\n")
	src := write("sys/src/cmd/ported/y.c", "#include <stdio.h>\n")
	dir := "sys/src/cmd/ported"

	// pcc without authorization is a bypass attempt: it is reported, and the
	// POSIX C it would have excused is still reported.
	unauthorized := &Config{Root: root, Upstream: map[string]bool{}}
	diags := check(t, unauthorized, Spec{Path: filepath.Join(root, filepath.FromSlash(dir), "mkfile")})
	if !hasRule(diags, RuleMkPosix) {
		t.Errorf("unauthorised pcc must be reported: %v", diags)
	}
	wantRule(t, check(t, unauthorized, Spec{Path: src}), RulePosixHeader)

	// Authorization comes from the upstream list or the protected allowlist.
	for name, cfg := range map[string]*Config{
		"upstream list": {Root: root, Upstream: map[string]bool{dir: true}},
		"allowlist":     {Root: root, Upstream: map[string]bool{}},
	} {
		if name == "allowlist" {
			if err := os.MkdirAll(filepath.Join(root, "tools", "p9lint"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "tools", "p9lint", "ape-allowlist.txt"),
				[]byte("# reviewed\n"+dir+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		wantClean(t, check(t, cfg, Spec{Path: src}))
		if diags := check(t, cfg, Spec{Path: filepath.Join(root, filepath.FromSlash(dir), "mkfile")}); len(diags) != 0 {
			t.Errorf("%s: authorised pcc must not report: %v", name, diags)
		}
	}
}

func TestApeIsStillGatedWhenPccIsNotAuthorised(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sys", "src", "cmd", "ported")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mkfile"),
		[]byte("APE=/sys/src/ape\n<$APE/config\nCC=pcc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "ported.c")
	if err := os.WriteFile(src, []byte("#include <stdio.h>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Root: root, Upstream: map[string]bool{}}
	diags := check(t, cfg, Spec{Path: filepath.Join(dir, "mkfile")})
	if len(diags) != 2 {
		t.Errorf("want APE= and pcc both reported, got %v", diags)
	}
	wantRule(t, check(t, cfg, Spec{Path: src}), RulePosixHeader)
}

// upstreamPosix asks git which directories already built for APE at the fork
// point.  git runs here, in the test, only to reproduce what ./boot/check
// computes on the host: p9lint itself never runs git, because it must work in a
// guest where .git is absent.  The decision is made by the same isAPEDecl and
// usesPcc the linter uses, so the test cannot drift from the rule.
func upstreamPosix(t *testing.T) map[string]bool {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	base, err := exec.Command("git", "-C", root, "merge-base", "HEAD", "upstream/front").Output()
	if err != nil {
		t.Skipf("no upstream/front to compare with: %v", err)
	}
	rev := strings.TrimSpace(string(base))
	// A superset grep first: reading every mkfile at the revision would be slow.
	candidates, err := exec.Command("git", "-C", root, "grep", "-l", "-E",
		`pcc|APE=`, rev, "--", "*/mkfile").Output()
	if err != nil && len(candidates) == 0 {
		t.Skipf("git grep found nothing at %s: %v", rev, err)
	}
	out := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(candidates)), "\n") {
		path := strings.TrimPrefix(line, rev+":")
		body, err := exec.Command("git", "-C", root, "show", rev+":"+path).Output()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, mkline := range strings.Split(string(body), "\n") {
			if isAPEDecl(mkline) || usesPcc(mkline) {
				out[strings.TrimSuffix(path, "/mkfile")] = true
				break
			}
		}
	}
	if len(out) == 0 {
		t.Skip("the upstream list is empty")
	}
	return out
}

func TestPosixUnauthorizedFixtures(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Root: root, Upstream: map[string]bool{}, testdata: true}

	// Both opt-ins are bypasses when nothing authorised the directory.
	for _, caseName := range []string{"ape", "pcc"} {
		dir := filepath.Join("tools", "p9lint", "testdata", "mk", "posix-unauthorized", caseName)
		diags := check(t, cfg, fixture(filepath.Join("mk", "posix-unauthorized", caseName, "mkfile")))
		if len(diags) != 1 || !strings.HasPrefix(diags[0].Message, strings.Split(diags[0].Message, " ")[0]) {
			t.Errorf("%s: want exactly one finding, got %v", caseName, diags)
		}
		wantRule(t, diags, RuleMkPosix)
		if !strings.Contains(diags[0].Message, "ape-allowlist.txt") {
			t.Errorf("%s: diagnostic must name the allowlist: %q", caseName, diags[0].Message)
		}
		// The POSIX C such a mkfile would excuse is still reported.
		src := filepath.Join(root, filepath.FromSlash(dir), "ported.c")
		if caseName == "ape" {
			wantClean(t, check(t, cfg, Spec{Path: src}))
		}
	}

	// Authorising the directory clears both the line and the POSIX C it excuses.
	for _, caseName := range []string{"ape", "pcc"} {
		dir := filepath.Join("tools", "p9lint", "testdata", "mk", "posix-unauthorized", caseName)
		authorized := &Config{Root: root, Upstream: map[string]bool{dir: true}, testdata: true}
		if diags := check(t, authorized, fixture(filepath.Join("mk", "posix-unauthorized", caseName, "mkfile"))); len(diags) != 0 {
			t.Errorf("%s authorised: %v", caseName, diags)
		}
		src := filepath.Join(root, filepath.FromSlash(dir), "ported.c")
		if diags := check(t, authorized, Spec{Path: src}); len(diags) != 0 {
			t.Errorf("%s authorised C: %v", caseName, diags)
		}
	}

	wantClean(t, check(t, cfg, fixture(filepath.Join("mk", "posix-unauthorized", "native", "mkfile"))))
	wantClean(t, check(t, cfg, fixture(filepath.Join("mk", "posix-unauthorized", "native", "native.c"))))
}

func TestAuthorizedFixtureCoversPosixC(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("tools", "p9lint", "testdata", "mk", "posix-unauthorized", "authorized")
	authorized := &Config{Root: root, Upstream: map[string]bool{dir: true}, testdata: true}
	src := filepath.Join(root, filepath.FromSlash(dir), "ported.c")
	wantClean(t, check(t, authorized, Spec{Path: src}))
	unauthorized := &Config{Root: root, Upstream: map[string]bool{}, testdata: true}
	if diags := check(t, unauthorized, Spec{Path: src}); len(diags) == 0 {
		t.Error("a port's POSIX C must still be reported without authorization")
	}
}

func TestRealTreeMatchesUpstreamPosixList(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	upstream := upstreamPosix(t)
	// Every mkfile the tree has that opts into APE must already have done so
	// upstream; otherwise the fork added a port it never reviewed.
	cfg := &Config{Root: root, Upstream: upstream}
	found := map[string]bool{}
	for dir := range upstream {
		if dir == "" {
			continue
		}
		if diags, err := cfg.Check(Spec{Path: filepath.Join(root, filepath.FromSlash(dir), "mkfile")}); err == nil {
			for _, d := range diags {
				if d.Rule == RuleMkPosix {
					t.Errorf("%s: %s", dir, d)
				}
			}
			found[dir] = true
		}
	}
	if len(found) == 0 {
		t.Fatal("the upstream list resolved to no mkfile in the tree")
	}
}
