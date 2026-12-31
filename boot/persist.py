"""Copy a guest project back safely and diff it against the original.

The guest is untrusted: entries are walked with directory descriptors and
O_NOFOLLOW, only regular single-link files and directories are copied, modes
are rebuilt rather than inherited, sizes and entry counts are capped, and
anything skipped is reported.  The diff is pure Python difflib over the two
trees, never Git, and escapes terminal control characters.
"""
import difflib
import errno
import hashlib
import os
import secrets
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


def check_stage_location(path, checkout, home=None):
    checkout = Path(checkout)
    home = Path.home() if home is None else Path(home)
    if path.is_relative_to(checkout) or checkout.is_relative_to(path) \
            or home.is_relative_to(path):
        raise ValueError("must be outside the checkout and must not contain "
                         "it or the home directory")
    return path


def project_source_path(source, checkout, home=None):
    path = host_project_path(source)
    check_stage_location(path, checkout, home)
    if any(part.startswith(".") for part in path.parts):
        raise ValueError("must not contain dot-prefixed path components")
    return path


class Entry:
    __slots__ = ("kind", "mode", "dev", "ino", "nlink", "size",
                 "mtime_ns", "ctime_ns", "uid", "gid")

    def __init__(self, kind, mode, dev, ino, nlink, size,
                 mtime_ns=0, ctime_ns=0, uid=0, gid=0):
        self.kind = kind
        self.mode = mode
        self.dev = dev
        self.ino = ino
        self.nlink = nlink
        self.size = size
        self.mtime_ns = mtime_ns
        self.ctime_ns = ctime_ns
        self.uid = uid
        self.gid = gid


class Baseline:
    __slots__ = ("root", "entries", "root_entry")

    def __init__(self, root, entries, root_entry):
        self.root = root
        self.entries = entries
        self.root_entry = root_entry


class ApplyResult:
    __slots__ = ("applied", "conflicts", "error")

    def __init__(self):
        self.applied = []
        self.conflicts = []
        self.error = None


class _Conflict(Exception):
    pass


def _entry_from_stat(info, size=0):
    return Entry("file" if stat.S_ISREG(info.st_mode) else
                 "dir" if stat.S_ISDIR(info.st_mode) else "other",
                 stat.S_IMODE(info.st_mode) & 0o777,
                 info.st_dev, info.st_ino, info.st_nlink, size,
                 info.st_mtime_ns, info.st_ctime_ns,
                 info.st_uid, info.st_gid)


def _open_root_dir(path):
    absolute = Path(os.path.abspath(os.fsdecode(path)))
    fd = os.open(absolute.anchor or "/",
                 os.O_RDONLY | os.O_DIRECTORY | os.O_CLOEXEC)
    try:
        for part in absolute.parts[1:]:
            child = os.open(part, os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                            dir_fd=fd)
            os.close(fd)
            fd = child
        return fd
    except BaseException:
        os.close(fd)
        raise


def _snapshot_error(rel, message):
    return OSError(errno.EINVAL, f"{display_rel(rel)}: {message}")


def _copy_snapshot_file(srcfd, outfd, name, rel, info, entries):
    source = os.open(name, os.O_RDONLY | O_FLAGS, dir_fd=srcfd)
    try:
        before = os.fstat(source)
        if not stat.S_ISREG(before.st_mode) \
                or (before.st_dev, before.st_ino) != (info.st_dev, info.st_ino):
            raise _snapshot_error(rel, "changed during snapshot")
        entry = _entry_from_stat(before, before.st_size)
        target = os.open(name, os.O_WRONLY | os.O_CREAT | os.O_EXCL | O_FLAGS,
                         0o600, dir_fd=outfd)
        try:
            copied = 0
            while True:
                chunk = os.read(source, 65536)
                if not chunk:
                    break
                copied += len(chunk)
                view = memoryview(chunk)
                while view:
                    view = view[os.write(target, view):]
            after = os.fstat(source)
            fields = ("st_dev", "st_ino", "st_mode", "st_nlink", "st_size",
                      "st_mtime_ns", "st_ctime_ns")
            if any(getattr(before, field) != getattr(after, field)
                   for field in fields) or copied != before.st_size:
                raise _snapshot_error(rel, "changed during snapshot")
            os.fchmod(target, entry.mode)
        finally:
            os.close(target)
        entries[rel] = entry
    finally:
        os.close(source)


