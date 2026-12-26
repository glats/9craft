package main

import (
	"fmt"
	"strings"
)

type cTok struct {
	text string
	line int
}

type cDirective struct {
	line int
	text string
}

type cSource struct {
	toks        []cTok
	directives  []cDirective
	slashLines  []int
	commentLine map[int]bool
}

var cPunct = []string{
	"==", "!=", "<=", ">=", "&&", "||", "->", "++", "--",
	"<<", ">>", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=",
}

func lexC(src []byte) *cSource {
	s := &cSource{commentLine: map[int]bool{}}
	line := 1
	atLineStart := true
	for i := 0; i < len(src); {
		c := src[i]
		if c == '\n' {
			line++
			atLineStart = true
			i++
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '*' {
			s.commentLine[line] = true
			i += 2
			for i < len(src) && !(src[i] == '*' && i+1 < len(src) && src[i+1] == '/') {
				if src[i] == '\n' {
					line++
					s.commentLine[line] = true
				}
				i++
			}
			if i < len(src) {
				i += 2
			}
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '/' {
			s.slashLines = append(s.slashLines, line)
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		}
		if c == '#' && atLineStart {
			start := i
			for i < len(src) && src[i] != '\n' {
				if src[i] == '\\' && i+1 < len(src) && src[i+1] == '\n' {
					s.commentLine[line] = true
					line++
					i += 2
					continue
				}
				i++
			}
			text := strings.TrimSpace(strings.ReplaceAll(string(src[start:i]), "\\\n", " "))
			s.directives = append(s.directives, cDirective{line: line, text: text})
			continue
		}
		atLineStart = false
		if c == '"' || c == '\'' {
			quote := c
			startLine := line
			i++
			for i < len(src) {
				if src[i] == '\\' && i+1 < len(src) {
					if src[i+1] == '\n' {
						line++
					}
					i += 2
					continue
				}
				if src[i] == quote {
					i++
					break
				}
				if src[i] == '\n' {
					line++
				}
				i++
			}
			_ = startLine
			continue
		}
		if isIdentStart(c) {
			start := i
			for i < len(src) && isIdentPart(src[i]) {
				i++
			}
			s.toks = append(s.toks, cTok{text: string(src[start:i]), line: line})
			continue
		}
		if c >= '0' && c <= '9' {
			start := i
			for i < len(src) && (isIdentPart(src[i]) || src[i] == '.') {
				if src[i] == '.' && i+1 < len(src) && src[i+1] == '.' {
					break
				}
				i++
			}
			s.toks = append(s.toks, cTok{text: string(src[start:i]), line: line})
			continue
		}
		matched := false
		if i+1 < len(src) {
			two := string(src[i : i+2])
			for _, p := range cPunct {
				if two == p {
					s.toks = append(s.toks, cTok{text: p, line: line})
					i += 2
					matched = true
					break
				}
			}
		}
		if matched {
			continue
		}
		s.toks = append(s.toks, cTok{text: string(c), line: line})
		i++
	}
	return s
}

func isIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || c >= '0' && c <= '9'
}

type posixHeader struct {
	header string
	use    string
}

var posixHeaders = []posixHeader{
	{"stdio.h", "use <u.h> and <libc.h>: print(2)/fprint(2)/snprint(2), and the error path is sysfatal(2)"},
	{"stdlib.h", "use <u.h> and <libc.h>: malloc(2), free(2) and atexitdont(2) live there"},
	{"unistd.h", "use <u.h> and <libc.h>: read(2)/write(2)/rfork(2) are native"},
	{"pthread.h", "Plan 9 uses the thread(2) library (<thread.h>) or rfork(2)"},
	{"sys/epoll.h", "Plan 9 has no epoll: block on the /net channel with alt(2) from <thread.h>"},
	{"errno.h", "Plan 9 reports errors as strings: %r, errstr(2) and sysfatal(\"%r\")"},
	{"stdbool.h", "Plan 9 C has no bool: use int, following TRUE/FALSE style of the file you edit"},
	{"stdint.h", "use Plan 9's fixed types from <u.h>: uchar, ushort, ulong, uvlong, vlong"},
}

var cCmpFuncs = map[string]bool{
	"strcmp": true, "strncmp": true, "cistrcmp": true, "cistrncmp": true,
	"memcmp": true, "runestrcmp": true, "runestrncmp": true,
}

// perror(2) is native Plan 9 libc, so it is not in this set: only the
// stdio-only names are rejected.
var printfFuncs = map[string]bool{
	"printf": true, "fprintf": true, "sprintf": true,
	"vprintf": true, "vfprintf": true, "vsprintf": true,
}

func lintC(c *Config, file, rel string, src []byte) []Diagnostic {
	kernel := strings.HasPrefix(rel, "sys/src/9/")
	s := lexC(src)
	var out []Diagnostic
	add := func(line int, rule, msg string) {
		out = append(out, Diagnostic{Path: file, Line: line, Rule: rule, Message: msg})
	}

	seenU := false
	for _, d := range s.directives {
		if inc, ok := includeTarget(d.text); ok {
			for _, h := range posixHeaders {
				if inc == h.header {
					add(d.line, RulePosixHeader, "<"+inc+"> is a POSIX/APE header: "+h.use)
				}
			}
			switch inc {
			case "u.h":
				seenU = true
			case "libc.h":
				if !seenU {
					add(d.line, RuleUHeader, "include <u.h> before <libc.h>: u.h defines the base types libc.h uses")
				}
			}
		}
		if guard, ok := conditionalGuard(d.text); ok {
			add(d.line, RulePlatform, fmt.Sprintf("`#%s %s` branches on a host OS: this tree targets Plan 9 only, so delete the branch and keep the Plan 9 path", guard.kind, guard.macro))
		}
	}

	for _, line := range s.slashLines {
		add(line, RuleSlash, "// is not Plan 9 C (style(6)): use /* */, or drop the comment")
	}

	for i, raw := range strings.Split(string(src), "\n") {
		n := i + 1
		spaces := 0
		for spaces < len(raw) && raw[spaces] == ' ' {
			spaces++
		}
		// A single space is how Plan 9 C aligns a goto label or a data
		// continuation, which style(6) allows; a tab stop's worth of spaces is
		// an expanded tab.
		if spaces < 4 || s.commentLine[n] {
			continue
		}
		rest := raw[spaces:]
		if rest == "" || rest[0] == '\t' || isLabel(rest) {
			continue
		}
		add(n, RuleSpaceIndent, fmt.Sprintf("indent with tabs: this line starts with %d spaces where style(6) forbids `tabs expanded to spaces`", spaces))
	}

	toks := s.toks
	for i, t := range toks {
		switch {
		case t.text == "NULL":
			add(t.line, RuleNull, "use nil for the null pointer (<u.h> defines it as ((void*)0))")
		case printfFuncs[t.text] && nextIs(toks, i, "("):
			add(t.line, RulePrintf, fmt.Sprintf("%s is a UNIX/APE function: use print(2)/fprint(2)/snprint(2), and sysfatal(\"prefix: %%r\") for errors", t.text))
		case t.text == "exit" && !kernel && nextIs(toks, i, "(") && nextIs(toks, i+1, "0") && nextIs(toks, i+2, ")"):
			add(t.line, RuleExitZero, "exit(0) hides the status model: use exits(0) for success and sysfatal(2) for failure")
		case cCmpFuncs[t.text] && nextIs(toks, i, "("):
			if cmpUsedAsBool(toks, i) {
				add(t.line, RuleCmpZero, fmt.Sprintf("the result of %s is used as a boolean: compare it explicitly with == 0 or != 0 (style(6))", t.text))
			}
		}
	}
	return out
}

// isLabel reports a goto label, which Plan 9 C leaves near column zero.
func isLabel(rest string) bool {
	colon := strings.IndexByte(rest, ':')
	if colon <= 0 {
		return false
	}
	for i := 0; i < colon; i++ {
		if !isIdentPart(rest[i]) {
			return false
		}
	}
	return true
}

func nextIs(toks []cTok, i int, text string) bool {
	return i+1 < len(toks) && toks[i+1].text == text
}

func includeTarget(directive string) (string, bool) {
	rest := strings.TrimSpace(strings.TrimPrefix(directive, "#"))
	if !strings.HasPrefix(rest, "include") {
		return "", false
	}
	rest = strings.TrimSpace(rest[len("include"):])
	if !strings.HasPrefix(rest, "<") {
		return "", false
	}
	end := strings.Index(rest, ">")
	if end < 0 {
		return "", false
	}
	return strings.TrimSpace(rest[1:end]), true
}

type platformGuard struct {
	kind  string
	macro string
}

var platformMacros = []string{"__linux__", "__APPLE__", "__MACH__", "__FreeBSD__", "__OpenBSD__", "__NetBSD__", "_WIN32", "__unix__", "__CYGWIN__"}

func conditionalGuard(directive string) (platformGuard, bool) {
	rest := strings.TrimSpace(strings.TrimPrefix(directive, "#"))
	kind := ""
	for _, k := range []string{"ifdef", "ifndef", "if", "elif"} {
		if strings.HasPrefix(rest, k) && (len(rest) == len(k) || !isIdentPart(rest[len(k)])) {
			kind = k
			rest = rest[len(k):]
			break
		}
	}
	if kind == "" {
		return platformGuard{}, false
	}
	for _, m := range platformMacros {
		if strings.Contains(rest, m) {
			return platformGuard{kind: kind, macro: m}, true
		}
	}
	return platformGuard{}, false
}

func cmpUsedAsBool(toks []cTok, i int) bool {
	end := callEnd(toks, i)
	if end < 0 {
		return false
	}
	if end+1 < len(toks) {
		switch toks[end+1].text {
		case "==", "!=", "<", ">", "<=", ">=":
			return false
		case "&&", "||":
			return true
		}
	}
	if i > 0 {
		switch toks[i-1].text {
		case "&&", "||":
			return true
		case "!":
			// style(6) names !strcmp as the form to avoid.
			return true
		case "==", "!=", "<", ">", "<=", ">=":
			// An explicit comparison, whether written 0 == strcmp(…) or
			// strcmp(…) == 0.
			return false
		}
	}
	depth := 0
	for j := i - 1; j >= 0; j-- {
		switch toks[j].text {
		case ")":
			depth++
		case "(":
			if depth > 0 {
				depth--
				continue
			}
			if j > 0 {
				switch toks[j-1].text {
				case "if", "while", "for":
					return true
				}
			}
			return false
		}
	}
	return false
}

func callEnd(toks []cTok, i int) int {
	if i+1 >= len(toks) || toks[i+1].text != "(" {
		return -1
	}
	depth := 0
	for j := i + 1; j < len(toks); j++ {
		switch toks[j].text {
		case "(":
			depth++
		case ")":
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}
