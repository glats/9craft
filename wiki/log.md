# log

Newest last, one line per change.

- 2026-12-26 — seeded: `SCHEMA.md`, `index.md`, `concepts/{rc,mk-and-kencc,9p-and-namespaces,ape-vs-native,vm-loop}.md`. Each page records a trap found while building the gate (`tools/p9lint`, `boot/check`), not the manual.
- 2026-12-26 — `concepts/rc.md`: no `printf` command in rc, print with `echo` or awk's `printf` (rule `rc-printf`). Root `AGENTS.md` owns the man-page workflow and `<ctype.h>`; `sys/src/cmd/AGENTS.md` owns "a new flat `.c` needs no mkfile edit".
- 2026-12-30 — `agent.md`: added the project-session workflow, result location, and limits so the user can resume without rediscovery.
- 2026-12-30 — `agent.md`: `--project` accepts a Git repository root by omitting only `.git` (directory or gitfile, any depth) from guest, result and diff while keeping other dotfiles and symlinks refused.
- 2026-12-30 — `agent.md`: `--project` also allows regular `.gitignore` files at the root or nested, keeping their content and diffs without interpreting patterns; other dotfiles, non-regular `.gitignore` entries and symlinks stay refused.
- 2026-12-31 - `agent.md`: default `--project` now shows the diff against the staged pre-VM snapshot and asks on the host terminal to apply; only `yes` mutates the original with preflight conflict checks and safe writes, while no/EOF/non-TTY/incomplete/conflict preserves the result; `--out` stays export-only, successful apply removes this run's collected copy, and the concurrent-host-write and non-atomicity limits are documented.
- 2026-12-31 - `agent.md`: project source paths are validated before snapshotting with the relay policy (outside checkout, not home/checkout ancestor, no dot components), default result locations are checked outside project/checkout, reviewed result content/structure is pinned before display and rechecked after yes, and ancestor directory mode/owner/group conflicts are refused with zero writes.