def _snapshot_dir(srcfd, outfd, prefix, entries):
    try:
        with os.scandir(srcfd) as listing:
            names = sorted(os.fsencode(entry.name) for entry in listing)
    except OSError as error:
        raise _snapshot_error(prefix, "cannot read directory: "
                              + _strerror(error))
    for name in names:
        rel = prefix + (name,)
        if name in (b".", b"..") or b"/" in name or b"\0" in name:
            raise _snapshot_error(rel, "invalid name")
        if name == b".git":
            continue
        try:
            info = os.stat(name, dir_fd=srcfd, follow_symlinks=False)
        except OSError as error:
            raise _snapshot_error(rel, "cannot stat: " + _strerror(error))
        if name == b".gitignore" and not stat.S_ISREG(info.st_mode):
            raise _snapshot_error(rel, ".gitignore is not a regular file")
        if name.startswith(b".") and name != b".gitignore":
            raise _snapshot_error(rel, "hidden name not allowed")
        if stat.S_ISLNK(info.st_mode):
            raise _snapshot_error(rel, "symlink not allowed")
        if stat.S_ISDIR(info.st_mode):
            entry = _entry_from_stat(info)
            entries[rel] = entry
            try:
                os.mkdir(name, 0o700, dir_fd=outfd)
                child_out = os.open(name,
                                    os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                                    dir_fd=outfd)
            except OSError as error:
                raise _snapshot_error(rel, "cannot create directory: "
                                      + _strerror(error))
            try:
                os.fchmod(child_out, 0o700)
                try:
                    child_src = os.open(name,
                                        os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                                        dir_fd=srcfd)
                except OSError as error:
                    raise _snapshot_error(rel, "cannot open directory: "
                                          + _strerror(error))
                try:
                    current = os.fstat(child_src)
                    if not stat.S_ISDIR(current.st_mode) \
                            or (current.st_dev, current.st_ino) \
                            != (info.st_dev, info.st_ino):
                        raise _snapshot_error(rel, "changed during snapshot")
                    _snapshot_dir(child_src, child_out, rel, entries)
                    current = os.fstat(child_src)
                    if (current.st_dev, current.st_ino) \
                            != (info.st_dev, info.st_ino):
                        raise _snapshot_error(rel, "changed during snapshot")
                finally:
                    os.close(child_src)
                os.fchmod(child_out, entry.mode)
            finally:
                os.close(child_out)
        elif stat.S_ISREG(info.st_mode):
            _copy_snapshot_file(srcfd, outfd, name, rel, info, entries)
        else:
            raise _snapshot_error(rel, "special file not allowed")


def _discard_tree(path):
    path = os.fsencode(path)
    for root, dirs, files in os.walk(path):
        try:
            os.chmod(root, 0o700)
        except OSError:
            pass
    shutil.rmtree(path, ignore_errors=True)


def capture_baseline(source, dest):
    """Snapshot the project that will be staged, omitting .git entries."""
    source = Path(os.path.abspath(os.fsdecode(source)))
    if _has_git_component(source):
        raise OSError(errno.EINVAL, "source path contains .git")
    dest_bytes = os.fsencode(dest)
    os.mkdir(dest_bytes, 0o700)
    entries = {}
    try:
        srcfd = _open_root_dir(source)
        try:
            info = os.fstat(srcfd)
            if not stat.S_ISDIR(info.st_mode):
                raise OSError(errno.ENOTDIR, "source is not a directory")
            root_entry = _entry_from_stat(info)
            outfd = os.open(dest_bytes, os.O_RDONLY | os.O_DIRECTORY | O_FLAGS)
            try:
                os.fchmod(outfd, 0o700)
                _snapshot_dir(srcfd, outfd, (), entries)
            finally:
                os.close(outfd)
            os.chmod(dest_bytes, root_entry.mode)
        finally:
            os.close(srcfd)
    except BaseException:
        _discard_tree(dest_bytes)
        raise
    return Baseline(Path(dest), entries, root_entry)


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


