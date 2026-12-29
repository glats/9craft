# the VM loop

The guest is a headless 9front amd64 running this checkout as its root over 9P.
Root `AGENTS.md` gives the commands; this note is what they can and cannot do.

## The two modes

- `./boot/exec -- '...'` — disposable. It reflink-copies the tree to a run
  directory on the same file system, boots that copy, and deletes it on every
  exit path. Guest writes vanish, so you can experiment freely.
- `./boot/exec --write -- '...'` — the checkout itself is served. Guest edits
  persist on the host; `.git` and `boot/` and `tools/` stay hidden or read-only.
- `./boot/exec --prepare` — hand out the copy without booting it; pass it back
  with `--root` to boot an already-prepared tree.
- `./boot/qemu` — interactive, `--write` semantics; quit with Ctrl-a x.
  With `-vga` the guest gets an emulated absolute USB tablet pointer, so the
  QEMU window never grabs the host mouse.

A boot is about 10 s (9.5 s measured on KVM); a program runs right after. The status comes back as 0
(guest success), 1 (guest failure), 2 (harness failure: no boot, timeout,
transport).

## What it proves, and what it does not

It proves the program *runs on 9front*, with the real rc, real mk, real libc.
It does not prove the code is good style — that is `tools/p9lint`, run first by
`./boot/check` and cheaper than a boot. It also does not prove the kernel
builds: that is `boot/test-kernel`, separate because it takes tens of seconds.

`./boot/test` is the loop checking itself: boot, 9P read/write/perm, `.git` and
`boot/` guards, guest failure and timeout exit codes, cleanup with no orphan
processes, and two concurrent runs not disturbing each other. It is the reason
`./boot/check` can trust the guest half at all, so it always runs.

## Feeding it programs

Pass the program as an argument, or on stdin with `-- -`. Prefer stdin when it
contains `$`: the host shell would otherwise expand it before rc ever sees it.

	./boot/exec -- - <<'RC'
	echo $status
	RC

Heredocs work inside the program; so do loops. The whole program is written as
one file and run with rc, so a syntax error anywhere runs the lines above it —
which is why `./boot/check` parses scripts in a function instead (see
`concepts/rc.md`).
