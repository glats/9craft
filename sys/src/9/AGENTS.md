# sys/src/9 — kernel

Read the root `AGENTS.md` first; it holds the Plan 9 contract, the lookup rule
and `./boot/check`. This file only covers what is specific to the kernel tree.

## Shape

`port` is machine-independent; one directory per `$CONF` (`pc64`, `pc`, `arm64`,
…) is a machine. A machine mkfile does not build `port` separately: it includes
it in place.

	cd /sys/src/9/pc64 && mk        # builds 9pc64 for this machine

`port/mkfile` is only `master:DV:`: it regenerates `master` by extracting
`Dev …devtab` entries from `dev*.c` with `sam` + `awk`. It is not a thing to
`cd` into and build, and `master` is generated, never edited.

`portmkfile`, `mkfilelist`, `mkdevlist` are `#!/bin/rc` scripts the machine
mkfile runs at parse time. `mkfilelist` globs `*.c` in the directory and emits
them as a `^($PORTFILES)` alternation, minus the names that machine supplies, so
a new `port/foo.c` joins the build with no mkfile edit; a device's files come
from `mkdevlist $CONF` instead, and a new device is a `$CONF` change.

## Editing rules

- `mk` here links `9pc64` from the same sources, so a stale object is worse than
  usual. `port` has no `HFILES`: `portmkfile` uses a `:R:` meta-rule
  (`^($PORTFILES).$O:R: ../port/\1.c`) that names each port source, and only
  `mem.h` is an explicit prerequisite (for `l.$O`, `rebootcode.$O`,
  `apbootstrap.$O`). So a header change is not tracked here the way it is in
  userland: `mk nuke && mk` after a struct changes shape.
- The kernel's `exit(int)` is not userland `exits`, so p9lint's `c-exit-zero`
  rule is suppressed under `sys/src/9`; do not "fix" a kernel `exit(n)` into
  `exits`. In userland, `exits(0)` (what the rule suggests) and `exits(nil)`
  are both fine — `exits` takes a `char*` and `nil` is not flagged.
- `print`, `nil`, tabs, `/* */` as in the rest of the tree; style(6) applies.
- A change here makes `./boot/check` rebuild and boot the kernel, which takes
  about 26 s on its own. A documentation-only change (any `*.md`, including
  `AGENTS.md`) is excluded from the hash on purpose, so it costs nothing.

## Verification

	./boot/check --full     # forces the kernel build + boot even if unchanged

Inside a single guest run, without the hash cache, `boot/test-kernel` does the
build-and-boot on its own. A warning on a line you wrote fails the run; a
warning elsewhere in the tree is reported and does not.
