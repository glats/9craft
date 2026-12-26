package main

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type rcTok struct {
	text   string
	line   int
	quoted bool
}

type rcScan struct {
	toks    []rcTok
	dquote  []int
	redir   []int
	brace   []int
	cmdsub  []int
	status  []int
	arglist []int
	dangl   []int
	cont    map[int]bool
	hasbang bool
}

var unixShells = map[string]bool{
	"/bin/sh": true, "/bin/bash": true, "/bin/dash": true, "/bin/ksh": true,
	"/bin/zsh": true, "/bin/csh": true, "/bin/ash": true, "/bin/tcsh": true,
}

var rcBashKeywords = map[string]string{
	"then":     "rc has no then: write `if(test -f $f){ … }` or put the body on the following line",
	"fi":       "rc has no fi: an if block ends with `}`",
	"done":     "rc has no done: a `for(…)` block ends with `}`",
	"esac":     "rc has no esac: use `switch($x){ case … }` (rc(1))",
	"elif":     "rc has no elif: nest `if not if(…)` or use a switch",
	"function": "rc declares functions as `fn name { … }`",
	"local":    "rc variables are global: assign inside the function, or open a nested `{}` block with a file descriptor",
	"readonly": "rc has no readonly variables",
	"unset":    "rc has no unset: assign the empty list `x=()`",
	"do":       "rc has no do: `for(i in $list){ … }`",
	"select":   "rc has no select: use a switch or a menu loop",
	"source":   "rc has no source: load a file with `. file` (rc(1))",
	"alias":    "rc has no alias: declare `fn name { … }` instead",
	"trap":     "rc signals are handled by `fn sigterm { … }` (notify(2))",
}

func unixShell(src []byte) (string, bool) {
	sh := shebang(src)
	if unixShells[sh] {
		return sh, true
	}
	return "", false
}

func lintRc(c *Config, file, rel string, src []byte, mode fs.FileMode) []Diagnostic {
	var out []Diagnostic
	add := func(line int, rule, msg string) {
		out = append(out, Diagnostic{Path: file, Line: line, Rule: rule, Message: msg})
	}
	s := lexRc(src)

	if shell, ok := unixShell(src); ok {
		add(1, RuleRcShebang, fmt.Sprintf("%s is a UNIX shell: Plan 9 scripts start with #!/bin/rc (rc(1))", shell))
	} else if !s.hasbang && mode&0o111 != 0 && !c.sourced(rel) {
		add(1, RuleRcShebang, "executable rc script without a #!/bin/rc first line: rc(1) only runs a script through its `#!` interpreter line")
	}

	for _, line := range s.dquote {
		add(line, RuleRcDquote, `" does not quote in rc: use 'single quotes' for a literal, $"var to quote a variable's value, and {…} for a block`)
	}
	for _, line := range s.redir {
		add(line, RuleRcRedirect, ">& is bourne syntax: rc redirects per descriptor as `cmd >[2=1]` (rc(1), I/O Redirections)")
	}
	for _, line := range s.brace {
		add(line, RuleRcBraceVar, "${var} is not rc: write $var (`${var:…}` exists only in mk syntax)")
	}
	for _, line := range s.cmdsub {
		add(line, RuleRcDollarPar, "$(…) is bourne command substitution: rc runs a command with `{cmd} (rc(1), Command substitution)")
	}
	for _, line := range s.status {
		add(line, RuleRcStatus, "`$?` is bourne: rc leaves the wait message in `$status`, so test `if(! ~ $status '')`")
	}
	for _, line := range s.arglist {
		add(line, RuleRcArgs, "`$@` is bourne: rc calls the argument list `$*`, and `$#*` counts it")
	}
	for _, line := range s.dangl {
		add(line, RuleRcDangling, "the file ends on a dangling `|`, `&&`, `||`, `^`, `>` or `\\`: rc reads the following `}` as the next word, so this is a syntax error only `rc` reports (rc(1), Grammar)")
	}

	locally := declaredFns(src)
	cmdStart := true
	wordLine := -1
	for i, t := range s.toks {
		if t.quoted {
			cmdStart = false
			wordLine = t.line
			continue
		}
		assign := i+1 < len(s.toks) && s.toks[i+1].text == "="
		first := cmdStart || (t.line != wordLine && !s.cont[t.line])
		wordLine = t.line
		if first && !assign && !locally[t.text] {
			switch {
			case t.text == "[" || t.text == "[[":
				add(t.line, RuleRcBracket, fmt.Sprintf("%s is a bourne test: use `if(~ $x y)` for strings and `if(test -f $f)` for files (rc(1))", t.text))
				cmdStart = false
				continue
			case rcBashKeywords[t.text] != "":
				add(t.line, RuleRcBashWord, fmt.Sprintf("`%s` is bourne syntax: %s", t.text, rcBashKeywords[t.text]))
				cmdStart = false
				continue
			case t.text == "printf":
				add(t.line, RuleRcPrintf, "printf is not a command here: rc has no printf, so print with `echo` (`echo -n` for no trailing newline), or run `awk '{printf …}'` when a format is needed")
			}
		}
		if assign {
			cmdStart = false
			continue
		}
		switch t.text {
		case ";", "&", "&&", "||", "|", "^", "{", "}", "!", "if", "for", "while", "not", "else", "@":
			cmdStart = true
		default:
			cmdStart = false
		}
	}

	for i, line := range strings.Split(string(src), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		for _, p := range []string{"/etc/", "/usr/local/", "/var/log/"} {
			if strings.Contains(line, p) {
				add(i+1, RuleRcFHS, fmt.Sprintf("%s is an FHS path: configuration lives in /lib or /sys/lib, commands in /rc/bin (namespace(4))", p))
			}
		}
	}
	for _, line := range exportAssigns(src) {
		add(line, RuleRcExport, "rc has no `export NAME=value`: assign NAME=value, then pass the names to `fn export` to publish them (rc/bin/inst/defs)")
	}
	return out
}

