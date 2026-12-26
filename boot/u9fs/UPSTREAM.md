# Vendored u9fs

`u9fs` serves this checkout to the guest as its 9P root filesystem.

| | |
| --- | --- |
| Project | `rsc/plan9` — Russ Cox's Plan 9 tree |
| Repository | <https://github.com/rsc/plan9> |
| Revision | `13bd0c334646e584ddecc1b7b106c0183b164273` |
| Directory | `sys/src/cmd/unix/u9fs` |
| License | Lucent permission notice in `LICENSE`; MIT in `../LICENSE.rsc` |

The 34 files of that revision were imported unchanged. Their adaptations
follow `paolomarrone/generated9` <https://github.com/paolomarrone/generated9>
(`sys/src/cmd/unix/u9fs`, same base revision), as recorded in `UPSTREAM`:

- `plan9.h` requests POSIX.1-2008, so `faccessat(AT_EACCESS)` exists.
- `readn.c` asks for `TCP_QUICKACK` after a short read of a 9P message.
- `u9fs.c` derives qid versions from size, subsecond mtime and ctime; stats
  open fids by descriptor; checks `OEXEC` with the server's effective
  credentials; and rejects `DMEXCL` in create and wstat.

Local additions on top of that base:

- `serve` is the per-connection wrapper QEMU runs. It takes the exported tree
  from `P9CRAFT_ROOT` (default: the checkout above it) and the log from
  `P9CRAFT_LOG`, so `boot/qemu` can serve a disposable copy instead.
- `u9fs.c` carries the `.git` guard: `denywalk` rejects any walk, directory
  entry, create, remove or rename that names `.git` at the exported root, and
  resolves the request on the host so `..`, escaped names and symlinks cannot
  reach the metadata or anything outside the export.
- `u9fs.c` also carries the read-only guard for the two host-executed trees:
  `denywrite` refuses writes, truncation, create, remove, rename and wstat
  under `boot/` and `tools/` of the exported root, and reports them without
  write permission, because the host runs programs from those directories and
  a guest write there would become host code execution.

Build output (`*.o`, `u9fs`) is ignored by Git.
