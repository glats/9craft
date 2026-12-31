# Using the agent on a project

From the checkout, start an interactive session:

```sh
./boot/agent
```

In the QEMU window, type the message, press Enter, then press Ctrl-D to send it. Close the QEMU window, or press Ctrl-A then `x` in the terminal that launched it.

To work on a project, pass a directory outside this checkout:

```sh
./boot/agent --project ~/Project/mi-app/src
```

The agent works on a copy that the guest cannot use to modify `~/Project/mi-app/src` while the session runs. Before booting, the host snapshots exactly what will be staged into a private host temporary directory that the guest cannot reach; after QEMU exits it collects the guest tree and builds the diff against that staged snapshot, not against the live original. The collected copy and diff are kept during review under `${XDG_STATE_HOME:-~/.local/state}/9craft/results/<timestamp>/` as `project/` and `diff`.

By default the launcher prints the diff and asks on the host terminal (`/dev/tty`, with stdin and stdout both terminals, separate from QEMU) to type exactly `yes`. Only `yes` changes the original directory. `yes` applies every addition, edit, deletion and directory change shown in the diff, including binary and large build outputs, which are shown explicitly by path as binary/large markers. Modified files keep their original modes, new files get mode `0600`, new directories get `0700`, and no new execute bits are added. No Git commit, push, hook, attribute or external diff driver runs; `.git` is never read, changed or applied, while regular `.gitignore` edits are included. Every affected destination is checked against the staged snapshot first: a concurrent host edit, addition, removal, type change, symlink, hard link or directory substitution produces conflicts before any write and leaves unrelated host changes untouched; ancestor directories must also keep their baseline mode, owner and group. The reviewed result tree and file digests are pinned before the diff is shown and rechecked after `yes`, so any content or structure change during review refuses all writes. The apply is staged with temporary files and safe creates/renames/unlinks, but it is not a transaction across paths: an I/O failure can leave a reported partial apply, and concurrent host writes between the final checks and the final create/rename/unlink are only detected to the extent practical.

If you answer anything else, send EOF, run without an interactive terminal, or collection is incomplete/failed/skipped/capped, or a preflight conflict refuses the apply, no writes occur and the original is left untouched; the collected copy and diff stay under the printed `result:` and `diff:` paths whenever anything prevents a clean apply. A later I/O failure during the apply itself is not rolled back: it reports the operations already applied, may leave that listed partial work in the original, and preserves the result for review; a retry then conflicts honestly if those partial changes remain. Declined or preserved results are never applied automatically later: review them or rerun a session from the original. A successful apply, or a complete no-op with nothing to apply, removes only this run's collected result directory; earlier results are never cleaned up. Use `--out NEW_DIR` for explicit export-only: it writes `NEW_DIR/project` and `NEW_DIR/diff`, prints both paths, and never prompts or modifies the original, even on a terminal. The next session starts from the original directory.

`--project` accepts the root of a Git repository: `.git` (a directory or a worktree gitfile, at any depth) is omitted when staging, collecting and diffing, and the original `.git` is never modified or loaded. Regular `.gitignore` files at the root or in nested directories are copied into the guest, returned after guest edits, and shown in the diff without interpreting their patterns or invoking Git; a `.gitignore` that is a directory, symlink or special file is refused at staging. Any other dot-prefixed name (including `.env`), any symlink component on the project path, and any path that names `.git` or a directory inside it are still refused (`boot/relay`), including unnormalized `foo/.git/../src` and symlinked parent directories, so a repository with other dotfiles still needs a source subdirectory such as `~/Project/mi-app/src`. The project path itself must be outside the checkout, must not contain the checkout or the home directory, and must not have any dot-prefixed component; the default result location must also be outside both the project and the checkout before any result directory is created.

The agent does not load a personal Plan 9 home. `plan9home` is loaded only by `./boot/qemu -vga -home DIR` (`boot/qemu`).

## Asking one question from a shell

To leave the agent window and get a plain `rc` shell, type `/quit`, press Enter, then press Ctrl-D. The same window then shows a `%` prompt. To open a second `rio` window instead, move the pointer to the desktop, press and hold mouse button 3, choose `New`, drag a rectangle and release; the new window also starts a `%` shell.

From either shell, ask the configured model one question:

```sh
llm 'explain what catclock.c does'
```

