# mk and kencc

`mk(1)` is the build tool; `2c(1)` is the compiler family. Read both pages;
this note is the parts that bite.

## mk

- A rule is

  	target: prerequisites
  		recipe

  where the recipe lines must start with a tab, and `$stem`, `$target`,
  `$prereq`, `$OFILES`, `$CC`, `$O`, `$LD` are set only while a recipe runs.
- Attributes after the colon change the rule: `:V:` marks targets **virtual**
  (never a file, so a bare `mk` with only virtual targets does nothing), `:Q:`
  suppresses printing the recipe, `:R:` makes the target a regular-expression
  meta-rule (`%` loses its meaning, subexpressions are `\1`…), `:D:` deletes
  the target if the recipe exits non-null, `:n:` restricts a meta-rule to real
  files.
- `<$file` includes another mkfile; `/sys/src/cmd/mkone` and `mkmany` are
  includes, not programs, and provide `default:V: $O.out` and the
  `%.$O: %.c` compile rule.
- `mk` is content-blind: it compares mtimes. `mk nuke && mk` after a header
  changes shape.

## The aggregator trap

`sys/src/cmd/mkfile` has **no default target**. A bare `mk` there prints its
usage and exits 0, having compiled nothing. Use `mk all` (which recurses
`DIRS`) or name the object: `mk $O.prog`. Any check that trusts bare `mk` in a
directory like this can pass a file that never compiled.

## kencc

- `6c` is amd64 (`$O` is `6`), `2c` 386, `5c` arm, `8c` mips, `9c` power64;
  `2c(1)` covers them all. `objtype` names the machine; `/amd64/mkfile`
  sets `CC=6c LD=6l O=6`.
- `/sys/src/mkfile.proto` sets `CFLAGS=-FTVw` for everything: `-w` warnings,
  `-V` ANSI-strict `void*`, `-F` check `print`-family calls against signatures,
  `-T` emit type signatures. A warning is on stderr, not a failure.
- There are no shared libraries: `6l` links `.a` archives from `/amd64/lib`.

## Why "it built" is not proof

A recipe that never runs (virtual default target), a `%.$O` rule with no
matching `.c`, or an `OFILES` entry naming a file that does not exist all end
in an exit status that looks fine — until you name the object explicitly. This
is why `boot/check` builds changed objects by name, not just the directory.
