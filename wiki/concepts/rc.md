# rc

`rc(1)` is the shell. Read the page; this note is only the traps.

## Syntax that is not sh

- `if(~ $x y)` is the test. `~` is the pattern match operator; `if not` is the
  else branch, `if not if` chains.
- `$status` is a *string*; success is empty (`if(~ $status '')`). There is no
  `$?`.
- `$*` is the argument list, `$#*` its length, `$#var` any length.
- `{cmd}` is a block; `` `{cmd} `` captures its output; `$"var` quotes one
  value; `''` is the empty string (one element, `$#x` is 1); `'` quotes — and
  `"` does **not**: it is an ordinary character, so `echo "hi"` prints `"hi"`,
  quotes included. Only `$"name` is one value.
- No `export`: `X=v` then `fn export X` (see `rc/bin/inst/defs`).
- Redirection is per descriptor: `>[2=1]`, `>[2]file`, `>>`. `2>&1` is not rc.
- Heredocs are `<<'marker'` … `marker` and the marker matches at end of line;
  an unterminated one is a syntax error at EOF, and a tab-indented marker does
  **not** close it.

## Two limits worth knowing

**Nothing checks syntax without running.** rc has no `-n`. Parsing happens as
each command is read, so a `}` early in a file is a syntax error *after* the
lines above it have already run. Any syntax check must therefore parse inside a
function body, and must remove `path` first, or a broken script runs its tail.
`./boot/check` does exactly that: `path=()` then two nested `fn` blocks.

**A dangling operator at EOF escapes that too.** A file ending on `|`, `&&` or
a backslash continuation is a syntax error to `rc file` but parses fine when
wrapped, because rc reads the next `}` as the missing word. No wrapper can see
it; `tools/p9lint`'s `rc-dangling` rule does, on the last line.

## Reading a script

`sys/src/cmd/rc/lex.c` is the lexer: `wordchr` shows which bytes break a word,
and the `'` case shows `''` as an escaped quote inside a quoted string.
`sys/src/cmd/rc/here.c` is heredoc collection.