// declaredFns collects names bound by `fn name {`, because rc happily lets a
// function be called then, fi or select, and such a name is not a bashism.
func declaredFns(src []byte) map[string]bool {
	out := map[string]bool{}
	fields := strings.Fields(string(src))
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] == "fn" {
			name := strings.TrimSuffix(fields[i+1], "{")
			if name != "" && name != "{" {
				out[name] = true
			}
		}
	}
	return out
}

func exportAssigns(src []byte) []int {
	var lines []int
	for i, line := range strings.Split(string(src), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") {
			continue
		}
		fields := strings.Fields(t)
		if len(fields) < 2 || fields[0] != "export" {
			continue
		}
		for _, f := range fields[1:] {
			eq := strings.IndexByte(f, '=')
			if eq > 0 && !strings.ContainsAny(f[:eq], "$'\"`()") {
				lines = append(lines, i+1)
				break
			}
		}
	}
	return lines
}

func lexRc(src []byte) rcScan {
	s := rcScan{cont: map[int]bool{}}
	head := strings.TrimSpace(firstLine(src))
	s.hasbang = strings.HasPrefix(head, "#!")
	line := 1
	atWordStart := true
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\n':
			line++
			atWordStart = true
			i++
		case c == ' ' || c == '\t' || c == '\r':
			atWordStart = true
			i++
		case c == '#' && atWordStart:
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '\\' && i+1 < len(src) && src[i+1] == '\n':
			// The escaped newline joins two source lines into one simple
			// command, so the next line does not begin in command position.
			line++
			s.cont[line] = true
			i += 2
			atWordStart = true
		case c == '\'':
			start := line
			i++
			for i < len(src) {
				if src[i] == '\'' {
					if i+1 < len(src) && src[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				if src[i] == '\n' {
					line++
				}
				i++
			}
			s.toks = append(s.toks, rcTok{text: "'", line: start, quoted: true})
			atWordStart = false
		case c == '"' && atWordStart:
			quoted, end := rcDquoteRegion(src, i)
			if quoted {
				s.dquote = append(s.dquote, line)
			}
			i = end
			atWordStart = false
		case c == '"':
			i++
		case c == '$':
			switch {
			case i+1 < len(src) && src[i+1] == '?':
				s.status = append(s.status, line)
				i += 2
			case i+1 < len(src) && src[i+1] == '@':
				s.arglist = append(s.arglist, line)
				i += 2
			case i+1 < len(src) && src[i+1] == '"':
				i += 2
			case i+1 < len(src) && src[i+1] == '{':
				s.brace = append(s.brace, line)
				i++
			case i+1 < len(src) && src[i+1] == '(':
				s.cmdsub = append(s.cmdsub, line)
				i += 2
			default:
				i++
			}
			atWordStart = false
		case c == '<' && i+1 < len(src) && src[i+1] == '<':
			end, ok := rcHeredoc(src, i)
			if !ok {
				i++
				atWordStart = false
				continue
			}
			line += strings.Count(string(src[i:end]), "\n")
			i = end
			atWordStart = true
		case c == '>' || c == '<':
			j := i + 1
			if j < len(src) && src[j] == '&' {
				s.redir = append(s.redir, line)
				i = j + 1
				atWordStart = true
				break
			}
			for j < len(src) && src[j] >= '0' && src[j] <= '9' {
				j++
			}
			if j < len(src) && src[j] == '&' {
				s.redir = append(s.redir, line)
				i = j + 1
				atWordStart = true
				break
			}
			i = j
			atWordStart = true
		case strings.IndexByte(";&|^=(){}", c) >= 0:
			s.toks = append(s.toks, rcTok{text: string(c), line: line})
			i++
			atWordStart = true
		default:
			start := i
			for i < len(src) && strings.IndexByte("\n \t#;&|^$=`'{}()<>", src[i]) < 0 {
				i++
			}
			if i == start {
				i++
				continue
			}
			s.toks = append(s.toks, rcTok{text: string(src[start:i]), line: line})
			atWordStart = false
		}
	}
	if line, ok := danglingTail(src); ok {
		s.dangl = append(s.dangl, line)
	}
	return s
}

