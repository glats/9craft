# Personal home in the VM

Status: implemented, awaiting user review of the protected diff (`boot/qemu`, `boot/test`).

`./boot/qemu -vga -home ~/Project/plan9home`. A private mount namespace
(`unshare`, util-linux) puts `~/.local/state/9craft/home/<source path>` over
`usr/glenda` for that QEMU and its u9fs only. Needs unprivileged user namespaces.

## Evidence (2026-12-26)

- `./boot/test` passes, including the home isolation cases.
- `glats/plan9home` boots to rio with its `riostart` windows (stats, faces, acme).

## plan9home on this release (its repository was not changed)

- `lib/profile`: `nh` does not exist, one error line at boot; the rest continues.
- `bin/rc/riostart`: `acme.dump` is not in the repository, so acme reports
  "can't open load file" and opens the home directory.
- `bin/rc/gmail`: the imap.gmail.com certificate is not trusted (no thumbprint).
  `upas/fs` also reports that exclusive-use files are unsupported on this 9P root.
- `bin/rc/ix`: runs, but ix.io answers with an "under construction" page.
- All scripts and the profile parse. Not exercised: `vrun` (VM images absent),
  `vnc` (LAN host), `gridchat` (server), `fullupdate` (rebuilds the system),
  `irc`, `vtb` and `clear` inside a rio window.