def _scan_tree(root, label, skipped, skip_git=False):
    entries = {}
    if skip_git and _has_git_component(root):
        skipped.append(((), f"{label}: reserved .git path"))
        return entries
    try:
        root_fd = os.open(os.fsencode(root),
                          os.O_RDONLY | os.O_DIRECTORY | O_FLAGS)
    except OSError as error:
        skipped.append(((), f"{label}: {_strerror(error)}"))
        return entries

    def walk(fd, prefix, depth):
        if depth > DIFF_MAX_DEPTH:
            skipped.append((prefix, f"{label}: depth limit {DIFF_MAX_DEPTH} reached"))
            return
        try:
            with os.scandir(fd) as listing:
                for entry in listing:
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
                        entries[rel] = _entry_from_stat(info)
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
                        entries[rel] = _entry_from_stat(info, info.st_size)
                    else:
                        skipped.append((rel, f"{label}: non-regular entry"))
        except OSError as error:
            skipped.append((prefix, f"{label}: cannot read directory: "
                                     + _strerror(error)))

    try:
        walk(root_fd, (), 0)
    finally:
        os.close(root_fd)
    return entries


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
    before = _scan_tree(original, "original", skipped, skip_git=skip_git)
    after = _scan_tree(result, "result", skipped, skip_git=skip_git)
    lines = []
    for rel in sorted(set(before) | set(after)):
        name = display_rel(rel)
        old = before.get(rel)
        new = after.get(rel)
        if old is not None and new is not None:
            if old.kind != new.kind:
                lines.append(f"Type changed: a/{name} ({old.kind}) to "
                             f"b/{name} ({new.kind})\n")
                continue
            if old.kind == "dir":
                continue
            old_size = old.size
            new_size = new.size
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
                old_data = _read_limited(original, rel, DIFF_MAX_FILE)
                new_data = _read_limited(result, rel, DIFF_MAX_FILE)
            except OSError as error:
                skipped.append((rel, "cannot read: " + _strerror(error)))
                lines.append(f"Binary files a/{name} and b/{name} differ\n")
                continue
            if len(old_data) > DIFF_MAX_FILE or len(new_data) > DIFF_MAX_FILE:
                lines.append(f"Files a/{name} and b/{name} differ (too large to diff)\n")
            elif b"\0" in old_data or b"\0" in new_data:
                lines.append(f"Binary files a/{name} and b/{name} differ\n")
            else:
                lines.extend(_unified(old_data, new_data, rel))
        elif new is not None:
            if new.kind == "dir":
                lines.append(f"Directory b/{name} added\n")
                continue
            size = new.size
            if size > DIFF_MAX_FILE:
                lines.append(f"Files /dev/null and b/{name} differ "
                             f"(too large to diff: {size} bytes)\n")
                continue
            try:
                new_data = _read_limited(result, rel, DIFF_MAX_FILE)
            except OSError as error:
                skipped.append((rel, "cannot read: " + _strerror(error)))
                lines.append(f"Binary files /dev/null and b/{name} differ\n")
                continue
            if b"\0" in new_data:
                lines.append(f"Binary files /dev/null and b/{name} differ\n")
            else:
                lines.extend(_unified(b"", new_data, rel, added=True))
        else:
            if old.kind == "dir":
                lines.append(f"Directory a/{name} deleted\n")
                continue
            size = old.size
            if size > DIFF_MAX_FILE:
                lines.append(f"Files a/{name} and /dev/null differ "
                             f"(too large to diff: {size} bytes)\n")
                continue
            try:
                old_data = _read_limited(original, rel, DIFF_MAX_FILE)
            except OSError as error:
                skipped.append((rel, "cannot read: " + _strerror(error)))
                lines.append(f"Binary files a/{name} and /dev/null differ\n")
                continue
            if b"\0" in old_data:
                lines.append(f"Binary files a/{name} and /dev/null differ\n")
            else:
                lines.extend(_unified(old_data, b"", rel, deleted=True))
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


def _same_fstat(left, right):
    fields = ("st_dev", "st_ino", "st_mode", "st_nlink", "st_size",
              "st_mtime_ns", "st_ctime_ns")
    return all(getattr(left, field) == getattr(right, field)
               for field in fields)


def _same_fds(left, right):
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


def _file_digest(root, rel):
    fd = _open_regular(root, rel)
    try:
        before = os.fstat(fd)
        if before.st_nlink != 1:
            raise OSError(errno.EINVAL, "hard link")
        hasher = hashlib.sha256()
        total = 0
        while True:
            chunk = os.read(fd, 65536)
            if not chunk:
                break
            hasher.update(chunk)
            total += len(chunk)
        after = os.fstat(fd)
        if total != before.st_size or not _same_fstat(before, after):
            raise OSError(errno.EAGAIN, "changed while reading")
        return hasher.hexdigest(), before
    finally:
        os.close(fd)


