"""Copy a guest project back safely and diff it against the original.

The guest is untrusted: entries are walked with directory descriptors and
O_NOFOLLOW, only regular single-link files and directories are copied, modes
are rebuilt rather than inherited, sizes and entry counts are capped, and
anything skipped is reported.  The diff is pure Python difflib over the two
trees, never Git, and escapes terminal control characters.
"""
import difflib
import errno
import os
import shutil
import stat
import time
import unicodedata
from pathlib import Path

MAX_FILE_BYTES = 16 << 20
MAX_TOTAL_BYTES = 128 << 20
MAX_ENTRIES = 4096
MAX_DEPTH = 32
DIFF_MAX_FILE = 1 << 20
DIFF_MAX_DEPTH = 64
O_FLAGS = os.O_CLOEXEC | getattr(os, "O_NOFOLLOW", 0)


def _strerror(error):
    return error.strerror or type(error).__name__


def _has_git_component(path):
    return ".git" in Path(os.fsdecode(path)).parts


def host_project_path(path):
    """Validate an explicit host path without resolving it; return its absolute form."""
    raw = Path(os.fsdecode(path))
    if ".git" in raw.parts:
        raise ValueError("must not contain .git")
    expanded = raw.expanduser()
    if ".git" in expanded.parts:
        raise ValueError("must not contain .git")
    absolute = expanded if expanded.is_absolute() else Path.cwd() / expanded
    prefix = Path(absolute.anchor)
    for part in absolute.parts[1:]:
        if part == ".git":
            raise ValueError("must not contain .git")
        prefix = prefix / part
        if prefix.is_symlink():
            raise ValueError("must not contain symlinks")
    return Path(os.path.normpath(absolute))


def _escaped(data, path=False, keep_tab=False):
    """Decode bytes for display, escaping controls and invalid UTF-8."""
    text = data.decode("utf-8", "surrogateescape")
    out = []
    for char in text:
        point = ord(char)
        if char == "\\" and path:
            out.append("\\\\")
        elif char == "\t" and keep_tab:
            out.append(char)
        elif char == "\n":
            out.append("\\n")
        elif char == "\r":
            out.append("\\r")
        elif char == "\t":
            out.append("\\t")
        elif point < 0x20 or point == 0x7f:
            out.append(f"\\x{point:02x}")
        elif 0xdc80 <= point <= 0xdcff:
            out.append(f"\\x{point - 0xdc00:02x}")
        elif 0x80 <= point < 0xa0 or unicodedata.category(char) in (
                "Cc", "Cf", "Cs", "Co", "Cn"):
            out.append(f"\\u{point:04x}" if point > 0xff else f"\\x{point:02x}")
        else:
            out.append(char)
    return "".join(out)


def display_rel(rel):
    """Display a relative tuple of byte names safely on a terminal."""
    if not rel:
        return "."
    return "/".join(_escaped(part, path=True) for part in rel)


class Report:
    def __init__(self):
        self.files = 0
        self.bytes = 0
        self.dirs = 0
        self.skipped = []


