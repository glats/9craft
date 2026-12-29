# Delivery 0.5 — Upstream release sync

Objective: a newer official 9front release is noticed within a week and arrives as a reviewed pull request, never as an unattended merge.
Branch: `main` (user-authorized commits and pushes). Depends on accepted Delivery 0.
Check entry point: the checks below; `./boot/check` remains the repository gate.

## Use

```sh
./boot/sync --latest     # pinned and latest release
./boot/sync --dry-run    # everything but the push and the pull request
./boot/sync              # opens sync/9front-N as a pull request
```

Merge that pull request with a merge commit, after reviewing `boot/iso.pin`, and then move `gate-approved`.

## Specs

- S1: The newest release number is the highest `9front-N.amd64.iso.gz` listed at `https://9front.org/iso/`; its name, date and sha256 come from the release page found through `releases/index.atom`. (`releases/feed.json` is not valid JSON: the titles carry unescaped quotes.)
- S2: `.github/workflows/upstream-release.yml` runs weekly and on manual dispatch, and keeps one open issue labelled `upstream-sync`, editing it when it exists. The dispatch input `simulate_release_id` replaces the pinned number for tests.
- S3: `boot/sync` works only in a clone under `${XDG_CACHE_HOME:-$HOME/.cache}/9craft/sync/`. It verifies the published sha256, picks the upstream commit whose `sys/src` equals the image's (no differing blob; checkout-only files must match the `distproto` skip rule; among those, fewest image-only files and commit count equal to the release number), merges it on `sync/9front-N`, commits the new pin and `CREDITS.md`, runs `./boot/check --full` and opens the pull request. A conflict, checksum or source mismatch, or failed check stops it and keeps the clone.
- S4: `boot/check` refuses an unapproved pin, so the clone gets a local, unpushed `gate-approved` tag equal to the real one plus the new `boot/iso.pin`. Any other protected difference still fails, and the real tag is never touched.
- S5: Squash and rebase merging are disabled on `glats/9craft`.

## Tasks

- [x] T1 (S1,S2) — Workflow. Verify: a simulated old pin creates one issue, a second run does not duplicate it, the test issue is closed with a note.
- [x] T2 (S1,S3,S4) — `boot/sync`. Verify: a disposable clone anchored to the previous release reaches the pull request step with `--dry-run` and a passing `boot/check --full`; a conflict and a source mismatch stop it.
- [x] T3 (S5) — Repository merge settings.
- [x] T4 (S4) — Protect `boot/sync`. Verify: the protected diff from `gate-approved` is only the list entry and `boot/sync`; `./boot/check` passes after the tag moves.

## Log

- L1 (2026-12-26, T2): In a disposable clone pinned to release 11554 (tree at upstream `b14ee58b`, count 11544, plus this fork's files), `./boot/sync --dry-run` matched `602faae9a` (9097 identical, 0 differing, 149 image-only, 23 checkout-only), merged it, installed the runtime, passed `boot/check --full` in 237.0s and printed the pull request. With a conflicting local edit it stopped at the merge (exit 1) and refused to reuse the kept clone (exit 2). An altered image blob stopped the commit match. The clone was deleted.
- L2 (2026-12-26, unverified): the push and `gh pr create` step has not run; the first real release will exercise it. A checksum mismatch path was not forced. GitHub disables scheduled workflows in a public repository after 60 days without activity.
- L3 (2026-12-26, T1): at `52052004b`, two dispatches with `simulate_release_id=11554` (runs 52026476040, 52026538913) left exactly one issue, #1; a dispatch without it (run 52026622436) reported `pinned 11952, latest 11952: nothing to do`. #1 was closed with a note. The cron trigger has not fired yet.
- L4 (2026-12-26, T3): the repository now reports `allow_squash_merge=false`, `allow_rebase_merge=false`, `allow_merge_commit=true`.
- L5 (2026-12-26, T4): the user reviewed `boot/sync` in full, accepted it and asked for it to be protected. `git diff gate-approved HEAD` over the protected paths showed only the new list line in `boot/check` and `boot/sync` (389 lines). At `2a7bd48f8` the agent re-signed and moved `gate-approved` under the standing authorization (Delivery 0 L31), not pushed; `./boot/check` passed in 213.2s, kernel check skipped on an unchanged hash. Still open from L2 and L3: the push and `gh pr create` path has never run, and the weekly schedule has not fired.
- L6 (2026-12-28, user, verbatim): "acepto las entregas. quiero seguir con tu recomendacoin. pero por hoy lo dejaremos hasta aca en cuanto a implemtancion" — accepts Delivery 0.5 ("las entregas" are 0.5, 1A and 1B, asked as "acepto 0.5, 1A y 1B"); no implementation today. The push and `gh pr create` path stays untested until a new release (L2, L5). Evidence, reported by the user: their own `./boot/check` on 2026-12-28 passed in 171.5s with `gate-approved` = `dfd4ca6c2b34`, and the agent found catclock much faster with OpenCode Go.
