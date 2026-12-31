# 9craft — Roadmap

Vision: build `9craft`, a personal, hackable fork of 9front (Plan 9 from Bell Labs) that is agent-friendly by structure (deterministic lint and VM verification over prose, following Lauren Tan / `poteto`'s "All Code Is Slop" philosophy), grows a native Plan 9 agent harness, and eventually runs bare-metal on a dedicated disk on `thinkcentre` for daily use.

## Repository, Sync & Authorization Boundary

- Canonical location: `~/Project/9craft` (completely separate from `~/.nixos`).
- Upstream base and sync policy: track official upstream `git://git.9front.org/plan9front/9front` (`front` branch) using **merge** (never rebase) to preserve local history. Anchor `main` at the exact `upstream/front` commit matching the pinned bootstrap amd64 ISO (verified by comparing the ISO's `/sys/src` against the checkout). Sync upstream only when upgrading to a newer matching 9front ISO so kernel, libraries, headers, and bootstrap binaries advance together. Keep upstream copyright notices and exact revision provenance in `CREDITS.md` and `LICENSE`.
- Delivery policy: local commits on approved branches only; GitHub repository creation, push, PRs, and bare-metal disk installation require separate explicit user authorization.
- Quality policy (Poteto loop): never address recurring agent mistakes by bloating `AGENTS.md`. Every recurring mistake or AI-slop pattern is promoted into a deterministic `tools/p9lint` rule (with passing/failing fixtures and an actionable root-cause fix message) or a VM test. Protected gate files are checked mechanically in `./boot/check` against a user-moved `gate-approved` Git tag and require explicit human review when modified.
- Scoped OS monorepo boundary:
  - **Inside `~/Project/9craft`**: the 9front OS tree and custom OS patches (kernel, drivers, core userland, system `rc` scripts), plus the repository dev/verification harness (`boot/`, `tools/p9lint/`, `AGENTS.md`, `wiki/`, `odd/`).
  - **Outside `~/Project/9craft`** (separate repositories or opt-in packages installed via `pac9` / `go install`): larger user applications and external agent projects (`pi9` or a future standalone native harness, `llm9p`, and heavy ports like `rust9`, `cc9`, `zig9`, `python9`, `node9`). `9craft` provides the OS mechanisms (`9P`, Go, `vts`/`vtwin`, `pac9`) and reproducible recipes without absorbing whole external applications into the OS tree.

## Usage Progression (Where You Operate)

1. **Delivery 0 (100% from Linux on `rog`)**: you and host agents (OMP, Autolith, OpenCode) work from `rog`; 9front is only an ephemeral VM target for compiling, linting, and testing.
2. **Delivery 1A (first sessions inside 9front VM on `rog`)**: boot `9craft` interactively (`./boot/qemu -vga`) for short real sessions inside `rio`/`acme`/`vtwin` with your first native agent and native `p9lint`, surfacing real usability friction before tuning the OS blindly.
3. **Delivery 1B (shape the OS from real usage)**: continue OS development from `rog` guided by 1A feedback—landing `u9fs`/SMP/`cowfs`/`6c` improvements and `pac9` for opt-in packages.
4. **Delivery 2 (move off VM onto `thinkcentre`)**: build an installable ISO from `9craft`, install it on a dedicated `gefs` disk on `thinkcentre` with off-disk backups, and transition gradually to daily use directly on `thinkcentre` or full-screen via `drawterm` from `rog`/`t14`/`macm5`.

## Deliveries (Small to Large)

> Planning rule: expand only the active delivery into `odd/tasks/delivery-*.md`. Do not create or pre-expand task files for future deliveries until the preceding delivery is accepted.

### Delivery 0 (Stage 1) — Agentic Base, Isolated VM Loop, Self-Built Kernel, and Anti-Slop Linter (`rog`)

- Status: accepted.
- Deliverables:
  1. Clean fork base anchored to the `git://git.9front.org/plan9front/9front` (`front`) commit matching the pinned bootstrap amd64 ISO (verified against ISO `/sys/src`), with ISO-coupled merge sync policy, `CREDITS.md`, `LICENSE`, and strict `.gitignore`.
  2. Diskless QEMU/KVM + `boot/u9fs/` 9P workflow (`boot/getbin`, `boot/qemu`, `boot/test`, `boot/test-kernel`, `boot/exec [--write] -- '<rc>'`) running by default on a reflink disposable copy on the same filesystem as the checkout (`${XDG_CACHE_HOME:-$HOME/.cache}/9craft/runs/`, excluding `.git`, cleaned up on exit and PID/lock-safely purged of crashed runs at startup), plus explicit checkout-write mode with `.git` hidden/denied inside `u9fs`.
  3. Reproducible in-guest build and headless boot verification of `9craft`'s own kernel (`sys/src/9/pc64` → `9pc64`).
  4. Git-independent, lexer/token-based Go anti-slop linter (`tools/p9lint`, Go stdlib, runs fast on Linux and cross-compiles with `GOOS=plan9`) receiving target files, optional line ranges, and upstream `APE=` allow-dirs from `./boot/check` (which computes `git merge-base HEAD upstream/front` .. working tree), with hardened structural exemptions (`sys/src/ape/**`, `sys/src/cmd/unix/**`, `boot/u9fs/**`, `tools/p9lint/testdata/**`, host `boot/` wrappers, and `APE=` mkfiles only when inherited from `upstream/front` or listed in protected `tools/p9lint/ape-allowlist.txt`).
  5. Single protected verification entry point `./boot/check [--full]` combining `gate-approved`-tag gate verification (failing loudly if the tag is missing or any protected file differs) + `tools/p9lint` + `GOOS=plan9` build + headless `./boot/test` + real Plan 9 `rc` VM syntax checking + in-directory `mk` warning capture (failing on changed-line warnings, reporting untouched-line warnings) + hash-cached `9pc64` kernel build/boot whenever non-doc `sys/src/9/**` sources change (or `--full`).
  6. Early minimal root `AGENTS.md` (shipped right after `boot/exec`), later completed with `sys/src/9/AGENTS.md`, `sys/src/cmd/AGENTS.md`, and an accumulating `wiki/` (`SCHEMA.md`, `index.md`, `concepts/`, `log.md`).
- Acceptance: `./boot/check --full` passes on the clean base and fails with actionable messages on deliberate violations of each rule; a fresh zero-context agent session in `~/Project/9craft` completes three tasks (new Plan 9 C utility + `mkfile`, new `rc` script, and modifying an existing upstream 9front utility) passing `./boot/check` and `./boot/exec` with zero Unixisms or manual fixes.

### Delivery 0.5 — Upstream release sync

- Status: accepted 2026-12-28; the `boot/sync` push and pull-request path stays untested until a new release. Tasks and evidence in `tasks/delivery-05-upstream-sync.md`.
- Dependencies: Delivery 0 (needs `./boot/check`).
- Deliverables:
  1. Weekly GitHub Action on `glats/9craft` comparing the latest official 9front release with the `release_id` recorded in `boot/iso.pin`, opening a single issue when a newer one appears (updating an open sync issue instead of filing duplicates).
  2. `boot/sync`, run on `rog`: fetch and verify the new ISO against its published checksum, find the upstream commit whose `/sys/src` matches it and verify that correspondence, merge that commit on a branch, update `boot/iso.pin` and `CREDITS.md`, run `./boot/check --full`, and open a PR for user review. It never auto-merges; a conflict stops the run for a human or agent to resolve.
  3. Merge-only intake: sync PRs reach `main` with a merge commit because a squash or rebase would break the upstream ancestry. Squash and rebase merging stay disabled on the GitHub repository.
- Urgent single upstream fixes may still be brought in by hand and tested with the same loop.
- `boot/sync` edits `boot/iso.pin` and the tree behind protected gates, so the sync PR needs the user to move `gate-approved` after review, and `./boot/check` fails loudly until then. `boot/sync` itself works in a disposable clone and runs the check there under a local, never pushed gate that differs from the real one in `boot/iso.pin` alone.
- Acceptance: a simulated older pin in `boot/iso.pin` produces the tracking issue, and `boot/sync` produces a PR that passes `./boot/check --full` before user review.

### Delivery 1A (Stage 2A) — Shortest Path to a Native Plan 9 Agent (`rog`)

- Status: accepted 2026-12-28, with Acme/`vtwin` integration and `/n/llm` (deliverables 2–3) deferred. Native `claude9` slice verified (T1–T5) with a free OpenRouter model; T6 reopened 2026-12-28 after the user's catclock run failed, the source-index/prompt fix landed, and after the user replaced Ollama with OpenCode Go `deepseek-v4.1-flash` as the default provider, all three required fresh catclock sessions plus the edit/build/lint session passed on OpenCode Go (17 requests, no errors; L28–L29). A native `rio` session edited and built the fixture; the independent guest build, execution, lint and `./boot/check` passed. A scoped `llm` command and explicit `plumb -i -d llm` `rio` result window were added and closed 2026-12-30 (L31–L34); full Acme chat, `vtwin`/`vts`, a reusable `/n/llm` schema and bare-metal/daily use remain deferred. See `tasks/delivery-1a-native-agent.md` L21–L34.
- Dependencies: Delivery 0.
- Deliverables:
  1. Native Go bootstrap (`boot/getgo` + `ramfs` caches) and `p9lint` running natively inside 9front (without requiring GNU `git` or `.git`).
  2. Terminal/UI surface for agent interaction: `vts` + `vtwin` (9P VT100 terminal server + libdraw frontend from `Alino/agent9`) and/or Acme `/mnt/acme` integration.
  3. Idiomatic Plan 9 LLM filesystem (`/n/llm` over 9P, inspired by `NERVsystems/llm9p`) usable from `rc`, Acme, and the plumber.
  4. First native coding agent running inside 9front: adapted `pi9` (Go + Bubble Tea inside `vtwin`) and/or a minimal custom harness over `/n/llm` + `/mnt/acme`, while Linux harnesses (Autolith, OMP, OpenCode) remain primary on `rog`.
- Acceptance: `./boot/check` passes; `p9lint` runs natively inside 9front; an interactive agent session runs inside `rio` (`vtwin` or Acme) and edits, builds (`mk`), and verifies a Plan 9 program using native tools.

### Delivery 1B (Stage 2B) — Hackable OS Enhancements and Opt-In Packages (`rog`)

- Status: accepted 2026-12-28; deferred items stay deferred. T1–T4 done, T5 and T6 skipped; `./boot/check --full` passed (commit `e61aabf8c8`). D3 skip, D4 defer; D5/D6 and remaining deliverables remain deferred. See `tasks/delivery-1b-os-enhancements.md`.
- Dependencies: Delivery 0.
- Prerequisite before `6c` / `libc` / `/sys/include` changes: extend `./boot/check --full` to rebuild `6c`, `libc`, and dependent userland targets (not just `9pc64` and touched directories).
- Deliverables:
  1. Curated OS and dev-loop cherry-picks from `paolomarrone/generated9` (attributed in `CREDITS.md`): 32 KiB 9P + `TCP_QUICKACK` in `u9fs`, x86 SMP wakeup fix, `cowfs` (copy-on-write temporary directory views), `6c` NaN/register-spill fixes, and optional `vmx` multicore / VirtIO GPU if desired.
  2. `pac9` (`rc` package installer over `git/clone` + `mk install`, inspired by `Alino/agent9`) for curating both native Plan 9/9front community software from `shithub.us`, SourceHut, and `9fans` (e.g. Sigrid/`~ft`'s audio and desktop tools such as `neindaw`, `zuke`, `riow`, `npe`, `treason`, plus other native 9P/audio/media utilities) and heavy optional ports (`rust9`, `cc9`, `zig9`, `python9`, `node9`), keeping them cleanly opt-in outside the core OS unless intentionally promoted with full provenance in `CREDITS.md`.
  3. Optional embedded C Lisp exploration if desired for Autolith-style live self-modification inside 9front.
- Acceptance: extended `./boot/check --full` (including `9pc64` and toolchain/userland rebuilds) passes with the cherry-picked kernel/compiler/u9fs improvements active and benchmarked.

### Delivery 2 (Stage 3) — Dedicated Bare-Metal Machine on `thinkcentre` and Daily Use

- Status: named, not yet expanded.
- Dependencies: Delivery 1A, Delivery 1B.
- Deliverables:
  1. Reproducible bootable ISO / installation image built directly from `9craft`'s own kernel (`9pc64`) and userland.
  2. Hardware verification on `thinkcentre` (wired NIC, NVMe/SATA disk, graphics, audio) and clean install onto a dedicated separate disk using `gefs` (copy-on-write filesystem with rolling snapshots).
  3. Off-disk backup and replication plan: automated or reproducible backup of user data, config, and Git repositories off the `gefs` disk (e.g., to `rog` or remote storage over 9P/git/dump), since local `gefs` snapshots do not protect against drive failure.
  4. Daily-driver ergonomics and remote attachment: `drawterm` access from `rog`/`t14`/`macm5` (adding `drawterm` to `.nixos` only when Stage 3 begins), plus on-demand additions (`tile9` hotkeys, `tailscale9` or `rcpu`/TLS access, and `vmx` minimal Linux + Firefox escape hatch only when required for heavy modern web apps).
- Acceptance: `thinkcentre` boots `9craft` bare-metal from its dedicated `gefs` disk, persists state and snapshots across reboots, completes a verified restore from off-disk backup, and supports a full coding session locally or via `drawterm` from `rog`/`t14`.

### Open notes

- Done (2026-12-29): `boot/agent --project DIR` (or `--out NEW`) copies the guest's result and diff into a new host directory under `~/.local/state/9craft/results/` (or `$XDG_STATE_HOME`), never touching `DIR`; see `tasks/agent-persist.md`.
- Done (2026-12-30): `boot/agent --project DIR` accepts a Git repository root: `.git` (directory or gitfile, any depth) is omitted from guest, result and diff while the original including `.git` stays untouched; regular `.gitignore` files at root or nested depth keep their content and diffs; other dotfiles, non-regular `.gitignore` entries and symlinks remain refused. Automated contained-guest coverage is in `boot/test-relay`; closed 2026-12-31 after local gate move and `./boot/check`; see `tasks/agent-persist.md` L7–L13.
- Done (2026-12-31): default `boot/agent --project DIR` shows the diff against the pre-VM staged snapshot and asks on the host terminal to apply; only `yes` mutates `DIR` with preflight conflict checks, safe writes and preserved modes, while no/EOF/non-TTY/incomplete/conflict preserves the result, `--out` stays export-only and a successful apply removes this run's collected copy. Automated host/PTY/contained-guest coverage is in `boot/test-relay`; closed 2026-12-31 after local gate move and `./boot/check`; see `tasks/agent-persist.md` L14–L17.
- Done (2026-12-30): the agent guest's `llm` rc command asks one question over `/n/llm` (`claude9fs`) from the after-`/quit` shell or a second `rio` window; see `tasks/delivery-1a-native-agent.md` L31.
- Done (2026-12-30): explicit opt-in plumbing `plumb -i -d llm` sends the plumb message data to the same one-shot `llm` filter and shows progress, the answer or a provider error in a scrolling `rio` result window; ordinary plumbing and the Acme `+Errors` workflow remain unchanged. User-confirmed in a real guest session; this closes only the scoped plumbing increment, not full Acme/`vtwin`/bare-metal. See `tasks/delivery-1a-native-agent.md` L33–L34.
- Delivery 2 must decide how `sysupdate` on the installed machine tracks this fork, since `rc/bin/sysupdate` pulls official 9front. Recommended: point it at `glats/9craft`; 9front changes still enter through `rog` (Delivery 0.5).
- Done (2026-12-26): `boot/qemu -vga -home <dir>` loads the user's personal home (`glats/plan9home`) from a state directory outside this repository, invisible to `boot/exec`; see `tasks/personal-home.md`.