class _Collector:
    def __init__(self, base_exec, skip_git=False):
        self.report = Report()
        self.base_exec = base_exec
        self.skip_git = skip_git
        self.entries = 0

    def skip(self, rel, reason):
        self.report.skipped.append((tuple(rel), reason))

    def run(self, srcfd, outfd):
        return self.copy_dir(srcfd, outfd, (), 0)

    def copy_dir(self, srcfd, outfd, prefix, depth):
        if depth > MAX_DEPTH:
            self.skip(prefix, f"depth limit {MAX_DEPTH} reached")
            return True
        try:
            entries = os.scandir(srcfd)
        except OSError as error:
            self.skip(prefix, "cannot list directory: " + _strerror(error))
            return True
        try:
            with entries:
                for entry in entries:
                    if self.entries >= MAX_ENTRIES:
                        self.skip(prefix, f"entry limit {MAX_ENTRIES} reached; "
                                          "remaining entries not inspected")
                        return False
                    self.entries += 1
                    name = os.fsencode(entry.name)
                    rel = prefix + (name,)
                    if name in (b".", b"..") or b"/" in name or b"\0" in name:
                        self.skip(rel, "invalid name")
                        continue
                    if self.skip_git and name == b".git":
                        self.skip(rel, "reserved .git")
                        continue
                    try:
                        info = os.stat(name, dir_fd=srcfd, follow_symlinks=False)
                    except OSError as error:
                        self.skip(rel, "cannot stat: " + _strerror(error))
                        continue
                    if stat.S_ISLNK(info.st_mode):
                        self.skip(rel, "symlink")
                    elif stat.S_ISDIR(info.st_mode):
                        if not self._directory(srcfd, outfd, name, rel, info, depth):
                            return False
                    elif stat.S_ISREG(info.st_mode):
                        self._file(srcfd, outfd, name, rel, info)
                    else:
                        self.skip(rel, "special file")
        except OSError as error:
            self.skip(prefix, "cannot read directory: " + _strerror(error))
        return True

    def _directory(self, srcfd, outfd, name, rel, info, depth):
        try:
            os.mkdir(name, 0o700, dir_fd=outfd)
            child_out = os.open(name, os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                                dir_fd=outfd)
        except OSError as error:
            self.skip(rel, "cannot create directory: " + _strerror(error))
            return True
        try:
            os.fchmod(child_out, 0o700)
            try:
                child_src = os.open(name, os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                                    dir_fd=srcfd)
            except OSError as error:
                self.skip(rel, "cannot open directory: " + _strerror(error))
                return True
            try:
                current = os.fstat(child_src)
                if (not stat.S_ISDIR(current.st_mode)
                        or (current.st_dev, current.st_ino)
                        != (info.st_dev, info.st_ino)):
                    self.skip(rel, "changed during copy")
                    return True
                self.report.dirs += 1
                return self.copy_dir(child_src, child_out, rel, depth + 1)
            finally:
                os.close(child_src)
        finally:
            os.close(child_out)

    def _file(self, srcfd, outfd, name, rel, info):
        if info.st_nlink != 1:
            self.skip(rel, "hard link")
            return
        if info.st_size > MAX_FILE_BYTES:
            self.skip(rel, f"file too large ({info.st_size} bytes; "
                           f"limit {MAX_FILE_BYTES})")
            return
        if self.report.bytes + info.st_size > MAX_TOTAL_BYTES:
            self.skip(rel, f"total size limit ({MAX_TOTAL_BYTES} bytes) reached")
            return
        try:
            source = os.open(name, os.O_RDONLY | O_FLAGS, dir_fd=srcfd)
        except OSError as error:
            self.skip(rel, "cannot open: " + _strerror(error))
            return
        try:
            current = os.fstat(source)
            if (not stat.S_ISREG(current.st_mode)
                    or (current.st_dev, current.st_ino)
                    != (info.st_dev, info.st_ino)):
                self.skip(rel, "changed during copy")
                return
            if current.st_nlink != 1:
                self.skip(rel, "hard link")
                return
            if current.st_size > MAX_FILE_BYTES:
                self.skip(rel, f"file too large ({current.st_size} bytes; "
                               f"limit {MAX_FILE_BYTES})")
                return
            if self.report.bytes + current.st_size > MAX_TOTAL_BYTES:
                self.skip(rel, f"total size limit ({MAX_TOTAL_BYTES} bytes) reached")
                return
            try:
                target = os.open(name, os.O_WRONLY | os.O_CREAT | os.O_EXCL | O_FLAGS,
                                 0o600, dir_fd=outfd)
            except OSError as error:
                self.skip(rel, "cannot create: " + _strerror(error))
                return
            try:
                copied = 0
                problem = None
                while True:
                    room = MAX_FILE_BYTES - copied
                    if room <= 0:
                        if os.read(source, 1):
                            problem = f"file grew past size limit ({MAX_FILE_BYTES} bytes)"
                        break
                    chunk = os.read(source, min(65536, room))
                    if not chunk:
                        break
                    if self.report.bytes + copied + len(chunk) > MAX_TOTAL_BYTES:
                        problem = f"total size limit ({MAX_TOTAL_BYTES} bytes) reached"
                        break
                    copied += len(chunk)
                    try:
                        view = memoryview(chunk)
                        while view:
                            view = view[os.write(target, view):]
                    except OSError as error:
                        problem = "write failed: " + _strerror(error)
                        break
                if problem is None and copied != current.st_size:
                    problem = (f"size changed while copying "
                               f"({current.st_size} -> {copied})")
                if problem is not None:
                    os.close(target)
                    target = -1
                    try:
                        os.unlink(name, dir_fd=outfd)
                    except OSError:
                        pass
                    self.skip(rel, problem)
                    return
                allowed = self.base_exec.get(rel, 0) & 0o100
                exec_bits = (current.st_mode & 0o100) & allowed
                try:
                    os.fchmod(target, 0o600 | exec_bits)
                except OSError as error:
                    self.skip(rel, "cannot set mode: " + _strerror(error))
                self.report.files += 1
                self.report.bytes += copied
            finally:
                if target >= 0:
                    os.close(target)
        finally:
            os.close(source)


