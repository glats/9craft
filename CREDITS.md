# Credits and provenance

`9craft` is a personal fork of 9front, the Plan 9 from Bell Labs continuation
maintained by the 9front project. Everything that makes the operating system
work is theirs. What this repository adds is a development and verification
harness for agent-assisted work, plus local OS patches.

## Upstream

| | |
| --- | --- |
| Project | 9front — "the plan fell off" |
| Site | <https://9front.org/> |
| Repository | `git://git.9front.org/plan9front/9front` (clone also `gits://`) |
| Branch | `front` |
| Commit anchored in this fork | `602faae9a52f342a40b086d10b23c71c82dd52d7` |
| Commit date | 2026-07-29T17:51:08Z |
| Commit subject | `git/commit: fix typo in git/commit -p` |
| Commit count | 11952 (`git rev-list --count`) |

The historical repository path `git://git.9front.org/plan9front/plan9front`
is frozen at 2025-10-10, shares no history with the anchored commit, and must
not be used. The live repository is `git://git.9front.org/plan9front/9front`.

## Bootstrap image

| | |
| --- | --- |
| Release | 11952 "THIS WAS SUPPOSED TO BE FUN" (2026-08-02) |
| URL | <http://9front.org/iso/9front-11952.amd64.iso.gz> |
| Compressed size | 239.1 MiB |
| SHA256 (compressed, `.iso.gz`) | `59ba79f1304f02c1aae573b337fa2569fc78027ce8e4c2056c4117e971025b91` |
| Uncompressed size | 481.3 MiB (504643584 bytes) |
| SHA256 (uncompressed, `.iso`) | `ee90b5e8a8d6b4ee8ad950322f91e338f698dae18c7f5e5800a650bbfa173fd9` |

The compressed checksum is published by 9front on the release page and was
verified against the bytes served by 9front.org. The uncompressed checksum
above is computed locally from that verified archive; 9front publishes no
separate checksum for the raw `.iso`. `boot/iso.pin` records both.

The release number 11952 is the upstream commit count, and the anchored commit
is the one at that count.

## How the anchor was verified against the image

The image was built with `disk/mk9660 -c9j` from `sys/lib/dist/mkfile`, so its
file contents are the release tree. The ISO carries an ISO9660 tree and a
Joliet tree (no Rock Ridge), so the Joliet names are the authoritative ones.

Every file under `sys/src` in the ISO was hashed as a git blob and compared
with the same paths at the anchored commit:

| Result | Count |
| --- | --- |
| Byte-identical | 9097 |
| Content differs | 0 |
| Present in ISO only | 149 |
| Present in checkout only | 23 |

Neither difference column is a content mismatch:

- The 23 checkout-only files are awk test fixtures named `p.1`, `t.0`, `t.a`,
  `td.1`, `expected.p.1` and similar. The release build excludes them: the
  proto file `sys/lib/sysconfig/proto/distproto` carries
  `sys/src skip=\.(out|orig|([ao]?[0125678vqki]?))$`, intended to drop object
  files, which also matches these data-file suffixes. All 23 match that rule.
- The 149 ISO-only files are generated during a release build and are tracked
  by neither the anchored commit nor upstream `front` today: compiler tables
  (`sys/src/cmd/*c/enam.c`, `7l/cnam.c`), parsers (`awkgram.c`, `proctab.c`),
  Raspberry Pi and Reform boot blobs and `boot.scr` files, the unpacked
  `arnold-fixes` test corpus, 87 `foo*` leftovers from a test run performed
  while the image was assembled, and similar build output.

Two content probes rule out the neighbouring commits: `sys/src/cmd/git/commit`
in the image is `92aaac08…`, the anchor's blob, while the parent commit
`a2fe2c4` carries `c1618080…`; and `sys/src/cmd/ip/torrent.c` in the image is
`4e3a84d4…`, the anchor's blob, while the next commit after the anchor changes
it.

The full comparison, including the script used and the difference lists, is
kept outside the repository at
`${XDG_CACHE_HOME:-$HOME/.cache}/9craft/work/`.

Reproduce the essential check with:

	git rev-parse HEAD                 # 602faae9a52f342a40b086d10b23c71c82dd52d7
	git hash-object sys/src/cmd/git/commit
	# extract the ISO outside the repo and hash the same paths

## Sync policy

Upstream is merged, never rebased, so local history stays intact.

A merge from `upstream/front` happens only together with a newer official
release image, in one pull request that `./boot/sync` prepares:

