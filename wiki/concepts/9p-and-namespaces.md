# 9P and namespaces

Plan 9 has no file-system boundaries: one name space per process, assembled by
`bind` and `mount`. Read `bind(1)`, `namespace(4)`, `srv(3)`, and `9p(2)` for
services; this note is the mental model plus this tree's own use of it.

## The model

- Every path resolves through the process's *name space*, a tree you can
  splice at any directory. `bind new old` puts one tree over another; a later
  `bind` over the same point makes a **union directory** (later first), which is
  how `/bin` is `/amd64/bin` ∪ `/rc/bin` ∪ `$home/bin/*`.
- `mount` takes a 9P connection from a file that carries a channel — usually a
  `/srv` file — and attaches the served tree. `bind` attaches an already-mounted
  or local tree. `unmount` drops it.
- `#name` devices are kernel trees that exist before any mount: `#c` cons,
  `#d` dup, `#e` env, `#I` ip, `#M` mnt, `#p` proc, `#s` srv, `#t` uart, `#S` sd.
  The letter is the second field of each `Dev …devtab` (`sys/src/9/port/dev*.c`,
  `sys/src/9/ip/devip.c`); `ns` shows a process's name space, `ns -a` all of it.
- A service is a process that serves 9P on a channel and announces it as
  `/srv/name`; clients `mount` that file. There is no socket/port/daemon
  hierarchy — a listener is just a file in a directory tree.

## 9P

Binary, message-based, one connection per client, with `Tversion` negotiating
the message size (see `sys/man/5/0intro`, `9p(2)` for the library, `9pfile(2)`
for serving a static tree, `9pqueue(2)` for concurrency). Messages are
`T`-prefixed requests and `R`-prefixed replies; a fid is a client handle to a
file, a tag correlates a request with its reply.

## In this tree

- The guest's root is this checkout, exported over 9P by `boot/u9fs` (vendored
  from `rsc/plan9`; see `boot/u9fs/UPSTREAM.md`), with `.git` denied and
  `/boot`, `/tools` read-only. That is why a run "just works" with no disk
  image, and why host-only files never reach guest code.
- `lib/namespace` and `lib/namespace.*` are the bootstrap name spaces;
  `namespace(4)` describes the conventional layout they build.
- `/net` is the network stack as a tree: `#I` bound over it, one directory per
  protocol and one per connection, each with `clone`, `data`, `ctl`, `status`
  files (`ip(3)`). A "socket" is a file here.

## Reading it

`sys/src/9/port/chan.c` and `dev.c` are path resolution and the device table;
`sys/src/9/ip/` is `#I`. `walk(5)` defines `Twalk`, the operation that made
`walk` the shell's recursive search (`walk(1)`).