def _exec_map(base, skip_git=False):
    modes = {}
    if skip_git and _has_git_component(base):
        return modes
    try:
        root = os.open(os.fsencode(base), os.O_RDONLY | os.O_DIRECTORY | O_FLAGS)
    except OSError:
        return modes

    def walk(fd, prefix, depth):
        if depth > MAX_DEPTH:
            return
        try:
            with os.scandir(fd) as entries:
                for entry in entries:
                    name = os.fsencode(entry.name)
                    if name in (b".", b"..") or b"/" in name or b"\0" in name:
                        continue
                    if skip_git and name == b".git":
                        continue
                    try:
                        info = os.stat(name, dir_fd=fd, follow_symlinks=False)
                    except OSError:
                        continue
                    if stat.S_ISDIR(info.st_mode):
                        try:
                            child = os.open(name, os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                                            dir_fd=fd)
                        except OSError:
                            continue
                        try:
                            walk(child, prefix + (name,), depth + 1)
                        finally:
                            os.close(child)
                    elif stat.S_ISREG(info.st_mode):
                        modes[prefix + (name,)] = info.st_mode & 0o111
        except OSError:
            return

    try:
        walk(root, (), 0)
    finally:
        os.close(root)
    return modes


def collect(source, dest, exec_base=None, skip_git=False):
    """Copy source into a new dest directory, never following links.

    dest must not exist.  exec_base, when given, caps executable bits: a file
    receives execute permission only if both it and the same path in exec_base
    were executable, and never beyond the original's bits.
    When skip_git is set, entries named .git are omitted at any depth without
    being opened or followed, and a source path containing .git is refused.
    """
    report = Report()
    dest_bytes = os.fsencode(dest)
    os.mkdir(dest_bytes, 0o700)
    try:
        outfd = os.open(dest_bytes, os.O_RDONLY | os.O_DIRECTORY | O_FLAGS)
    except BaseException:
        shutil.rmtree(dest_bytes, ignore_errors=True)
        raise
    try:
        os.fchmod(outfd, 0o700)
        blocked = skip_git and _has_git_component(source)
        base_exec = (_exec_map(exec_base, skip_git=skip_git)
                     if exec_base is not None and not blocked else {})
        if blocked:
            report.skipped.append(((), "reserved .git path"))
        else:
            try:
                srcfd = os.open(os.fsencode(source),
                                os.O_RDONLY | os.O_DIRECTORY | O_FLAGS)
            except OSError as error:
                report.skipped.append(((), "source is not a readable directory: "
                                           + _strerror(error)))
            else:
                try:
                    collector = _Collector(base_exec, skip_git=skip_git)
                    collector.run(srcfd, outfd)
                    report = collector.report
                finally:
                    os.close(srcfd)
    except BaseException:
        os.close(outfd)
        shutil.rmtree(dest_bytes, ignore_errors=True)
        raise
    else:
        os.close(outfd)
    return report