class _Plan:
    __slots__ = ("added_files", "modified_files", "deleted_files",
                 "added_dirs", "deleted_dirs", "digests", "result_entries")

    def __init__(self):
        self.added_files = []
        self.modified_files = []
        self.deleted_files = []
        self.added_dirs = []
        self.deleted_dirs = []
        self.digests = {}
        self.result_entries = {}


def _make_plan(baseline, result, conflicts):
    skipped = []
    result_entries = _scan_tree(result, "result", skipped)
    for rel, reason in skipped:
        conflicts.append((rel, reason))
    for rel, entry in result_entries.items():
        if entry.kind == "file" and entry.nlink != 1:
            conflicts.append((rel, "hard link in result"))
        for index, name in enumerate(rel):
            if not name.startswith(b"."):
                continue
            if name == b".gitignore" and index == len(rel) - 1 \
                    and entry.kind == "file":
                continue
            conflicts.append((rel, "hidden or reserved guest path"))
            break
    for rel, base in baseline.entries.items():
        other = result_entries.get(rel)
        if other is not None and base.kind != other.kind:
            conflicts.append((rel, f"type collision: {base.kind} in project, "
                                  f"{other.kind} in result"))
    if conflicts:
        return None
    plan = _Plan()
    plan.result_entries = result_entries
    added = set()
    for rel, entry in result_entries.items():
        base = baseline.entries.get(rel)
        if entry.kind == "dir":
            if base is None:
                plan.added_dirs.append(rel)
                added.add(rel)
            continue
        if base is None:
            plan.added_files.append(rel)
            continue
        if base.kind != "file":
            continue
        try:
            same = base.size == entry.size and _same_stream(baseline.root, result, rel)
        except OSError as error:
            conflicts.append((rel, "cannot compare: " + _strerror(error)))
            continue
        if not same:
            plan.modified_files.append(rel)
    for rel, base in baseline.entries.items():
        if rel in result_entries:
            continue
        if base.kind == "file":
            plan.deleted_files.append(rel)
        elif base.kind == "dir":
            plan.deleted_dirs.append(rel)
    for rel, expected in result_entries.items():
        if expected.kind != "file":
            continue
        try:
            digest, info = _file_digest(result, rel)
        except OSError as error:
            conflicts.append((rel, "cannot read result: " + _strerror(error)))
            continue
        if (info.st_dev, info.st_ino, info.st_size,
                stat.S_IMODE(info.st_mode) & 0o777, info.st_nlink,
                info.st_mtime_ns, info.st_ctime_ns) != (
                expected.dev, expected.ino, expected.size, expected.mode,
                expected.nlink, expected.mtime_ns, expected.ctime_ns):
            conflicts.append((rel, "result changed during planning"))
            continue
        plan.digests[rel] = digest
    if conflicts:
        return None
    plan.added_files.sort()
    plan.modified_files.sort()
    plan.deleted_files.sort()
    plan.added_dirs.sort(key=lambda rel: (len(rel), rel))
    plan.deleted_dirs.sort(key=lambda rel: (len(rel), rel), reverse=True)
    return plan


def _same_dir_info(info, expected):
    return (stat.S_ISDIR(info.st_mode)
            and (info.st_dev, info.st_ino) == (expected.dev, expected.ino)
            and (stat.S_IMODE(info.st_mode) & 0o777) == expected.mode
            and info.st_uid == expected.uid and info.st_gid == expected.gid)


