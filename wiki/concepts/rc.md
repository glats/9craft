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
- No `printf` command: `printf hi` in the guest says `printf: No such file or
  directory: './printf'`. Print with `echo` (`echo -n` when the newline must
  go), or run `awk` and use its `printf` when a format is needed. The rule is
  `rc-printf`; `printf` as a C function is `fprintf(2)`.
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

## What decides a file is rc

The `#!/bin/rc` first line, wherever the file lives — not the directory. A
script under `acme/bin` or `lib/ktrans` is rc because of its shebang, so it is
both linted and parsed by real rc(1). Two files break the rule on purpose:
`lib/oui` and `lib/pci` carry a shebang as an updater head over a database, and
linting their bodies as shell would report tens of thousands of data lines.
A `#!/bin/sh` script is still reported (`rc-shebang`): the tree wants rc. An
executable rc file with no shebang and no `*.rc` suffix is only found when
something `$`-sources it, so give a standalone script a shebang.

## Reading a script

`sys/src/cmd/rc/lex.c` is the lexer: `wordchr` shows which bytes break a word,
and the `'` case shows `''` as an escaped quote inside a quoted string.
`sys/src/cmd/rc/here.c` is heredoc collection.