def _tree_files(root, label, skipped, skip_git=False):
    files = {}
    if skip_git and _has_git_component(root):
        skipped.append(((), f"{label}: reserved .git path"))
        return files
    try:
        root_fd = os.open(os.fsencode(root),
                          os.O_RDONLY | os.O_DIRECTORY | O_FLAGS)
    except OSError as error:
        skipped.append(((), f"{label}: {_strerror(error)}"))
        return files

    def walk(fd, prefix, depth):
        if depth > DIFF_MAX_DEPTH:
            skipped.append((prefix, f"{label}: depth limit {DIFF_MAX_DEPTH} reached"))
            return
        try:
            with os.scandir(fd) as entries:
                for entry in entries:
                    name = os.fsencode(entry.name)
                    rel = prefix + (name,)
                    if name in (b".", b"..") or b"/" in name or b"\0" in name:
                        skipped.append((rel, f"{label}: invalid name"))
                        continue
                    if skip_git and name == b".git":
                        continue
                    try:
                        info = os.stat(name, dir_fd=fd, follow_symlinks=False)
                    except OSError as error:
                        skipped.append((rel, f"{label}: cannot stat: {_strerror(error)}"))
                        continue
                    if stat.S_ISDIR(info.st_mode):
                        try:
                            child = os.open(name, os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                                            dir_fd=fd)
                        except OSError as error:
                            skipped.append((rel, f"{label}: cannot open directory: "
                                                 + _strerror(error)))
                            continue
                        try:
                            walk(child, rel, depth + 1)
                        finally:
                            os.close(child)
                    elif stat.S_ISREG(info.st_mode):
                        files[rel] = info.st_size
                    else:
                        skipped.append((rel, f"{label}: non-regular entry"))
        except OSError as error:
            skipped.append((prefix, f"{label}: cannot read directory: "
                                     + _strerror(error)))

    try:
        walk(root_fd, (), 0)
    finally:
        os.close(root_fd)
    return files


def _open_regular(root, rel):
    dirfd = os.open(os.fsencode(root), os.O_RDONLY | os.O_DIRECTORY | O_FLAGS)
    try:
        for part in rel[:-1]:
            child = os.open(part, os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                            dir_fd=dirfd)
            os.close(dirfd)
            dirfd = child
        fd = os.open(rel[-1], os.O_RDONLY | O_FLAGS, dir_fd=dirfd)
    finally:
        os.close(dirfd)
    try:
        info = os.fstat(fd)
        if not stat.S_ISREG(info.st_mode):
            raise OSError(errno.EINVAL, "not a regular file")
    except BaseException:
        os.close(fd)
        raise
    return fd


def _read_limited(root, rel, limit):
    fd = _open_regular(root, rel)
    try:
        chunks = []
        total = 0
        while total <= limit:
            chunk = os.read(fd, min(65536, limit + 1 - total))
            if not chunk:
                break
            chunks.append(chunk)
            total += len(chunk)
        return b"".join(chunks)
    finally:
        os.close(fd)


def _same_stream(original, result, rel):
    left = _open_regular(original, rel)
    try:
        right = _open_regular(result, rel)
        try:
            buf_a = buf_b = b""
            while True:
                if not buf_a:
                    buf_a = os.read(left, 65536)
                if not buf_b:
                    buf_b = os.read(right, 65536)
                if not buf_a and not buf_b:
                    return True
                if not buf_a or not buf_b:
                    return False
                count = min(len(buf_a), len(buf_b))
                if buf_a[:count] != buf_b[:count]:
                    return False
                buf_a = buf_a[count:]
                buf_b = buf_b[count:]
        finally:
            os.close(right)
    finally:
        os.close(left)


def _text_lines(data):
    if not data:
        return []
    parts = data.split(b"\n")
    trailing = parts[-1] == b""
    if trailing:
        parts = parts[:-1]
    lines = [_escaped(part, path=False, keep_tab=True) + "\n" for part in parts]
    if not trailing:
        lines.append("\\ No newline at end of file\n")
    return lines


def _unified(original, result, rel, added=False, deleted=False):
    name = display_rel(rel)
    if added:
        before, after = [], _text_lines(result)
        fromfile, tofile = "/dev/null", f"b/{name}"
    elif deleted:
        before, after = _text_lines(original), []
        fromfile, tofile = f"a/{name}", "/dev/null"
    else:
        before, after = _text_lines(original), _text_lines(result)
        fromfile, tofile = f"a/{name}", f"b/{name}"
    lines = list(difflib.unified_diff(before, after, fromfile=fromfile,
                                      tofile=tofile, lineterm="\n"))
    if not lines:
        lines = [f"--- {fromfile}\n", f"+++ {tofile}\n"]
    return lines