// danglingTail reports the line where the file ends on an operator that needs a
// command after it.  rc joins the line to whatever follows, and when the file is
// embedded in a function the closing brace becomes the next word, so the parse
// succeeds and the defect only shows as a runtime syntax error.  Checking the
// last significant byte catches it without relying on the parser.
func danglingTail(src []byte) (int, bool) {
	i := len(src)
	for i > 0 && (src[i-1] == '\n' || src[i-1] == ' ' || src[i-1] == '\t' || src[i-1] == '\r') {
		i--
	}
	// A trailing comment ends the last statement safely: only its own line
	// matters, and a `#` before any operator makes that operator part of it.
	for j := i; j > 0; j-- {
		if src[j-1] != '\n' {
			continue
		}
		candidate := src[j:i]
		if strings.HasPrefix(strings.TrimSpace(string(candidate)), "#") {
			return 0, false
		}
		break
	}
	for i > 0 && (src[i-1] == '\n' || src[i-1] == ' ' || src[i-1] == '\t' || src[i-1] == '\r') {
		i--
	}
	if i == 0 {
		return 0, false
	}
	line := 1 + strings.Count(string(src[:i]), "\n")
	switch {
	case src[i-1] == '\\':
		return line, true
	case src[i-1] == '|':
		return line, true
	case src[i-1] == '^':
		return line, true
	case src[i-1] == '>':
		return line, true
	case i >= 2 && src[i-1] == '&' && src[i-2] == '&':
		return line, true
	}
	return 0, false
}

// rcDquoteRegion reports whether the `"` at start is bourne quoting rather
// than the literal character rc reads.  rc quotes with ', gives a double quote
// meaning only after $, and treats it elsewhere as data, so a region that
// encloses white space shows the author expected a real shell.
func rcDquoteRegion(src []byte, start int) (bool, int) {
	j := start + 1
	space := false
	for j < len(src) && src[j] != '\n' {
		if src[j] == '"' {
			return space, j + 1
		}
		if src[j] == '\'' {
			for j < len(src) && src[j] != '\'' && src[j] != '\n' {
				j++
			}
			j++
			continue
		}
		if src[j] == ' ' || src[j] == '\t' {
			space = true
		}
		j++
	}
	return false, start + 1
}

// rcHeredoc returns the offset just past a `<<` heredoc whose marker is a
// literal, so the body is skipped as data instead of read as rc.  A marker
// built at run time cannot be located statically, so the caller then treats the
// line as an ordinary redirection.
func rcHeredoc(src []byte, at int) (int, bool) {
	j := at + 2
	for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	var marker strings.Builder
	for j < len(src) && src[j] != '\n' {
		if src[j] == '\'' {
			if j+1 < len(src) && src[j+1] == '\'' {
				marker.WriteByte('\'')
				j += 2
				continue
			}
			j++
			for j < len(src) && src[j] != '\'' && src[j] != '\n' {
				if src[j] == '$' || src[j] == '`' {
					return 0, false
				}
				marker.WriteByte(src[j])
				j++
			}
			if j < len(src) && src[j] == '\'' {
				j++
			}
			break
		}
		if strings.IndexByte(" \t|;&<>", src[j]) >= 0 {
			break
		}
		if strings.IndexByte("$`'\"", src[j]) >= 0 {
			return 0, false
		}
		marker.WriteByte(src[j])
		j++
	}
	want := marker.String()
	if want == "" {
		return 0, false
	}
	for j < len(src) && src[j] != '\n' {
		j++
	}
	for j < len(src) {
		j++
		start := j
		for j < len(src) && src[j] != '\n' {
			j++
		}
		if string(src[start:j]) == want {
			return j, true
		}
	}
	return 0, false
}

type sourcedIndex struct {
	dirs map[string]map[string]bool
}

func (c *Config) sourceIndex() *sourcedIndex {
	if c.sources == nil {
		c.sources = &sourcedIndex{dirs: map[string]map[string]bool{}}
	}
	return c.sources
}

// sourced reports whether some file in the same directory loads rel with `.`,
// which is how rc has to include a fragment that carries no #! line.
func (c *Config) sourced(rel string) bool {
	dir := path.Dir(rel)
	if dir == "." {
		dir = ""
	}
	idx := c.sourceIndex()
	memo, ok := idx.dirs[dir]
	if !ok {
		memo = map[string]bool{}
		entries, err := os.ReadDir(filepath.Join(c.Root, filepath.FromSlash(dir)))
		if err == nil {
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				body, err := os.ReadFile(filepath.Join(c.Root, filepath.FromSlash(dir), e.Name()))
				if err != nil || len(body) > 1<<20 {
					continue
				}
				for _, target := range dotSources(body) {
					memo[target] = true
				}
			}
		}
		idx.dirs[dir] = memo
	}
	return memo[path.Base(rel)]
}

func dotSources(src []byte) []string {
	var out []string
	for _, line := range strings.Split(string(src), "\n") {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, ".") || len(t) < 2 || (t[1] != ' ' && t[1] != '\t') {
			continue
		}
		for _, f := range strings.Fields(t[1:]) {
			if strings.HasPrefix(f, "$") || strings.ContainsAny(f, "*?`{") {
				return out
			}
			out = append(out, path.Base(f))
			break
		}
	}
	return out
}