def _open_parent(project, baseline, rel, created=None):
    fd = _open_root_dir(project)
    try:
        info = os.fstat(fd)
        root = baseline.root_entry
        if not _same_dir_info(info, root):
            raise _Conflict("project directory changed")
        for index, part in enumerate(rel[:-1]):
            prefix = rel[:index + 1]
            expected = baseline.entries.get(prefix)
            child = -1
            try:
                if expected is not None:
                    if expected.kind != "dir":
                        raise _Conflict("parent is not a directory")
                    child = os.open(part,
                                    os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                                    dir_fd=fd)
                    current = os.fstat(child)
                    if not _same_dir_info(current, expected):
                        raise _Conflict("parent directory changed")
                elif created is not None and prefix in created:
                    child = os.open(part,
                                    os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                                    dir_fd=fd)
                    current = os.fstat(child)
                    if not _same_dir_info(current, created[prefix]):
                        raise _Conflict("created directory changed")
                else:
                    raise _Conflict("unexpected parent directory")
            except OSError as error:
                if child >= 0:
                    os.close(child)
                raise _Conflict("parent directory unavailable: "
                                + _strerror(error))
            except BaseException:
                if child >= 0:
                    os.close(child)
                raise
            os.close(fd)
            fd = child
        return fd
    except BaseException:
        os.close(fd)
        raise


def _check_absent(parent_fd, name, rel):
    try:
        os.stat(name, dir_fd=parent_fd, follow_symlinks=False)
    except FileNotFoundError:
        return
    except OSError as error:
        raise _Conflict("cannot inspect destination: " + _strerror(error))
    raise _Conflict("destination already exists")


def _verify_live_file_at(parent_fd, name, baseline, rel):
    base = baseline.entries[rel]
    if base.kind != "file":
        raise _Conflict("not a file in baseline")
    try:
        info = os.stat(name, dir_fd=parent_fd, follow_symlinks=False)
    except FileNotFoundError:
        raise _Conflict("file missing")
    except OSError as error:
        raise _Conflict("cannot inspect file: " + _strerror(error))
    if not stat.S_ISREG(info.st_mode):
        raise _Conflict("not a regular file")
    if base.nlink != 1 or info.st_nlink != 1:
        raise _Conflict("hard link")
    if (info.st_dev, info.st_ino) != (base.dev, base.ino):
        raise _Conflict("file replaced")
    if (stat.S_IMODE(info.st_mode) & 0o777) != base.mode:
        raise _Conflict("mode changed")
    if info.st_size != base.size:
        raise _Conflict("content changed")
    try:
        fd = os.open(name, os.O_RDONLY | O_FLAGS, dir_fd=parent_fd)
    except OSError as error:
        raise _Conflict("cannot open file: " + _strerror(error))
    try:
        opened = os.fstat(fd)
        if not stat.S_ISREG(opened.st_mode) \
                or (opened.st_dev, opened.st_ino) != (base.dev, base.ino) \
                or (stat.S_IMODE(opened.st_mode) & 0o777) != base.mode \
                or opened.st_nlink != 1 or opened.st_size != base.size:
            raise _Conflict("file changed")
        base_fd = _open_regular(baseline.root, rel)
        try:
            same = _same_fds(fd, base_fd)
        finally:
            os.close(base_fd)
        after = os.fstat(fd)
        if not _same_fstat(opened, after):
            raise _Conflict("file changed during check")
        if not same:
            raise _Conflict("content changed")
    finally:
        os.close(fd)


def _verify_deleted_contents(fd, prefix, baseline, seen):
    try:
        with os.scandir(fd) as listing:
            names = sorted(os.fsencode(entry.name) for entry in listing)
    except OSError as error:
        raise _Conflict("cannot read directory: " + _strerror(error))
    for name in names:
        rel = prefix + (name,)
        if name in (b".", b"..") or b"/" in name or b"\0" in name:
            raise _Conflict("invalid name")
        base = baseline.entries.get(rel)
        if base is None:
            raise _Conflict(f"unexpected entry {display_rel(rel)}")
        try:
            info = os.stat(name, dir_fd=fd, follow_symlinks=False)
        except OSError as error:
            raise _Conflict("cannot inspect: " + _strerror(error))
        seen.add(rel)
        if base.kind == "dir":
            if not stat.S_ISDIR(info.st_mode):
                raise _Conflict("type changed")
            if (info.st_dev, info.st_ino) != (base.dev, base.ino):
                raise _Conflict("directory replaced")
            if (stat.S_IMODE(info.st_mode) & 0o777) != base.mode:
                raise _Conflict("directory mode changed")
            if info.st_uid != base.uid or info.st_gid != base.gid:
                raise _Conflict("directory owner changed")
            try:
                child = os.open(name,
                                os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                                dir_fd=fd)
            except OSError as error:
                raise _Conflict("cannot open directory: " + _strerror(error))
            try:
                current = os.fstat(child)
                if (current.st_dev, current.st_ino) != (base.dev, base.ino):
                    raise _Conflict("directory replaced")
                _verify_deleted_contents(child, rel, baseline, seen)
            finally:
                os.close(child)
        else:
            _verify_live_file_at(fd, name, baseline, rel)