Standard input can be added to the question, or used as the question:

```sh
cat /usr/glenda/project/sum.c | llm 'explain this function'
llm < /usr/glenda/project/sum.c
```

`llm` asks one question in a fresh read-only session over `/n/llm` (`claude9fs`), prints only the final answer to standard output ending in one newline, sends tool progress to standard error, and hangs the session up afterwards. With a question in the arguments and a terminal on standard input, it does not wait for input; a pipe or redirected file is added to the question. The model can read files with its tools, but every approval is denied automatically, so a call cannot wait on an approval prompt and cannot write files. On a provider or relay error, `llm` writes the error to standard error and exits non-zero. Use `claudetalk` for file edits; `llm` is for questions and filtering standard input.

## Plumbing text to the model

From either shell after `/quit`, send a plumb message explicitly addressed to the `llm` port. The message data becomes standard input for the same one-shot `llm` filter:

```sh
echo 'explain this function' | plumb -i -d llm
cat /usr/glenda/project/sum.c | plumb -i -d llm
plumb -i -d llm < /usr/glenda/project/sum.c
```

The plumber's rule starts `/usr/glenda/bin/rc/llmplumb` on the first explicit message; it keeps `/mnt/plumb/llm` open and reads each message's data as input (never as shell syntax), runs `llm` over `/n/llm`, and opens a new scrolling `rio` window labelled `llm`. The window shows tool progress, the answer, or any provider error, then stays open with an `rc` prompt; close it with the window menu when done. From an Acme window, selecting code and executing `>plumb -i -d llm` in its tag uses the same path, and the reply appears in the new `rio` window rather than Acme's `+Errors`. Only messages whose destination is explicitly set to `llm` use this rule; ordinary file, URL, man-page and Acme plumbing keep their existing rules and never call the model on their own. The user confirmed this workflow in a real guest session on 2026-12-30: from the after-`/quit` shell, `plumb -i -d llm` opened the new `rio` window, showed a Spanish answer about `tee`, and returned the `rc` prompt.

## Asking a question from Acme

After `/quit`, leave the guest agent and start Acme from the shell:

```sh
window -scroll acme
```

Open a project file in Acme, then select the code you want to ask about with the left mouse button. In that file window's tag, type `>llm explain this code`. Select the full command and middle-button drag across it to execute it. Acme's `+Errors` window shows both tool progress and the answer; the selected source stays in place and is not replaced. The user confirmed this workflow, including keyboard input, with Mac/FreeRDP.

## Keyboard layout

The graphical guest (`./boot/agent` and `./boot/qemu -vga`) loads the Latin American map `/sys/lib/kbmap/la` at boot, before `rio` or the agent starts. Because `/dev/kbmap` belongs to the guest's single `kbdfs` and is shared by all windows, the layout applies to the agent window, the plain `rc` shell left after `/quit`, and new `rio` windows.

The map is an overlay on the default US map: the key where a US keyboard has `;` types `ñ`, the `=` key types `¿` (Shift: `¡`), and `AltGr`+`q` types `@` (`AltGr` is the right Alt key; its layer also gives `|`, `~`, `[`, `]`, `{`, `}`, `\`, etc.).

To choose another layout, pass a file name from `/sys/lib/kbmap` (for example `de`, `es`, or `colemak`):

```sh
./boot/agent --kbmap es
```

The default is `la`; `--kbmap us` loads nothing and keeps the default US layout. `./boot/qemu -vga` has the same default and accepts `-kbmap NAME`; the layout is set on the guest kernel command line, so it does not touch a personal `-home` directory. A wrong or missing name is refused before QEMU starts.

Accents are typed with 9front's compose key, not a dead key: the left `Alt` key is compose (`sys/man/6/keyboard`), followed by a sequence from `/lib/keyboard`. For example, press and release left `Alt`, then `'` (on the Latin American map this is the key left of `¿`), then `a` to get `á`; the table lists `'a` for `á` (`00E1`), and `Alt` `x` `e` `1` `;` types the same rune by hexadecimal value. The right `Alt` (`AltGr`) selects the map's `altgr` layer instead and is not compose. See `sys/src/cmd/aux/kbdfs/kbdfs.c` (`runeproc`) and `sys/src/cmd/aux/kbdfs/mklatin.c`.
