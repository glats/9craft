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

The agent works on a copy. On exit, the result is saved under `${XDG_STATE_HOME:-~/.local/state}/9craft/results/<timestamp>/`, with the guest's files in `project/` and a unified diff in the `diff` file. Use `--out NEW_DIR` to choose a new output directory. The original project is never changed: review and copy back any files you want to keep. The next session starts from the original directory, so it will not see changes left only in the saved result.

`--project` rejects paths with dot-prefixed names (including `.git`) and symlinks (`boot/relay`). Keep Git metadata at the repository root and pass a source subdirectory, such as `~/Project/mi-app/src`.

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

`llm` asks one question in a fresh read-only session over `/n/llm` (`claude9fs`), prints the answer to standard output, and hangs the session up afterwards. With a question in the arguments and a terminal on standard input, it does not wait for input; a pipe or redirected file is added to the question. The model can read files with its tools, but every approval is denied automatically, so a call cannot wait on an approval prompt and cannot write files. On a provider or relay error, `llm` writes the error to standard error and exits non-zero. Use `claudetalk` for file edits; `llm` is for questions and filtering standard input.