def _verify_deleted_dir(project, baseline, rel):
    parent = _open_parent(project, baseline, rel)
    try:
        name = rel[-1]
        try:
            info = os.stat(name, dir_fd=parent, follow_symlinks=False)
        except FileNotFoundError:
            raise _Conflict("directory missing")
        except OSError as error:
            raise _Conflict("cannot inspect directory: " + _strerror(error))
        base = baseline.entries[rel]
        if not stat.S_ISDIR(info.st_mode):
            raise _Conflict("not a directory")
        if (info.st_dev, info.st_ino) != (base.dev, base.ino):
            raise _Conflict("directory replaced")
        if (stat.S_IMODE(info.st_mode) & 0o777) != base.mode:
            raise _Conflict("directory mode changed")
        if info.st_uid != base.uid or info.st_gid != base.gid:
            raise _Conflict("directory owner changed")
        try:
            fd = os.open(name,
                         os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                         dir_fd=parent)
        except OSError as error:
            raise _Conflict("cannot open directory: " + _strerror(error))
        seen = set()
        try:
            current = os.fstat(fd)
            if (current.st_dev, current.st_ino) != (base.dev, base.ino):
                raise _Conflict("directory replaced")
            _verify_deleted_contents(fd, rel, baseline, seen)
        finally:
            os.close(fd)
        expected = {key for key in baseline.entries
                    if key[:len(rel)] == rel and key != rel}
        if seen != expected:
            raise _Conflict("directory contents changed")
    finally:
        os.close(parent)


def _verify_result_planned(root, rel, expected, wanted_digest):
    try:
        digest, info = _file_digest(root, rel)
    except OSError as error:
        raise _Conflict("result cannot be read: " + _strerror(error))
    if digest != wanted_digest:
        raise _Conflict("result content changed after review")
    if (info.st_dev, info.st_ino, info.st_size,
            stat.S_IMODE(info.st_mode) & 0o777, info.st_nlink,
            info.st_mtime_ns, info.st_ctime_ns) != (
            expected.dev, expected.ino, expected.size, expected.mode,
            expected.nlink, expected.mtime_ns, expected.ctime_ns):
        raise _Conflict("result changed after review")


def _verify_result_structure(root, plan):
    conflicts = []
    skipped = []
    entries = _scan_tree(root, "result", skipped)
    for rel, reason in skipped:
        conflicts.append((rel, reason))
    if set(entries) != set(plan.result_entries):
        conflicts.append((None, "result structure changed after review"))
        return conflicts
    for rel, expected in plan.result_entries.items():
        actual = entries[rel]
        if (actual.kind, actual.mode, actual.dev, actual.ino, actual.nlink,
                actual.size, actual.mtime_ns, actual.ctime_ns) != (
                expected.kind, expected.mode, expected.dev, expected.ino,
                expected.nlink, expected.size, expected.mtime_ns,
                expected.ctime_ns):
            conflicts.append((rel, "result changed after review"))
            continue
        if expected.kind == "file":
            try:
                _verify_result_planned(root, rel, expected,
                                       plan.digests.get(rel, ""))
            except _Conflict as error:
                conflicts.append((rel, str(error)))
    return conflicts


