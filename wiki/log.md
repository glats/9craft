# log

Newest last, one line per change.

- 2026-12-26 — seeded: `SCHEMA.md`, `index.md`, `concepts/{rc,mk-and-kencc,9p-and-namespaces,ape-vs-native,vm-loop}.md`. Each page records a trap found while building the gate (`tools/p9lint`, `boot/check`), not the manual.
- 2026-12-26 — `concepts/rc.md`: no `printf` command in rc, print with `echo` or awk's `printf` (rule `rc-printf`). Root `AGENTS.md` owns the man-page workflow and `<ctype.h>`; `sys/src/cmd/AGENTS.md` owns "a new flat `.c` needs no mkfile edit".
- 2026-12-30 — `agent.md`: added the project-session workflow, result location, and limits so the user can resume without rediscovery.
- 2026-12-30 — `agent.md`: `--project` accepts a Git repository root by omitting only `.git` (directory or gitfile, any depth) from guest, result and diff while keeping other dotfiles and symlinks refused.
- 2026-12-30 — `agent.md`: `--project` also allows regular `.gitignore` files at the root or nested, keeping their content and diffs without interpreting patterns; other dotfiles, non-regular `.gitignore` entries and symlinks stay refused.