1. download the new ISO and record its URL and checksums in `boot/iso.pin`;
2. extract it outside the repository and compare its `sys/src` against the
   new candidate commit until the only differences are the two artifact
   classes documented above;
3. merge `upstream/front` up to that commit into `main`;
4. update `CREDITS.md` with the new commit, date and image, and refresh the
   bootstrap binaries from the new image.

Merging ahead of the image is what breaks this fork: the kernel, the libraries
in `amd64/lib`, the headers in `amd64/include`, and the compiled binaries in
`amd64/bin` all come from one image, and a tree that is newer than the image
mismatches the guest's compiler and libraries. `boot/getbin` verifies the
image against `boot/iso.pin`, so the pin and the tree must agree.

## Diskless boot workflow and host u9fs

`boot/qemu`, `boot/getbin`, `boot/mkdirs` and `boot/profile` adapt the diskless
checkout boot of [rsc/plan9](https://github.com/rsc/plan9) at
`13bd0c334646e584ddecc1b7b106c0183b164273` (`boot/qemu` there starts `u9fs`
for a QEMU user-networking guest). `boot/LICENSE.rsc` preserves that tree's
MIT notice and Plan 9 Foundation copyright. `paolomarrone/generated9`
<https://github.com/paolomarrone/generated9> supplied the multiboot layout,
the 32 KiB `u9fs` message size and the guest runtime layout.

`boot/u9fs` vendors `sys/src/cmd/unix/u9fs` from that same revision with the
`generated9` adaptations plus a `.git` deny guard and a read-only guard for the
host-executed `boot/` and `tools/` trees; `boot/u9fs/UPSTREAM.md` records the
exact changes. The original Lucent permission notice is
`boot/u9fs/LICENSE`:

```text
The authors of this software are Bob Flandrena, Ken Thompson,
Rob Pike, and Russ Cox.

		Copyright (c) 1992-2002 by Lucent Technologies.

Permission to use, copy, modify, and distribute this software for any
purpose without fee is hereby granted, provided that this entire notice
is included in all copies of any software which is or includes a copy
or modification of this software and in all copies of the supporting
documentation for such software.

THIS SOFTWARE IS BEING PROVIDED "AS IS", WITHOUT ANY EXPRESS OR IMPLIED
WARRANTY.  IN PARTICULAR, NEITHER THE AUTHORS NOR LUCENT TECHNOLOGIES MAKE ANY
REPRESENTATION OR WARRANTY OF ANY KIND CONCERNING THE MERCHANTABILITY
OF THIS SOFTWARE OR ITS FITNESS FOR ANY PARTICULAR PURPOSE.
```

Bootstrap binaries extracted from the pinned image in `boot/iso.pin` are not
committed; the image's own licenses apply.

## generated9 amd64 compiler tests and fixes

`sys/src/cmd/6c/test` comes from
[`paolomarrone/generated9`](https://github.com/paolomarrone/generated9) at
`ed2914c408a9`. Local changes: the `mkfile` builds `../6.out` when it is
missing, and `spill.c` adds the `cxshift` and `cxasshift` cases, because the
imported shift cases pass with the stock compiler.

The changes to `6c/{cgen.c,gc.h,peep.c,txt.c}` are the `sys/src/cmd/6c` end
state of its commits `cd74e1b2c`, `ecb897675` and `ed2914c40`, unmodified. The
handling of negated floating-point comparisons (the `BTRUE` flag) follows
Richard Miller's `5c-nan-cmp` design, integrated into 9front by cinap_lenrek in
commit `0d7e3fd4a27a8494d8e513b43cac12b7d9b9dea6`; that code stays under the
upstream licenses.

New generated9 contributions are MIT licensed; its notice:

```text
Copyright (c) 2026 Paolo Marrone

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## Copyright and licensing

9front is distributed under the MIT license. The authoritative statement is
upstream's own `lib/legal/NOTICE`; read it and the files it points to rather
than relying on this summary:

- `lib/legal/mit` — the MIT text; copyright Plan 9 Foundation and the 9front
  authors.
- `lib/legal/NOTICE` — scope of the MIT grant, plus the exceptions: the Lucida
  fonts, the Ghostscript fonts and program (GPL / Aladdin Free Public
  License), and the Source and Terminus fonts (SIL Open Font License).
- `lib/legal/contributing` — submission terms for new code.
- Scattered `COPYING`, `COPYRIGHT`, `LICENSE` and `NOTICE` files for bundled
  third-party code.

`LICENSE` in this repository is a short pointer to those files, not a
replacement for them. Local changes made by this fork fall under the same MIT
terms, per `lib/legal/NOTICE`, unless a file states otherwise.
