package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const usage = `usage: p9lint [flags] [path[:ranges] ...]

Lint Plan 9 C, rc and mkfile sources for UNIX/POSIX/GNU habits.
A path is a file or a directory (walked).  It may carry line ranges as
path:START-END[,START-END ...][,START-]; only lines inside the ranges are
reported, and a path without ranges is linted whole.

Flags:
  -root dir           repository root for exemptions and mkfile lookups (default ".")
  -upstream-posix d   comma-separated directories that already built for APE
                      upstream (declared APE= or used pcc at git merge-base)
  -manifest file      read path[:ranges] specs from file ("-" for stdin)
  -json               emit diagnostics as a JSON array
  -list-rules         print every rule with the Plan 9 replacement it names
  -testdata           lint tools/p9lint/testdata (exempt by default)
  -no-exceptions      report findings listed in tools/p9lint/exceptions.txt too

Exit status: 0 clean, 1 findings, 2 usage or I/O error.
`

type dirList []string

func (a *dirList) String() string { return strings.Join(*a, ",") }

func (a *dirList) Set(v string) error {
	for _, d := range strings.Split(v, ",") {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		*a = append(*a, cleanRel(d))
	}
	return nil
}

func cleanRel(p string) string {
	p = filepath.ToSlash(p)
	p = strings.TrimPrefix(p, "./")
	return path.Clean(p)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("p9lint", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	root := flags.String("root", ".", "repository root for exemptions and APE= lookups")
	var upstream dirList
	flags.Var(&upstream, "upstream-posix", "comma-separated directories that already built for APE upstream")
	manifest := flags.String("manifest", "", `read path[:ranges] specs from a file ("-" for stdin)`)
	asJSON := flags.Bool("json", false, "emit diagnostics as a JSON array")
	listRules := flags.Bool("list-rules", false, "print the rule table")
	testdata := flags.Bool("testdata", false, "lint the testdata fixtures too")
	noExceptions := flags.Bool("no-exceptions", false, "report findings listed in exceptions.txt too")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *listRules {
		fmt.Fprint(stdout, ruleTable())
		return 0
	}

	cfg := &Config{Root: *root, Upstream: map[string]bool{}, testdata: *testdata, noExceptions: *noExceptions}
	for _, d := range upstream {
		cfg.Upstream[d] = true
	}

	var specs []Spec
	for _, arg := range flags.Args() {
		expanded, err := expand(arg)
		if err != nil {
			fmt.Fprintf(stderr, "p9lint: %v\n", err)
			return 2
		}
		specs = append(specs, expanded...)
	}
	if *manifest != "" {
		r := io.Reader(os.Stdin)
		if *manifest != "-" {
			f, err := os.Open(*manifest)
			if err != nil {
				fmt.Fprintf(stderr, "p9lint: %v\n", err)
				return 2
			}
			defer f.Close()
			r = f
		}
		listed, err := readManifest(r)
		if err != nil {
			fmt.Fprintf(stderr, "p9lint: %v\n", err)
			return 2
		}
		specs = append(specs, listed...)
	}
	if len(specs) == 0 {
		// An empty manifest is how ./boot/check says "nothing changed".
		if *manifest != "" {
			fmtFprintEmpty(stdout, *asJSON)
			return 0
		}
		fmt.Fprint(stderr, usage)
		return 2
	}

	var diags []Diagnostic
	broken := false
	for _, spec := range specs {
		found, err := cfg.Check(spec)
		if err != nil {
			fmt.Fprintf(stderr, "p9lint: %s: %v\n", spec.Path, err)
			broken = true
			continue
		}
		diags = append(diags, found...)
	}
	if broken {
		return 2
	}
	if *asJSON {
		if diags == nil {
			diags = []Diagnostic{}
		}
		out, err := json.MarshalIndent(diags, "", "\t")
		if err != nil {
			fmt.Fprintf(stderr, "p9lint: %v\n", err)
			return 2
		}
		fmt.Fprintf(stdout, "%s\n", out)
	} else {
		for _, d := range diags {
			fmt.Fprintln(stdout, d.String())
		}
	}
	if len(diags) > 0 {
		return 1
	}
	return 0
}

func fmtFprintEmpty(stdout io.Writer, asJSON bool) {
	if asJSON {
		fmt.Fprintln(stdout, "[]")
	}
}

func expand(arg string) ([]Spec, error) {
	specs, err := readSpec(arg)
	if err != nil {
		return nil, err
	}
	var out []Spec
	for _, spec := range specs {
		info, err := os.Stat(spec.Path)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			out = append(out, spec)
			continue
		}
		err = filepath.WalkDir(spec.Path, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if looksLintable(p) {
				out = append(out, Spec{Path: p})
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func looksLintable(p string) bool {
	switch path.Ext(p) {
	case ".c", ".h", ".rc", ".mk":
		return true
	}
	switch path.Base(p) {
	case "mkfile", "mkone", "mkmany":
		return true
	}
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 2)
	if _, err := io.ReadFull(f, head); err != nil {
		return false
	}
	return string(head) == "#!"
}

func readManifest(r io.Reader) ([]Spec, error) {
	var out []Spec
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		specs, err := readSpec(line)
		if err != nil {
			return nil, err
		}
		for _, spec := range specs {
			// A diff lists deleted files too; a path that is gone has nothing
			// to lint, unlike a path the user names on the command line.
			if _, err := os.Stat(spec.Path); os.IsNotExist(err) {
				continue
			}
			out = append(out, spec)
		}
	}
	return out, sc.Err()
}

func readSpec(arg string) ([]Spec, error) {
	if arg == "" {
		return nil, fmt.Errorf("empty path")
	}
	if ranges, ok := parseRanges(arg); ok {
		return []Spec{{Path: arg[:strings.LastIndexByte(arg, ':')], Ranges: ranges}}, nil
	}
	return []Spec{{Path: arg}}, nil
}

func parseRanges(arg string) ([]Range, bool) {
	i := strings.LastIndexByte(arg, ':')
	if i <= 0 || i == len(arg)-1 {
		return nil, false
	}
	var ranges []Range
	for _, part := range strings.Split(arg[i+1:], ",") {
		start, end, ok := parseRange(strings.TrimSpace(part))
		if !ok {
			return nil, false
		}
		ranges = append(ranges, Range{Start: start, End: end})
	}
	return ranges, true
}

func parseRange(part string) (int, int, bool) {
	dash := strings.IndexByte(part, '-')
	if dash < 0 {
		n, ok := atoi(part)
		if !ok {
			return 0, 0, false
		}
		return n, n, true
	}
	start, ok := atoi(part[:dash])
	if !ok {
		return 0, 0, false
	}
	if part[dash+1:] == "" {
		return start, 0, true
	}
	end, ok := atoi(part[dash+1:])
	if !ok || end < start {
		return 0, 0, false
	}
	return start, end, true
}

func atoi(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	if n < 1 {
		return 0, false
	}
	return n, true
}

func ruleTable() string {
	rows := [][3]string{
		{RulePosixHeader, "C", "POSIX headers are absent here: <u.h> + <libc.h>, print(2), sysfatal(2)"},
		{RuleUHeader, "C", "<u.h> before <libc.h>"},
		{RuleNull, "C", "nil"},
		{RulePrintf, "C", "print(2)/fprint(2)/snprint(2); sysfatal(2) for errors (perror(2) is native)"},
		{RuleExitZero, "C", "exits(0), sysfatal(2); kernel exit(int) is a different function"},
		{RulePlatform, "C", "delete the branch: this tree targets Plan 9 only"},
		{RuleSpaceIndent, "C", "tabs (style(6): no tabs expanded to spaces)"},
		{RuleSlash, "C", "/* */ (style(6))"},
		{RuleCmpZero, "C", "explicit == 0 / != 0 on strcmp and memcmp (style(6))"},
		{RuleRcShebang, "rc", "#!/bin/rc first line"},
		{RuleRcExport, "rc", "NAME=value; fn export (rc/bin/inst/defs) publishes already-set names"},
		{RuleRcDollarPar, "rc", "`{cmd} for command output"},
		{RuleRcBracket, "rc", "if(~ $x y) or if(test -f $f)"},
		{RuleRcBashWord, "rc", "fn, if, for, while, switch"},
		{RuleRcStatus, "rc", "$status"},
		{RuleRcArgs, "rc", "$*"},
		{RuleRcBraceVar, "rc", "$var"},
		{RuleRcRedirect, "rc", ">[2=1]"},
		{RuleRcFHS, "rc", "/lib, /sys/lib, /rc/bin"},
		{RuleRcDquote, "rc", "'literal', $\"var, $#var or {block}"},
		{RuleMkIfeq, "mkfile", "rc if( … ) inside the recipe; <$file to include"},
		{RuleMkShell, "mkfile", "`{cmd} in a recipe or assignment"},
		{RuleMkPhony, "mkfile", "target:V:"},
		{RuleMkTarget, "mkfile", "$target / $stem"},
		{RuleMkPrereq, "mkfile", "$prereq / $stem"},
		{RuleMkVar, "mkfile", "$var or ${var:…} (mk(1), Environment)"},
		{RuleMkPosix, "mkfile", "native C, or tools/p9lint/ape-allowlist.txt for a reviewed port"},
	}
	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "%-18s %-7s %s\n", r[0], r[1], r[2])
	}
	return b.String()
}

func (c *Config) Allowlist() map[string]bool {
	if c.allowlist != nil {
		return c.allowlist
	}
	out := map[string]bool{}
	data, err := os.ReadFile(filepath.Join(c.Root, "tools", "p9lint", "ape-allowlist.txt"))
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			out[cleanRel(line)] = true
		}
	}
	c.allowlist = out
	return out
}
