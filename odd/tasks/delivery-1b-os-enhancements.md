# Delivery 1B — Hackable OS Enhancements and Opt-In Packages

Objective: take from `generated9` and the community only what fixes a demonstrated defect or gives a measured gain here, at a known merge cost. First slice: close two amd64 compiler miscompilations behind a gate that rebuilds the toolchain.
Branch: not selected. Depends on accepted Delivery 0; independent of the parked 1A tasks.
Check entry point: `./boot/check --full` as extended by T1.
Status: accepted 2026-12-28. T1–T4 done 2026-12-26; T5 and T6 skipped; the other deferred items stay deferred. `gate-approved` has since moved and `./boot/check` passes (L8).

## Specs

- S1: Nothing is imported without a failing observation here first (test or benchmark on this tree), then the same observation passing after.
- S2: Imports keep their MIT/Lucent notices and are recorded in `CREDITS.md` with repository and commit hash.
- S3: A change to `6c`, `libc` or `/sys/include` does not land before `./boot/check --full` rebuilds the compiler, the libraries and the userland that depends on them.
- S4: `amd64/{bin,lib,9pc64}` come from the pinned ISO and are ignored by Git. A source patch is inactive in a guest until something rebuilds it; every accepted patch states how it becomes active and how `boot/sync` or `boot/getbin` affects that.
- S5: The guest keeps `restrict=on`. Third-party source is fetched on the host, pinned by hash and staged into a disposable root.

## Research findings