def diff_trees(original, result, skip_git=False):
    """Return (diff_text, skipped) comparing original and result trees."""
    skipped = []
    before = _tree_files(original, "original", skipped, skip_git=skip_git)
    after = _tree_files(result, "result", skipped, skip_git=skip_git)
    lines = []
    for rel in sorted(set(before) | set(after)):
        name = display_rel(rel)
        in_before = rel in before
        in_after = rel in after
        if in_before and in_after:
            old_size = before[rel]
            new_size = after[rel]
            if old_size == new_size:
                try:
                    if _same_stream(original, result, rel):
                        continue
                except OSError as error:
                    skipped.append((rel, "cannot compare: " + _strerror(error)))
                    lines.append(f"Binary files a/{name} and b/{name} differ\n")
                    continue
            if old_size > DIFF_MAX_FILE or new_size > DIFF_MAX_FILE:
                lines.append(f"Files a/{name} and b/{name} differ (too large to diff: "
                             f"{old_size} -> {new_size} bytes)\n")
                continue
            try:
                old = _read_limited(original, rel, DIFF_MAX_FILE)
                new = _read_limited(result, rel, DIFF_MAX_FILE)
            except OSError as error:
                skipped.append((rel, "cannot read: " + _strerror(error)))
                lines.append(f"Binary files a/{name} and b/{name} differ\n")
                continue
            if len(old) > DIFF_MAX_FILE or len(new) > DIFF_MAX_FILE:
                lines.append(f"Files a/{name} and b/{name} differ (too large to diff)\n")
            elif b"\0" in old or b"\0" in new:
                lines.append(f"Binary files a/{name} and b/{name} differ\n")
            else:
                lines.extend(_unified(old, new, rel))
        elif in_after:
            size = after[rel]
            if size > DIFF_MAX_FILE:
                lines.append(f"Files /dev/null and b/{name} differ "
                             f"(too large to diff: {size} bytes)\n")
                continue
            try:
                new = _read_limited(result, rel, DIFF_MAX_FILE)
            except OSError as error:
                skipped.append((rel, "cannot read: " + _strerror(error)))
                lines.append(f"Binary files /dev/null and b/{name} differ\n")
                continue
            if b"\0" in new:
                lines.append(f"Binary files /dev/null and b/{name} differ\n")
            else:
                lines.extend(_unified(b"", new, rel, added=True))
        else:
            size = before[rel]
            if size > DIFF_MAX_FILE:
                lines.append(f"Files a/{name} and /dev/null differ "
                             f"(too large to diff: {size} bytes)\n")
                continue
            try:
                old = _read_limited(original, rel, DIFF_MAX_FILE)
            except OSError as error:
                skipped.append((rel, "cannot read: " + _strerror(error)))
                lines.append(f"Binary files a/{name} and /dev/null differ\n")
                continue
            if b"\0" in old:
                lines.append(f"Binary files a/{name} and /dev/null differ\n")
            else:
                lines.extend(_unified(old, b"", rel, deleted=True))
    return "".join(lines), skipped


def write_diff(original, result, output, skip_git=False):
    text, skipped = diff_trees(original, result, skip_git=skip_git)
    data = text.encode("utf-8")
    path = os.fsencode(output)
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | O_FLAGS, 0o600)
    try:
        os.fchmod(fd, 0o600)
        view = memoryview(data)
        while view:
            view = view[os.write(fd, view):]
    except BaseException:
        os.close(fd)
        try:
            os.unlink(path)
        except OSError:
            pass
        raise
    else:
        os.close(fd)
    return skipped


def results_root():
    base = os.environ.get("XDG_STATE_HOME") or Path.home() / ".local" / "state"
    return Path(base) / "9craft" / "results"


def create_result_dir(explicit=None, stamp=None):
    """Create and return a new result directory; never reuse an existing one."""
    if explicit is not None:
        path = Path(os.path.abspath(os.path.expanduser(str(explicit))))
        if os.path.lexists(path):
            raise FileExistsError(f"result directory already exists: {path}")
        path.parent.mkdir(parents=True, exist_ok=True)
        os.mkdir(path, 0o700)
        os.chmod(path, 0o700)
        return path
    root = results_root()
    root.mkdir(parents=True, exist_ok=True)
    if stamp is None:
        stamp = time.strftime("%Y%m%d-%H%M%S", time.localtime())
    for number in range(1, 10000):
        name = stamp if number == 1 else f"{stamp}-{number}"
        path = root / name
        try:
            os.mkdir(path, 0o700)
        except FileExistsError:
            continue
        os.chmod(path, 0o700)
        return path
    raise OSError("too many result directories with the same timestamp")
