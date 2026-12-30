# Agent result persistence

Objective: keep what the guest agent produced for a real project, without ever letting it modify the original.
Status: implemented and verified 2026-12-29.
Depends on accepted Delivery 1A.

## Specs

- S1: `./boot/agent --project DIR` behaves as today while the session runs: the guest works on a copy of `DIR`.
- S2: On exit the resulting project is left as a copy in a separate host directory, outside `DIR` and the checkout, together with its diff against what was staged. The launcher prints both paths.
- S3: The user reviews and applies. The agent, the launcher and the guest never modify `DIR`.

## Open risks

- The guest is untrusted, and so is everything copied back. Copying must not follow links, must not write or read outside the output directory, and must not execute anything from it (including while building the diff, e.g. through Git hooks, attributes or external diff drivers). Special files, hostile names, file modes and unbounded size need handling; the diff may carry terminal escapes.
- `boot/agent` and `boot/relay` are protected, so the change needs the user's gate review and a `gate-approved` move; the same holds for any other protected path it touches.

## Acceptance

- [x] After a session that edits, adds and deletes files, the output directory holds the guest's result and a diff that lists all three; `DIR` is byte-identical to before.
- [x] A guest that leaves links, special files or names meant to escape cannot cause a read or write outside the output directory, and nothing from the result is executed.
- [x] A second run does not silently overwrite an earlier result; a session that ends by timeout or error either leaves a result or says that it did not.
- [x] `./boot/check` passes after the user moves `gate-approved`.

## Design

- `boot/agent --project DIR` passes `--collect usr/glenda/project=OUT/project --collect-base DIR` to `boot/relay`; `boot/relay` collects after QEMU has exited (including timeout/failure and Ctrl-a x), before dropping the disposable tree. `boot/agent` then builds the diff and prints `result:` and `diff:` paths. Output defaults to `${XDG_STATE_HOME:-$HOME/.local/state}/9craft/results/<local-timestamp>[-N]`; `--out NEW` requires a new directory outside DIR and the checkout.
- `boot/persist.py` (now gate-protected) copies with directory descriptors and `O_NOFOLLOW`, accepts only directories and single-link regular files, rejects invalid names, rebuilds modes (dirs 0700; files 0600 plus owner execute only when both the collected file and the same path in DIR were executable), caps 16 MiB/file, 128 MiB total, 4096 entries and depth 32, and reports every skipped entry and the cap that stopped it. Source root missing/unreadable or a symlink produces an empty result with a skip report. Hard links, symlinks, special files, huge/sparse files and control-character names are covered by the copier unit test; u9fs itself exposes no 9P link/special-file creation, and Plan 9 rejects control characters in guest names, so the contained guest exercises edit/add/delete, modes, a space name, and build outputs.
- The diff is pure Python `difflib` over both trees with the same no-follow walk, no Git hooks/attributes/drivers; added/deleted/modified text is unified, NUL-containing files and non-diffable large (>1 MiB) files are named explicitly, and control/format characters in paths and line contents are escaped. Build outputs such as `*.6`, `6.out` or binaries are copied as bounded regular files without new execute bits and appear in the diff as binary/large entries; they are not hidden or executed.
- The default synthetic project (no `--project`) keeps its existing ephemeral behaviour and is not copied back. A failed collection or a session that never produced a project reports `no result saved` and removes only an empty result directory.

## Log

- L1 (2026-12-28, scope): User accepted the persistence task; implementation requested 2026-12-29 with `--project DIR` copy-back plus diff, `--out` override, hostile-copy hardening and no model cost in tests.
- L2 (2026-12-29, tests): added `boot/test-relay` cases for hostile host trees (symlink/dir symlink, FIFO, hard link, sparse > cap, ESC/newline/space names), mode caps, entry cap, no overwrite, missing/symlink source root, agent arg/diff/path/no-result/--out behaviour, and a real contained guest that edits/adds/deletes and changes modes; `./boot/test-relay` PASS in 2m48s (no `::1` on host), covering headless and VGA containment plus the new persistence cases. A separate real contained guest with `boot/agent --project ... --display none`, fake loopback upstream, and Ctrl-a x confirmed the interactive launcher collects after QEMU exits and leaves DIR untouched.
- L3 (2026-12-29, live OpenCode Go run): one `boot/agent --project DIR --display none` session (60-request default budget; 8 HTTP 200 relay responses) edited `sum.c`, ran `mk`, and exited via Ctrl-a x. The result directory held `6.out`, `sum.6`, `sum.c`, `mkfile`; the diff showed the `sum.c` edit and both binary build outputs; DIR was byte-identical. Key file was read only by the relay; no key printed or read by the test.
- L4 (2026-12-29, gate): reviewed the protected diff vs `gate-approved`: `boot/agent`, `boot/check` (adds `boot/persist.py` to PROTECTED), `boot/persist.py`, `boot/relay`, `boot/test-relay` only; AGENTS.md lists `persist.py` as protected. Per the standing 2026-12-26 authorization, re-signed and moved `gate-approved` locally to `f836ee792d0d` (signed commit `f836ee7`); tag not pushed.
- L5 (2026-12-29, check): `./boot/check` PASS in 206.9s with gate `f836ee792d0d`: p9lint clean on 175 changed files, rc/mk guest checks, and `boot/test` all pass. This task-file update is the only later change; protected paths still match the tag.
- L6 (2026-12-30, user run): The user ran `--project` from their Mac over FreeRDP; result collected at `results/20261230-000746`, with `hola.c`, `mkfile`, and binaries in the diff, while the original stayed untouched. They confirmed the mouse no longer grabs: "esta bien como esta. solo preguntaba. pero no se. aveces mi codigo lo voy a quere subir a git. o voy a tener un proyecto." Open friction, not approved: `--project` rejects `.git`; the agent does not load a personal home. "me parece bien. ojala no se me ovlide."