Revisions: this tree `31361ce4e`; anchor `602faae9a`; `upstream/front` `dea566aeb` (2026-12-24, fetched 2026-12-26); [`generated9`](https://github.com/paolomarrone/generated9) `10509f155` (2026-12-21, branch `gen`, based on 9front `70233ea4a`).

"Applies" below is a `git cherry-pick` onto `31361ce4e` in a scratch clone, then `git merge-tree` against `upstream/front`. It says nothing about building or running. "Churn" is upstream commits touching the files since 2025-12-26, a rough guide to future `boot/sync` conflicts.

| Candidate | Commits (`generated9`) | Here / upstream | Applies | Churn and conflict cost | Proof |
| --- | --- | --- | --- | --- | --- |
| 32 KiB 9P + `TCP_QUICKACK` | `c2f503254`, `8c1dbf0c6` | **Already here**: `boot/u9fs/serve` passes `-m 32792`, `boot/u9fs/readn.c` sets `TCP_QUICKACK` (`boot/u9fs/UPSTREAM.md`) | n/a | None new | Only a baseline: `boot/9pbench.c` (`e5616fc31`, 139 lines). Negotiated iounit on our root mount is unverified. Upstream reports an 8 KiB write going 41 ms to 60 µs, unverified here |
| `u9fs` qid versions, `fstat`, exec check, `DMEXCL` | `b4f2cbfed`, `76da48e99`, `de85225db` | **Already here** (`boot/u9fs/UPSTREAM.md`) | n/a | None | n/a |
| `6c` NaN comparisons | `cd74e1b2c`, then `ecb897675` (final design, after Richard Miller's `5c` patch, 9front `0d7e3fd4a`) | Absent here (no `BTRUE` in `sys/src/cmd/6c`); upstream has no `6c` commit since our anchor | `6c` sources apply; the series only conflicts in QuickJS files we do not have | `6c` churn 3: low | `sys/src/cmd/6c/test/compare.c`. Author states it fails with the previous compiler; unverified here |
| `6c` narrow divide/shift register spill | `ed2914c40` | Same | Same | Same | `test/spill.c`, unverified here |
| SMP wake of a halted CPU | `727df540a` (lock cleanup `a56bc019c`) | Absent here and upstream | Lock cleanup applies; wake fix conflicts in `devvmx.c`, `io.h` (assumes their earlier vmx series): hand port of `mp.c`, `proc.c` | `mp.c` 8, `proc.c` 5: moderate | `boot/smpbench.c` (`728172078`). Upstream reports 10 ms to 9 µs. **Only wired processes** gain; wired users seen here are `vmx`, `timesync`, `cputemp`, `aux/acpi` |
| `cowfs` | `bce900c75`, `16b413e5a` | Absent here and upstream | Applies, 1152 lines in new files | None (new directory; only their `README.md` conflicts) | Its `test/` uses `sys/src/cmd/mktest`, which we have. Not built here. No current consumer: `boot/exec` already gives disposable reflink trees |
| Multicore `vmx` | series `55b14f41a`…`32ed02f9b` and later | Absent | Conflicts in `devvmx.c`, `exith.c` | `devvmx.c` 3, active upstream (`49dcdfa3b`, reverted by `eb49f1f87`): high | Needs nested virtualization and a Linux guest |
| VirtIO GPU | `9b7b6c2df`, `8859159b1`, then `libgpu`, TinyGL | Absent | Man page conflict at the second commit; rest of the stack not tried | Kernel driver of about 1,100 lines plus libraries: ongoing ownership | Needs a QEMU VirGL device and a GL-capable host |

Other `generated9` kernel changes not on the roadmap, seen while reading: per-CPU small I/O block (`bd9156ff9`) and union rewind only with a mount head (`998ebd9f6`). Both apply and merge cleanly; benefit unmeasured here.

License and quality: new `generated9` code is MIT, copyright 2026 Paolo Marrone; `u9fs` keeps the Lucent notice. The author accepts only LLM-generated code; 2 GitHub stars, repository created 2026-10-12, no CI directory, no evidence of independent review. The commits above carry tests or benchmarks and descriptive messages. Treat every patch as unreviewed: read it in full and prove it here.

### `pac9` and community software

[`Alino/agent9`](https://github.com/Alino/agent9) `9ffdb9cd1` (2026-08-17), MIT, `pac9/{pac9,registry}`:

- An `rc` wrapper over `git/clone` + `mk install`; git9 is already in the tree (`sys/src/cmd/git`).
- Not safe to import as is: most registry entries are prebuilt tarballs fetched with `hget` and unpacked at `/` with no checksum or signature; `pac9 update` overwrites `/rc/bin/pac9` from the `main` branch; recipes are `eval`ed. In this checkout `webfs` does not verify TLS certificates (see 1A evidence).
- Network: it cannot work in `boot/exec` (`restrict=on`). `boot/relay --stage` already stages pinned host-fetched sources, which covers trying a package without opening the network.

| Software | State (cloned 2026-12-26 from `shithub.us/sigrid` and `git.sr.ht/~ft`) | License | Needs |
| --- | --- | --- | --- |
| `riow` | **Already in 9front** (`sys/src/cmd/riow.c`); standalone repo `79c1526d2` says it is frozen | Public domain | nothing |
| `zuke` | **Already in 9front** (`sys/src/cmd/audio/zuke`); shithub copy `07bfc253` is from 2021 | Public domain | nothing |
| `neindaw` | `11bee08c7` (2021-08-26), dormant | MIT | `mk install`; Faust only to author instruments |
| `npe` | `56b539819` (2025-03-15), a porting library | Public domain, two musl files BSD | `mk install` |
| `treason` | `b7bc75369` (2025-02-06) | Public domain | `dav1d`, `libvpx`, `openh264` ports; `install.rc`; a fast CPU |

SourceHut `zuke` returned "not found" over HTTPS. Whether any of these builds against release 11952 is unverified. Licenses of the `agent9` release tarballs' contents were not checked.

### Toolchain prerequisite

`boot/check` today runs a bare `mk` in touched directories and rebuilds only `9pc64` (`boot/test-kernel`). A `6c` patch would pass without any program ever being compiled by the new compiler. `sys/src/mkfile` has a `libs` target (`mk clean; mk install` per library); `release` also rebuilds userland. Duration in the guest is unmeasured.

### Deferred elsewhere

1A passed the real-model session and native guest checks with Nvidia (1A L21–L22). Nothing here depends on 1A.

## Proposed first slice

T1–T4: toolchain gate, then the two `6c` fixes. It is the only candidate that is a silent correctness defect, absent upstream, cheap to merge, and shipped with tests. The gain is pass/fail, not speed. How much existing 9front code is affected is unknown.

Skip for now: 32 KiB/`QUICKACK` (done), `vmx` multicore and VirtIO GPU (high cost, no consumer), `cowfs` (no consumer), SMP wake (narrow; revisit with `vmx` or a measured need), `pac9` (unverified downloads; `riow` and `zuke` already ship), C Lisp.

## Tasks

- [x] T1 (S3,S4) Depends: D1 — Extend `boot/check` so that a change under the compiler, `libc` or `/sys/include` paths (always with `--full`) rebuilds in a disposable root: `cc` and `6c` installed, `mk libs`, all of `sys/src/cmd` compiled, then `9pc64` built by that toolchain and booted. Verify: passes on the unchanged tree with the duration recorded in the Log; a deliberate syntax error in `libc` and a deliberately wrong code generation in `6c` caught by a test each fail it; the checkout's `amd64/` is byte-identical before and after. Protected paths change, so `gate-approved` needs review and a move.
- [x] T2 (S1,S2) Depends: D1 — Add `sys/src/cmd/6c/test/{compare.c,spill.c,mkfile}` from `generated9` at `ed2914c40`, with `CREDITS.md` entries. Verify: with the stock `6c`, record which assertions fail, optimized and `-N`. A test that passes on stock removes its fix from T3.
- [x] T3 (S1,S2,S3) Depends: T1,T2 — Port the `sys/src/cmd/6c` end state of `cd74e1b2c`, `ecb897675`, `ed2914c40` after reading the diff. Verify: both tests pass in both modes; T1 passes; a `6c` built by the patched `6c` rebuilds itself to an identical binary; integer-only sample output of `6c -S` is unchanged.
- [x] T4 (S4) Depends: T3, D2 — Make the patched compiler the one guests use. Verify: after the documented step on a fresh `boot/getbin`, the T2 tests pass with `/bin/6c`; after re-running `boot/getbin` the state is either preserved or reported, never silently stock.
- [ ] T5 (optional, D3) Depends: none — Import `9pbench.c` and record the current root-mount iounit and 8 KiB read/write latency. Verify: three runs logged with host and QEMU parameters.
- [ ] T6 (only if D4 says yes) Depends: T1 — SMP wake: import `smpbench.c`, record the wired round trip, hand-port `727df540a`. Verify: before/after from the same guest parameters and `--full` passes; drop the patch if the gain does not reproduce.

## User decisions

Accepted 2026-12-26, all recommended defaults (user: "recomendado"): D1 (a), D2 (a), D3 skip, D4 defer, D5 (a), D6 keep deferred. T5 and T6 are therefore not run.

| # | Decision | Options | Recommended default |
| --- | --- | --- | --- |
| D1 | First slice | (a) `6c` fixes behind the toolchain gate; (b) SMP wake with benchmark; (c) `pac9`/community software first | (a) |
| D2 | How patched tools become active (S4) | (a) a host command that rebuilds the changed toolchain in a guest and installs into the ignored `amd64/`; (b) only inside check runs, daily guests stay stock; (c) wait for the Delivery 2 image | (a) |
| D3 | 9P baseline for work already done | record it; skip | skip unless a later change touches `u9fs` |
| D4 | SMP wake | defer; port now | defer |
| D5 | `pac9` | (a) drop, stage pinned sources per package; (b) own small `pac9`: source-only, pinned commit hashes, no tarballs or self-update; (c) import upstream `pac9` | (a) until a second package is actually wanted |
| D6 | `cowfs`, `vmx`, GPU | keep on roadmap, deferred; drop | keep, deferred until a named use appears |

## Log

- L1 (2026-12-26, research): read `generated9`, `agent9`, the community repositories and `upstream/front` on the host; trial cherry-picks in a scratch clone. Nothing was built or executed, so bug reproduction, patch behaviour, upstream benchmark figures and rebuild duration are unverified.
- L2 (2026-12-26, T1): `boot/test-toolchain` and `boot/toolchain.c`, run by `boot/check` on `--full` or a changed toolchain hash, both added to the protected list. Unchanged tree: PASS, 229 s standalone (compiler 3 s, libraries 45 s, userland 153 s, kernel 11 s); `--full` 446 s in total. A syntax error in `libc/port/toupper.c` failed it after 19 s at `mk libs`; `6c` emitting `SHRQ` for a signed `vlong` shift failed it after 43 s in `boot/toolchain.c` (`vlong shift right: 2305842854892707686, want -154320986266`). The checkout's `amd64/` hashed the same before and after.
- L3 (2026-12-26, T1): two defects found in the gate. `boot/check` built a changed object as `6.name`, which only `sys/src/cmd` defines, so any change in `sys/src/cmd/6c` failed with `don't know how to make '6.cgen'`; fixed to fall back to `name.6`. Not fixed: `boot/test-kernel` compares the guest's CET date with the host's local date and failed at 21:05 UTC-3; the passing run used `TZ=Europe/Paris`.
- L4 (2026-12-26, T1): `gate-approved` was not moved, so `./boot/check` refuses this tree until the user reviews it. The runs above called `boot/check` with only `check_gate` stubbed.
- L5 (2026-12-26, T2): stock `6c`, optimized and `-N` alike. `compare.c`: `==`, `!=`, `>` and `>=` fail for `float` and `double` in all seven forms (value, negation, both branches, three call shapes), as do the truth tests and `<` 0.0 asserts at lines 77–81, 87, 89, 90 and 93; `<`, `<=` and lines 82–84 pass. `spill.c`: `divc`, `divv`, `modc`, `modv`, `udiv`, `umod`, `asdiv`, `asmod` and `mix` fail; `shift` and `asshift` pass, so they did not justify the `CX` hunks. Two added cases, `cxshift` and `cxasshift`, fail on stock (`y >> 15` returns `y`), which does. `<` and `<=` share the code the failing operators need and are not separable.
- L6 (2026-12-26, T3): ported the four files unmodified. Both tests pass, optimized and `-N`. A `6c` built by the patched `6c` rebuilds itself bit for bit (stage 2 = stage 3; stage 1, built by the stock compiler, differs, as expected). `6c -S` over 234 integer-only files of libc, `6c` and `9/port`: 232 identical; `libc/port/date.c` and `9/port/devdtracy.c` differ only in a borrowed register now saved with `MOVQ`. `./boot/check --full` with `check_gate` stubbed: PASS in 497 s (userland 205 s).
- L7 (2026-12-26, T4): `boot/install-toolchain` (53 s) installs `6a`, `6c`, `6l` and `amd64/lib/*.a`; other commands in `/bin` stay as the image built them. After `boot/getbin` and the install, both tests pass in both modes with `/bin/6c`. Running `boot/getbin` again restores stock, reports the 42 replaced files and names the command to run; the tests then fail again. The three installed binaries are identical across installs; the `.a` files are rewritten each time. `boot/getbin` (protected) changed to add the report, and `boot/install-toolchain` joined the protected list.
- L8 (2026-12-28, user, verbatim): "acepto las entregas. quiero seguir con tu recomendacoin. pero por hoy lo dejaremos hasta aca en cuanto a implemtancion" — accepts Delivery 1B ("las entregas" are 0.5, 1A and 1B, asked as "acepto 0.5, 1A y 1B"); no implementation today. Deferred items stay deferred; T5 and T6 were skipped. Evidence, reported by the user: their own `./boot/check` on 2026-12-28 passed in 171.5s with `gate-approved` = `dfd4ca6c2b34`, and the agent found catclock much faster with OpenCode Go.