def _preflight(project, baseline, plan, result):
    conflicts = _verify_result_structure(result, plan)
    if conflicts:
        return conflicts
    try:
        fd = _open_root_dir(project)
        try:
            info = os.fstat(fd)
            root = baseline.root_entry
            if not stat.S_ISDIR(info.st_mode) \
                    or (info.st_dev, info.st_ino) != (root.dev, root.ino):
                raise _Conflict("project directory changed")
        finally:
            os.close(fd)
    except (OSError, _Conflict) as error:
        conflicts.append((None, str(error)))
        return conflicts
    added_set = set(plan.added_dirs)
    deleted_set = set(plan.deleted_dirs)

    def under_new(rel):
        return any(rel[:index] in added_set
                   for index in range(1, len(rel)))

    def under_deleted(rel):
        return any(rel[:index] in deleted_set
                   for index in range(1, len(rel)))

    def check(rel, action):
        try:
            action()
        except _Conflict as error:
            conflicts.append((rel, str(error)))
        except OSError as error:
            conflicts.append((rel, _strerror(error)))

    for rel in plan.added_dirs:
        if under_new(rel):
            continue
        def action(rel=rel):
            parent = _open_parent(project, baseline, rel)
            try:
                _check_absent(parent, rel[-1], rel)
            finally:
                os.close(parent)
        check(rel, action)
    for rel in plan.added_files:
        if under_new(rel):
            continue
        def action(rel=rel):
            parent = _open_parent(project, baseline, rel)
            try:
                _check_absent(parent, rel[-1], rel)
            finally:
                os.close(parent)
        check(rel, action)
    for rel in plan.modified_files:
        def action(rel=rel):
            parent = _open_parent(project, baseline, rel)
            try:
                _verify_live_file_at(parent, rel[-1], baseline, rel)
            finally:
                os.close(parent)
        check(rel, action)
    for rel in plan.deleted_files:
        if under_deleted(rel):
            continue
        def action(rel=rel):
            parent = _open_parent(project, baseline, rel)
            try:
                _verify_live_file_at(parent, rel[-1], baseline, rel)
            finally:
                os.close(parent)
        check(rel, action)
    for rel in plan.deleted_dirs:
        if under_deleted(rel):
            continue
        def action(rel=rel):
            _verify_deleted_dir(project, baseline, rel)
        check(rel, action)
    return conflicts


def _stage_result_file(parent_fd, result, rel, expected, digest, mode):
    try:
        source = _open_regular(result, rel)
    except OSError as error:
        raise _Conflict("result cannot be opened: " + _strerror(error))
    temp_name = b".9craft-apply-" + secrets.token_hex(8).encode()
    temp = -1
    created = False
    try:
        before = os.fstat(source)
        if not stat.S_ISREG(before.st_mode) or before.st_nlink != 1:
            raise _Conflict("result is not a regular file")
        if (before.st_dev, before.st_ino, before.st_size,
                stat.S_IMODE(before.st_mode) & 0o777, before.st_nlink,
                before.st_mtime_ns, before.st_ctime_ns) != (
                expected.dev, expected.ino, expected.size, expected.mode,
                expected.nlink, expected.mtime_ns, expected.ctime_ns):
            raise _Conflict("result changed after review")
        try:
            temp = os.open(temp_name,
                           os.O_WRONLY | os.O_CREAT | os.O_EXCL | O_FLAGS,
                           0o600, dir_fd=parent_fd)
            created = True
        except OSError as error:
            raise _Conflict("cannot create temporary file: " + _strerror(error))
        hasher = hashlib.sha256()
        total = 0
        while True:
            chunk = os.read(source, 65536)
            if not chunk:
                break
            total += len(chunk)
            if total > MAX_FILE_BYTES:
                raise _Conflict("result file exceeds size limit")
            hasher.update(chunk)
            view = memoryview(chunk)
            while view:
                view = view[os.write(temp, view):]
        after = os.fstat(source)
        if total != expected.size or hasher.hexdigest() != digest \
                or not _same_fstat(before, after):
            raise _Conflict("result changed after review")
        os.fchmod(temp, mode)
        os.close(temp)
        temp = -1
        return temp_name
    except BaseException:
        if temp >= 0:
            os.close(temp)
        if created:
            try:
                os.unlink(temp_name, dir_fd=parent_fd)
            except OSError:
                pass
        raise
    finally:
        os.close(source)


def plan_result(baseline, result):
    conflicts = []
    plan = _make_plan(baseline, result, conflicts)
    if conflicts:
        return None, conflicts
    return plan, []


