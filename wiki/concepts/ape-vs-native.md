# APE vs native

APE is the emulation layer that lets foreign, POSIX-shaped C build here. It is
correct for imported programs and a defect everywhere else. Read `pcc(1)`,
`sys/src/ape/config`; `sys/man/INDEX` has no `ape(n)` page — the config file is
the contract.

## What it is

- `sys/src/ape/` holds ANSI/POSIX headers and libraries; `/amd64/bin/ape` the
  installed binaries. A directory opts in with two lines in its `mkfile`:

  	APE=/sys/src/ape
  	<$APE/config

  and `config` then sets `CC=pcc`, `LD=pcc`, `APEBIN=/$objtype/bin/ape`,
  `CFLAGS=-Fw`. The other opt-in is naming `pcc` yourself.
- `pcc` is a driver over `cpp` and the kenc compilers that uses APE headers and
  libraries instead of `<u.h>`/`<libc.h>`. Under it, `<stdio.h>`, `printf`,
  `NULL` and `exit(0)` are *correct*, not slop.
- `amd64/bin/ape/*` are the resulting programs (`basename`, `cc`, `dirname`…),
  reachable only by that path or a private namespace.

## The rule here

Native code uses `<u.h>`, `<libc.h>`, `print`/`fprint`/`snprint`, `nil`,
`exits(nil)`, and never includes a POSIX header. Two things make a POSIX header
legitimate:

1. the directory's `mkfile` says `APE=` or `CC=pcc`, **and**
2. upstream 9front already built that directory that way at the fork point, or
   a reviewed entry in `tools/p9lint/ape-allowlist.txt` added it.

`tools/p9lint` reports both an unapproved opt-in (`mk-posix-unauthorized`, on
the mkfile line) and the POSIX C that follows it. `./boot/check` supplies the
upstream list from `git merge-base HEAD upstream/front`, so writing `APE=` into
a fresh directory cannot silence the linter — it makes the directory report.

## Why both halves

Opting in is not a formatting choice: it changes which headers, which libc, and
therefore which bugs are possible. A native utility built against APE headers
compiles, links, and then does not act like the rest of the tree. That is the
failure mode this whole gate exists to catch.
