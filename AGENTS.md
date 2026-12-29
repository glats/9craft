# AGENTS.md — 9craft

A personal fork of 9front (Plan 9) tracking `git://git.9front.org/plan9front/9front`.
**This is not Unix.** No POSIX, no FHS (`/etc`, `/var`, `/home`, `/usr/local`),
no bash, no shared libraries, no symlinks, no `su`/`sudo`, no `setuid` bit.
Native builds use `mk`, not `make`. Unix habits produce code that builds and
does nothing here.

The checkout root *is* the Plan 9 root: guest path `/sys/man` is `sys/man` here.

## Lookup rule

Before using a 9front command, function, format or option you have not verified
in this session:

1. Find the page: `grep walk sys/man/INDEX` — one line per page,
   `name(section): description`. Leave it unanchored: an alias such as `mv`
   only shows up inside the line of its page, `cp(1)`.
2. Read that page: `sys/man/1/walk` is troff but readable as text. The host
   `man` is GNU and will not find these; the guest renders them with
   `man walk`, and only by page name — `man mv` fails.
3. Only then the source. The page's `SOURCE` section names the file, e.g.
   walk(1) → `/sys/src/cmd/walk.c`.

`sys/man/INDEX` comes from the NAME sections via `tools/manindex`; never edit
it. A command absent from the index has no page, so read `sys/src` directly.

A new page is just the file: `sys/man/<section>/<name>`, a NAME line of the
form `name \- one-line description`, and a SOURCE section naming the
implementation. No mkfile lists it. Then regenerate the index on the host with
`python3 tools/manindex`. Nothing validates troff — `./boot/check` lints C, rc
and mkfile only — so render the page yourself with `man <name>` in the guest.

## Directory map

| path | contents |
| --- | --- |
| `/sys/src/9/pc64` | kernel for this machine; `mk` builds `9pc64` |
| `/sys/src/9/port` | machine-independent kernel |
| `/sys/src/cmd` | sources of `/bin` commands |
| `/sys/src/games` | sources of `/bin/games` |
| `/sys/src/libc`, `/sys/include` | libc source, machine-independent headers |
| `/amd64/include` | machine headers (`u.h`) |
| `/sys/man` | manual; `/sys/man/INDEX` is the generated index |
| `/amd64/bin`, `/amd64/lib` | this architecture's binaries and `.a` archives |
| `/rc/bin` | `rc` scripts that appear in `/bin`; no mkfile, a new script needs no build entry |
| `/bin` | union of `/amd64/bin`, `/rc/bin`, `$home/bin/amd64`, `$home/bin/rc` |
| `/lib` | data; `/lib/ndb` network database, `/lib/namespace` name space |
| `/usr/glenda` | home, `$home`; `/tmp` is bound to `$home/tmp` |
| `/adm` | administration; only `/adm/timezone` here |
| `/dev`, `/env`, `/fd`, `/proc`, `/net`, `/srv` | kernel device trees |
| `/boot`, `/tools` | this fork's VM harness and dev tools, not upstream's boot(8) |
| `/odd` | this fork's plan and tasks |

## Unix to 9front

