package main

import (
	"fmt"
	"path"
	"strings"
)

var gnuDirectives = []struct {
	name string
	rule string
	msg  string
}{
	{"ifeq", RuleMkIfeq, "ifeq is GNU make: mk has no conditional directives, so branch inside the recipe with rc's `if(...)`"},
	{"ifneq", RuleMkIfeq, "ifneq is GNU make: mk has no conditional directives, so branch inside the recipe with rc's `if(...)`"},
	{"else", RuleMkIfeq, "a bare `else` is GNU make: mk rules are unconditional, so branch inside the recipe with rc's `if(...)`"},
	{"endif", RuleMkIfeq, "endif is GNU make: mk has no conditional directives, so use an rc if(...) inside the recipe"},
	{"include", RuleMkIfeq, "GNU make's include is not mk syntax: textually include a fragment with `<$file` (mk(1), The mkfile)"},
	{"define", RuleMkIfeq, "define is GNU make: write an rc function inside the recipe instead"},
	{"export", RuleMkIfeq, "GNU make's export is not mk syntax: mk passes mk's environment to the recipe (mk(1), Environment)"},
	{".PHONY", RuleMkPhony, ".PHONY is GNU make: mark the target virtual with the V attribute, `target:V:` (mk(1), Attributes)"},
}

var gnuVars = []struct {
	token string
	rule  string
	msg   string
}{
	{"$(", RuleMkVar, "$(…) is GNU make: mk writes $var, or ${var:…} for a substitution (mk(1), Environment)"},
	{"$@", RuleMkTarget, "$@ is GNU make: mk names the targets in $target and the matched stem in $stem (mk(1))"},
	{"$<", RuleMkPrereq, "$< is GNU make: mk names the prerequisites in $prereq and the matched stem in $stem (mk(1))"},
	{"$^", RuleMkPrereq, "$^ is GNU make: mk names the prerequisites in $prereq (mk(1))"},
}

func lintMk(c *Config, file, rel string, src []byte) []Diagnostic {
	var out []Diagnostic
	add := func(line int, rule, msg string) {
		out = append(out, Diagnostic{Path: file, Line: line, Rule: rule, Message: msg})
	}
	for i, line := range strings.Split(string(src), "\n") {
		n := i + 1
		code := stripMkComments(line)
		trimmed := strings.TrimSpace(code)
		if trimmed == "" {
			continue
		}
		directive, rest := splitWord(trimmed)
		for _, g := range gnuDirectives {
			if directive != g.name {
				continue
			}
			if g.name == "else" && len(rest) > 0 && rest[0] == '=' {
				continue // an rc variable assignment, not a directive
			}
			add(n, g.rule, g.msg)
			break
		}
		// A recipe is rc, so a `$(…)` inside '…' is a literal, not GNU make.
		bare := stripQuotes(code)
		if strings.Contains(bare, "$(shell") || strings.Contains(bare, "${shell") {
			add(n, RuleMkShell, "$(shell …) is GNU make: run the command with `` `{cmd} `` in the recipe or assignment (mk(1))")
			continue
		}
		for _, v := range gnuVars {
			if strings.Contains(bare, v.token) {
				add(n, v.rule, v.msg)
				break
			}
		}
	}

	// A directory may build POSIX C only if it already did upstream or a reviewer
	// added it to the allowlist; the diagnostic names both escapes so an agent
	// cannot silence its own findings by writing APE= or CC=pcc.
	if dir := path.Dir(rel); !c.authorized(dir) {
		decl := c.posixDecl(dir)
		if decl.ape {
			add(decl.apeLine, RuleMkPosix, fmt.Sprintf("APE= in %s/mkfile is not authorised: this is native Plan 9 code, so write native C; a reviewed port must be added to tools/p9lint/ape-allowlist.txt", dir))
		}
		if decl.pcc {
			add(decl.pccLine, RuleMkPosix, fmt.Sprintf("pcc in %s/mkfile is not authorised: pcc is the APE/POSIX compiler, so write native C with $CC; a reviewed port must be added to tools/p9lint/ape-allowlist.txt", dir))
		}
	}
	return out
}

// stripMkComments drops mk's unquoted `#` comments; mk quotes with single
// quotes only, so a `#` inside '…' stays.
func stripMkComments(line string) string {
	quoted := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\'':
			quoted = !quoted
		case '#':
			if !quoted {
				return line[:i]
			}
		}
	}
	return line
}

// stripQuotes drops rc's single-quoted literals, in which mk syntax does not
// apply: a recipe is an rc program and `'$(DD)'` there is data.
func stripQuotes(line string) string {
	var b strings.Builder
	quoted := false
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\'':
			if quoted && i+1 < len(line) && line[i+1] == '\'' {
				i++
				continue
			}
			quoted = !quoted
		case quoted:
		default:
			b.WriteByte(line[i])
		}
	}
	return b.String()
}

func splitWord(s string) (string, string) {
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' || s[i] == ':' || s[i] == '=' {
			return s[:i], s[i:]
		}
	}
	return s, ""
}
