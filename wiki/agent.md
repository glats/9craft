# Using the agent on a project

From the checkout, start an interactive session:

```sh
./boot/agent
```

In the QEMU window, press Enter to send a message; press Ctrl-D to finish the message. Close the QEMU window, or press Ctrl-A then `x` in the terminal that launched it.

To work on a project, pass a directory outside this checkout:

```sh
./boot/agent --project ~/Project/mi-app/src
```

The agent works on a copy. On exit, the result is saved under `${XDG_STATE_HOME:-~/.local/state}/9craft/results/<timestamp>/`, with the guest's files in `project/` and a unified diff in the `diff` file. Use `--out NEW_DIR` to choose a new output directory. The original project is never changed: review and copy back any files you want to keep. The next session starts from the original directory, so it will not see changes left only in the saved result.

`--project` rejects paths with dot-prefixed names (including `.git`) and symlinks (`boot/relay`). Keep Git metadata at the repository root and pass a source subdirectory, such as `~/Project/mi-app/src`.

The agent does not load a personal Plan 9 home. `plan9home` is loaded only by `./boot/qemu -vga -home DIR` (`boot/qemu`).
