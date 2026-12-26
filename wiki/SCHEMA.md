# wiki schema

Small, verifiable notes about this fork. Not documentation of Plan 9 — the
manual is `sys/man` and it is the source of truth. A page here exists only to
save the next agent a discovery.

## Rules

- **One fact per sentence, and it must be checkable.** Name the page
  (`rc(1)`), the file (`sys/src/cmd/rc/lex.c`), or the command that shows it.
  If you cannot point at one, do not write it.
- **No duplication.** The root `AGENTS.md` owns the contract, the directory map
  and the Unix table; the zone files own their tree. A concept page links to
  them and adds only what is missing. Never restate a table.
- **Terse.** No preamble, no "in this section", no marketing. A page that fits
  on one screen is the target; a page that does not is two pages.
- **Add, then index.** A new page gets one line in `index.md` in the same
  change. `log.md` gets one line: date, what changed, why.
- **Correct, do not patch.** A wrong note is deleted and replaced. No "UPDATE:"
  blocks; the log records what changed.
- **Never describe the harness's internals.** `./boot/check` and `./boot/exec`
  are covered where an agent needs them (root `AGENTS.md`); their source is the
  reference for anything deeper.

## Shape

	wiki/
	  SCHEMA.md      this file
	  index.md       one line per page
	  log.md         append-only, newest last
	  concepts/      one topic per file
