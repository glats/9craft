# sys/src/cmd — commands

Read the root `AGENTS.md` first; it holds the Plan 9 contract, the lookup rule
and `./boot/check`. This file only covers what is specific to this tree.

## Shape

Two kinds of thing live side by side:

- **flat `.c` files** at this level, each one a command. `sys/src/cmd/mkfile`
  collects them from `ls` (`TARG=…` from every `*.c`) and links `$O.<name>`.
  So a new command is one new `walk.c` and nothing else: no mkfile edit, no
  directory, and `mk $O.walk` is enough. The subdirectory form below is only
  for a command that needs its own flags or several objects.
- **subdirectories**, each with its own `mkfile`, mostly three lines ending in
  `< /sys/src/cmd/mkone` (74 of them) or `mkmany` (17, for several programs).

A command therefore needs its own directory with a `mkfile` that sets `TARG`
and `OFILES` and includes `mkone`. Its `default:V:` target is `$O.out`, so
`mk` in the directory is enough to compile and link.

	/$objtype/mkfile	# first line: machine parameters, sets $CC, $O, $LD
	TARG=mytool
	OFILES=main.$O
	< /sys/src/cmd/mkone

## The aggregator trap

`sys/src/cmd/mkfile` is an aggregator: it has no default target, so a bare `mk`
in `sys/src/cmd` prints `usage: mk all, …` and reports **success without
compiling anything**. Use `mk all`, or name the object: `mk $O.mycommand`. This
is why `./boot/check` builds each changed object by name as well as running
`mk`; a check that trusted bare `mk` here would pass a file that never compiled.

`mk all` in that directory recurses through `DIRS`, which excludes `test`, and
`vmx` everywhere except 386/amd64 (`PCONLY`), and `dtracy` on power; it builds
every command in the tree and is not what you want for one change.

## Editing rules

- Native C: `<u.h>`, `<libc.h>`, `print`/`fprint`/`snprint`, `nil`,
  `exits(nil)`, `sysfatal` for errors. A POSIX header here is a defect unless
  the directory's `mkfile` already says `APE=` or `CC=pcc` and upstream did the
  same — that is the one exemption `tools/p9lint` accepts, and `./boot/check`
  gates it on the merge-base list.
- The C is not the whole test. A `mk` that exits 0 has not necessarily compiled
  your file: in an aggregator directory or with a virtual default target it
  compiles nothing (above), so name the object. `usage:VQ:` is the convention
  for a command with no man page.
- `mk` compiles only what `OFILES` names, from `%.c` in that directory; a
  subdirectory's `*.c` is invisible to its parent's build.

## Verification

	./boot/check          # lint on your lines, then mk in each directory you touched

`./boot/check` runs `mk` in the directory of every changed `.c`/`.h`/`mkfile`
and fails on a warning on a line you wrote. A warning on an untouched line in
the same file is reported and does not fail, so you are never blocked by
pre-existing debris, and never allowed to add more.