def apply_result(project, baseline, result, plan=None):
    """Preflight and apply all baseline-to-result changes to project."""
    outcome = ApplyResult()
    if plan is None:
        plan, conflicts = plan_result(baseline, result)
        if conflicts:
            outcome.conflicts = conflicts
            return outcome
    outcome.conflicts = _preflight(project, baseline, plan, result)
    if outcome.conflicts:
        return outcome
    if not (plan.added_files or plan.modified_files or plan.deleted_files
            or plan.added_dirs or plan.deleted_dirs):
        return outcome
    created = {}

    def fail(rel, error):
        outcome.error = f"{display_rel(rel)}: {error}"
        return outcome

    for rel in plan.added_dirs:
        try:
            parent = _open_parent(project, baseline, rel, created)
            try:
                name = rel[-1]
                _check_absent(parent, name, rel)
                try:
                    os.mkdir(name, 0o700, dir_fd=parent)
                except FileExistsError:
                    raise _Conflict("destination appeared")
                except OSError as error:
                    raise _Conflict("cannot create directory: " + _strerror(error))
                try:
                    child = os.open(name, os.O_RDONLY | os.O_DIRECTORY | O_FLAGS,
                                    dir_fd=parent)
                except OSError as error:
                    raise _Conflict("cannot open new directory: " + _strerror(error))
                try:
                    info = os.fstat(child)
                    created[rel] = _entry_from_stat(info)
                finally:
                    os.close(child)
                outcome.applied.append(("add dir", rel))
            finally:
                os.close(parent)
        except (_Conflict, OSError) as error:
            return fail(rel, error)

    for rel in plan.modified_files:
        try:
            parent = _open_parent(project, baseline, rel, created)
            try:
                name = rel[-1]
                _verify_live_file_at(parent, name, baseline, rel)
                temp = _stage_result_file(parent, result, rel,
                                          plan.result_entries[rel],
                                          plan.digests[rel],
                                          baseline.entries[rel].mode)
                try:
                    _verify_live_file_at(parent, name, baseline, rel)
                    try:
                        os.rename(temp, name, src_dir_fd=parent, dst_dir_fd=parent)
                    except OSError as error:
                        raise _Conflict("cannot replace file: " + _strerror(error))
                    temp = None
                finally:
                    if temp is not None:
                        try:
                            os.unlink(temp, dir_fd=parent)
                        except OSError:
                            pass
                outcome.applied.append(("modify", rel))
            finally:
                os.close(parent)
        except (_Conflict, OSError) as error:
            return fail(rel, error)

    for rel in plan.added_files:
        try:
            parent = _open_parent(project, baseline, rel, created)
            try:
                name = rel[-1]
                _check_absent(parent, name, rel)
                temp = _stage_result_file(parent, result, rel,
                                          plan.result_entries[rel],
                                          plan.digests[rel], 0o600)
                try:
                    _check_absent(parent, name, rel)
                    try:
                        os.link(temp, name, src_dir_fd=parent, dst_dir_fd=parent,
                                follow_symlinks=False)
                    except FileExistsError:
                        raise _Conflict("destination appeared")
                    except OSError as error:
                        raise _Conflict("cannot create file: " + _strerror(error))
                    try:
                        os.unlink(temp, dir_fd=parent)
                    except OSError:
                        pass
                    temp = None
                finally:
                    if temp is not None:
                        try:
                            os.unlink(temp, dir_fd=parent)
                        except OSError:
                            pass
                outcome.applied.append(("add", rel))
            finally:
                os.close(parent)
        except (_Conflict, OSError) as error:
            return fail(rel, error)

    for rel in plan.deleted_files:
        try:
            parent = _open_parent(project, baseline, rel)
            try:
                _verify_live_file_at(parent, rel[-1], baseline, rel)
                try:
                    os.unlink(rel[-1], dir_fd=parent)
                except OSError as error:
                    raise _Conflict("cannot remove file: " + _strerror(error))
                outcome.applied.append(("delete", rel))
            finally:
                os.close(parent)
        except (_Conflict, OSError) as error:
            return fail(rel, error)

    for rel in plan.deleted_dirs:
        try:
            parent = _open_parent(project, baseline, rel)
            try:
                base = baseline.entries[rel]
                try:
                    info = os.stat(rel[-1], dir_fd=parent, follow_symlinks=False)
                except OSError as error:
                    raise _Conflict("cannot inspect directory: " + _strerror(error))
                if not stat.S_ISDIR(info.st_mode) \
                        or (info.st_dev, info.st_ino) != (base.dev, base.ino) \
                        or (stat.S_IMODE(info.st_mode) & 0o777) != base.mode:
                    raise _Conflict("directory changed")
                try:
                    os.rmdir(rel[-1], dir_fd=parent)
                except OSError as error:
                    raise _Conflict("cannot remove directory: " + _strerror(error))
                outcome.applied.append(("delete dir", rel))
            finally:
                os.close(parent)
        except (_Conflict, OSError) as error:
            return fail(rel, error)
    return outcome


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