| Unix | here |
| --- | --- |
| `find` | `walk` (walk(1)); `walk -f DIR \| xargs grep PAT` |
| `grep -r` | absent; `grep` on a directory fails. `g -n PAT DIR` (`/rc/bin/g`) walks only source suffixes, so it misses man pages |
| `head -3` | `sed 3q` or `sed -n '1,3p'` |
| `sed -i` | absent; write a new file and `mv` it |
| `df` | absent; `du -s` for usage (du(1)) |
| `chown` | `chgrp -o` (chgrp(1)), only on a file server in bootstrap mode |
| `ln -s` | no links; attach trees with `bind`/`mount` (bind(1)) |
| `bash` | `rc` (rc(1)): `#!/bin/rc`, `if(~ $status '')`, `test -e` |
| `$(cmd)`, `$?`, `export X` | `` `{cmd} ``, `$status`, `X=v` |
| `2>&1` | `>[2=1]`; `>>` appends |
| `$HOME`, `$USER` | `$home`, `$user` (`/dev/user` exists only in the guest) |
| `/etc/hosts` | `/lib/ndb/local` (ndb(6)); site files in `/cfg/$sysname`, see namespace(4) |
| `/var/log` | `/sys/log` |
| `make`, `$@`, `$<` | `mk`, mkfile: `$target`, `$prereq` (mk(1)) |
| `gcc -o x x.c` | `6c x.c && 6l -o x x.6`, or `mk` (2c(1), 2l(1)) |
| `kill -9` | `echo kill > /proc/PID/note` (proc(3)); `kill`/`slay` print these. A note is a signal a program can catch or ignore, `echo kill > /proc/PID/ctl` is unconditional |
| `.so`, `ld.so` | absent; programs link against `/amd64/lib/*.a` with `6l` |
| `printf` | no command; C uses `print`/`fprint` (print(2)). The pANS stdio `printf` needs `<stdio.h>` and `-lstdio` (fprintf(2)); `echo` takes only `-n` |

C: `#include <u.h>` then `<libc.h>`; `nil` not `NULL`; `print`, not `printf`;
`exits(nil)`, not `exit(0)`. Style: style(6). `/sys/src/ape` and
`/amd64/bin/ape` are POSIX emulation for imported programs, never for native code.
Character tests (`isspace`, `isdigit`, `isalpha`, `toupper`) are separate: they
are macros over `_ctype[]` in `<ctype.h>`, not declared by `<libc.h>`.

## Running 9front code

Every run is a headless QEMU guest whose root is this checkout over 9P, and
takes about 10 seconds.

	./boot/exec -- 'rc program'        # disposable copy of the tree
	./boot/exec -- -                   # same, program on stdin
	./boot/exec --write -- '...'       # the checkout itself, edits persist
	./boot/qemu                        # interactive; quit with Ctrl-a x
	./boot/qemu -vga -home DIR         # rio with a personal home from outside

Exit status 0 is guest success, 1 guest failure, 2 harness failure. Feed the
program on stdin with `-- -` whenever it contains `$`, so the host shell cannot
expand it.

`/boot` and `/tools` are read-only in the guest and `/.git` is hidden and
denied, so Git history and host-executed scripts stay out of reach of guest code
in both modes. Disposable mode discards guest writes; `--write` keeps them.

`-home` puts a state copy of DIR (no `.git`, no links) over `usr/glenda` in a
mount namespace only that QEMU sees, so the checkout and other runs never see
it. Guest edits persist in `~/.local/state/9craft/home/`; a later run adds new
files from DIR but never overwrites (delete the state directory to reload).

`amd64/` comes from the pinned image, so a patch to `6c`, `6a`, `6l` or libc is
not active in a guest until `./boot/install-toolchain` (about a minute) rebuilds
the compiler and the libraries and installs them there. Other programs in `/bin`
stay as the image built them. `./boot/getbin` puts the stock files back and says
so; run the install again afterwards.

To build one command inside the guest, give it a three-line mkfile:

	</$objtype/mkfile
	OFILES=x.$O
	</sys/src/cmd/mkone

## Before you offer a change

	./boot/check          # ~112s: everything except a toolchain or kernel rebuild
	./boot/check --full   # ~7.5min: also rebuild and boot the toolchain and 9pc64

It fails on a Unixism in a line you wrote, on a compiler warning on a line you
wrote, on an rc script real rc(1) cannot parse, on a broken `mk` in a directory
you touched, and on `./boot/test`, the diskless loop itself. Untracked files
count, whole-file, so leaving work unstaged does not skip it.

A first line of `#!/bin/rc` makes a file an rc script wherever it lives, so a
script under `acme/bin` is linted and parsed as rc like one in `rc/bin`. The
two exceptions are `lib/oui` and `lib/pci`, where that line heads an updater
over a plain-text database. A file ignored by both `.gitignore` and Git's
index is still invisible: `/usr/glenda/` is seeded guest state, so anything you
leave there is unchecked, and a script you mean to keep belongs in `rc/bin`.

The **`gate-approved`** tag records the user-reviewed version of the checks.
By the user's standing authorization (2026-12-26), an agent may re-sign and
move it only after reading the full diff of the protected paths and confirming
every change is intended and verified; never use it to get a weakened or
failing check through, and report what was approved. Never delete the tag or
disable signing. A missing tag refuses to run (exit 2), and any diff from the
tagged version of the protected paths — `boot/{check,test,test-kernel,exec,qemu,profile,getbin,plan9.ini,iso.pin,sync,mkdirs,u9fs,agent,persist.py,relay,test-relay,test-claude9,test-p9lint}`,
`boot/{test-toolchain,toolchain.c,install-toolchain}`, `tools/p9lint/**`, `.gitignore` — fails
(exit 1). Never edit a protected path to make a check pass; ask the user
instead.

A changed compiler, assembler, linker, libc or header source (or `--full`) runs
`boot/test-toolchain`: in a disposable tree it rebuilds `cc`, `6c`, `6a`, `6l`
and the libraries, runs `boot/toolchain.c` and `sys/src/cmd/6c/test`, builds all
of `sys/src/cmd` and `9pc64`, and boots it. The checkout's `amd64/` stays as it
was.

Kernel rebuilds are hash-cached on non-doc `sys/src/9` sources, so a note there
costs nothing; `--full` forces one. `./boot/test` always runs; keep it.

Zone notes: `sys/src/9/AGENTS.md`, `sys/src/cmd/AGENTS.md`. Concepts and
background: `wiki/index.md`.
