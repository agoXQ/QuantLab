"""Removal of reviewed duplicates, called under the maintenance locks.

The caller binds the review manifest to the authorized digest and derives
verified from fresh migration, recovery, scheduling, health and increment checks.
An empty items array inventories and retains everything.
"""
import hashlib
import os
from pathlib import Path
import secrets
import stat
import subprocess

ROOTS = {Path('/opt/quantlab/backups'): 64514, Path('/srv/quantlab-data/release-backups'): 64528}
# SHA-256 over sorted newline-separated relative names, no trailing newline.
# 47 M rows of system-disk-candidates.csv plus replay-7b60ec0-e876e07-01/market.dump.
LINKS_SHA256 = '11bd454bc7b64da57458d046daea7862776c71f066de018c541deaf736fe8cba'
# Closed incident, release and restore records are not deletion approvals.
PROTECTED = ('bt-3172430-', 'mcp-renew-', 'dbmon-', 'fund-ranks-', 'stock-quote-',
             'pattern-', 'market-dates-', 'history-294b18a-', 'replay-7b60ec0-',
             'panes-7c069fb-', 'market-core-', 'core-', 'pg_', 'current',
             'failed', 'latest', 'rollback', 'evidence', 'config', 'manifest',
             'backup.sha', 'wal', 'restore', 'secrets', 'receipt')
FIELDS = ('dev', 'ino', 'nlink', 'mode', 'uid', 'gid', 'size', 'mtime_ns', 'ctime_ns')
SAME = ('purpose', 'sha256', 'size', 'mtime_ns', 'mode', 'uid', 'gid')


def _require(ok, message):
    if not ok:
        raise ValueError(message)


def _free():
    result = {}
    for root, dev in ROOTS.items():
        _require(root.resolve(strict=True) == root and root.stat().st_dev == dev, 'backup root drift')
        fs = os.statvfs(root)
        result[str(root)] = fs.f_bavail * fs.f_frsize
    return result


def _fail(exc):
    raise exc


def _inventory():
    system, data = ROOTS
    entries, targets, mirrored = {}, set(), set()
    for root, dev in ROOTS.items():
        for base, dirs, names in os.walk(root, onerror=_fail):
            folder = Path(base)
            _require(folder.lstat().st_dev == dev and not folder.is_symlink(), 'mount drift')
            for name in dirs + names:
                p = folder / name
                s = p.lstat()
                if stat.S_ISDIR(s.st_mode):
                    continue
                if stat.S_ISLNK(s.st_mode):
                    target = p.resolve()
                    targets.add(target)
                    entries[p] = 'symlink'
                    if root == system and target == data / p.relative_to(system):
                        _require(target.is_file(), 'broken recovery link')
                        mirrored.add(str(target.relative_to(data)))
                elif not stat.S_ISREG(s.st_mode) or s.st_nlink != 1 or s.st_dev != dev:
                    entries[p] = 'shared or special file'
                elif (any(part.lower().startswith(PROTECTED) for part in p.relative_to(root).parts)
                      or p.suffix.lower() not in ('', '.bak', '.copy', '.tgz', '.gz', '.tar')):
                    entries[p] = 'protected recovery material'
                else:
                    entries[p] = 'unreviewed'
    digest = hashlib.sha256('\n'.join(sorted(mirrored)).encode()).hexdigest()
    _require(len(mirrored) == 48 and digest == LINKS_SHA256, 'recovery link set changed')
    for p in entries:
        if p in targets or any(d in targets for d in p.parents):
            entries[p] = 'link target'
    return entries


def _references(paths):
    """Check live references independently of the signed retirement review."""
    ids = {(p.stat().st_dev, p.stat().st_ino): p for p in paths}
    hits = set()

    def cover(source):
        hits.update(p for p in paths if p == source or source in p.parents)

    for proc in Path('/proc').iterdir():
        if not proc.name.isdigit():
            continue
        try:
            for f in [proc / 'exe', *(proc / 'fd').iterdir()]:
                try:
                    s = f.stat()
                except FileNotFoundError:
                    continue
                if (s.st_dev, s.st_ino) in ids:
                    hits.add(ids[s.st_dev, s.st_ino])
            for line in (proc / 'maps').read_text(errors='replace').splitlines():
                parts = line.split(None, 5)
                major, minor = parts[3].split(':')
                key = (os.makedev(int(major, 16), int(minor, 16)), int(parts[4]))
                if key in ids:
                    hits.add(ids[key])
        except (FileNotFoundError, ProcessLookupError):
            continue  # a process has exited
    for line in Path('/proc/self/mountinfo').read_text().splitlines():
        mp = Path(line.split()[4])
        if mp != '/' and mp != Path('/srv/quantlab-data'):
            cover(mp)

    def docker(*args):
        return subprocess.check_output(['docker', *args], text=True, timeout=15)

    containers = docker('ps', '-aq').split()
    _require(containers, 'cannot verify container references')
    for source in docker('inspect', '--format', '{{range .Mounts}}{{println .Source}}{{end}}',
                         *containers).splitlines():
        if source.strip():
            cover(Path(source).resolve())

    for root in ('/etc/systemd/system', '/lib/systemd/system', '/etc/cron.d',
                 '/opt/quantlab', '/var/www/quantlab'):
        for base, dirs, files in os.walk(root, onerror=_fail):
            for name in dirs + files:
                f = Path(base) / name
                if f.is_symlink():
                    cover(f.resolve())
                elif (root.startswith(('/etc/', '/lib/')) or f.suffix in
                      ('.service', '.timer', '.sh', '.conf', '.yml', '.yaml')):
                    if stat.S_ISREG(f.lstat().st_mode):
                        with f.open('rb') as stream:
                            for line in stream:
                                hits.update(p for p in paths if os.fsencode(p) in line)
    return hits


def _identity(rec, s, staged=False):
    expected = tuple(rec[k] for k in FIELDS)
    _require(all(type(v) is int for v in expected), 'invalid metadata')
    actual = (s.st_dev, s.st_ino, s.st_nlink, stat.S_IMODE(s.st_mode), s.st_uid,
              s.st_gid, s.st_size, s.st_mtime_ns, s.st_ctime_ns)
    # Only the move to private staging can legitimately change ctime.
    _require(actual[:-1] == expected[:-1] and (staged or actual == expected), 'identity drift')


def _check(rec, staged=None):
    path = staged or Path(rec['path'])
    _require(path.resolve(strict=True) == path, 'redirected path')
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, 'rb') as f:
        s = os.fstat(fd)
        _require(stat.S_ISREG(s.st_mode) and s.st_nlink == 1, 'shared or special file')
        _identity(rec, s, staged is not None)
        _require(hasattr(os, 'listxattr') and not os.listxattr(path, follow_symlinks=False),
                 'unreviewed extended attributes')
        digest = hashlib.sha256()
        for chunk in iter(lambda: f.read(1024 * 1024), b''):
            digest.update(chunk)
        _require(digest.hexdigest() == rec['sha256'] and
                 path.lstat().st_ctime_ns == s.st_ctime_ns and
                 os.path.samestat(s, path.lstat()), 'content drift')


def _pair(item, inventory):
    _require(set(item) == {'copy', 'keep', 'review', 'references'}, 'invalid review')
    src, keep = item['copy'], item['keep']
    keys = set(FIELDS) | {'path', 'sha256', 'purpose', 'role'}
    _require(set(src) == set(keep) == keys, 'invalid file record')
    p, q = Path(src['path']), Path(keep['path'])
    _require(p in inventory and q in inventory and p != q and
             str(p) == src['path'] and str(q) == keep['path'], 'invalid backup path')
    _identity(src, p.lstat())
    _identity(keep, q.lstat())
    if inventory[p] != 'unreviewed':
        return False
    if inventory[q] != 'unreviewed':
        inventory[p] = 'replacement protected or shared'
        return False
    if (src['role'] != 'expired-copy' or keep['role'] != 'verified-replacement'
            or not isinstance(item['review'], str) or not item['review'].strip()
            or item['references'] != [] or not isinstance(src['purpose'], str)
            or not src['purpose'].strip() or src['purpose'].lower() == 'unknown'):
        inventory[p] = 'retirement or dependency unconfirmed'
        return False
    _check(src)
    _check(keep)
    if any(src[key] != keep[key] for key in SAME):
        inventory[p] = 'different recovery purpose or metadata'
        return False
    return True


def _remove(item, receipt):
    """Recheck the exact inode moved to private staging before unlinking."""
    src = item['copy']
    p = Path(src['path'])
    token = '.cleanup-' + secrets.token_hex(16)
    staged = p.parent / token / 'held'
    parent = os.open(p.parent, os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        _require(os.path.samestat(os.fstat(parent), p.parent.lstat()), 'parent drift')
        os.mkdir(token, 0o700, dir_fd=parent)
        try:
            os.rename(p.name, token + '/held', src_dir_fd=parent, dst_dir_fd=parent)
            try:
                _check(src, staged)
                _check(item['keep'])
                _require(not os.path.lexists(p), 'name reused')
                _identity(src, os.stat(token + '/held', dir_fd=parent, follow_symlinks=False),
                          staged=True)
                os.unlink(token + '/held', dir_fd=parent)
                receipt['removed'].append(str(p))
            except Exception:
                # Never overwrite a concurrent replacement at the old name.
                receipt['held'] = str(staged)
                os.link(token + '/held', p.name, src_dir_fd=parent, dst_dir_fd=parent,
                        follow_symlinks=False)
                os.unlink(token + '/held', dir_fd=parent)
                del receipt['held']
                raise
        finally:
            if 'held' not in receipt:
                os.rmdir(token, dir_fd=parent)
                os.fsync(parent)
    finally:
        os.close(parent)


def run(manifest: dict, verified: bool, apply: bool = False) -> dict:
    result = dict(status='blocked', removed=[], eligible=[], kept={},
                  before={}, after={}, released={})
    if verified is not True or type(apply) is not bool:
        result['reason'] = 'migration and recovery checks required'
        return result
    inventory = {}
    try:
        result['before'] = _free()
        inventory = _inventory()
        _require(set(manifest) == {'items'} and isinstance(manifest['items'], list),
                 'invalid cleanup manifest')
        items = manifest['items']
        copies = [Path(i['copy']['path']) for i in items]
        keepers = {Path(i['keep']['path']) for i in items}
        _require(len(set(copies)) == len(items) and not keepers.intersection(copies),
                 'duplicate or conflicting retirement')
        candidates = {p: i for p, i in zip(copies, items) if _pair(i, inventory)}
        active = _references(set(candidates)) if candidates else set()
        for p, item in candidates.items():
            if p in active:
                inventory[p] = 'referenced'
                continue
            result['eligible'].append(str(p))
            inventory[p] = 'removal interrupted' if apply else 'preview only'
            if apply:
                _require(_pair(item, _inventory()) and not _references({p}), 'eligibility drift')
                _remove(item, result)
        if result['removed']:
            observed = _inventory()
            for p in result['removed']:
                _require(Path(p) not in observed, 'path reappeared')
            for item in candidates.values():
                _check(item['keep'])
        result['status'] = 'complete' if apply else 'preview'
    except (OSError, ValueError, KeyError, TypeError, RuntimeError, subprocess.SubprocessError) as exc:
        result.update(status='stopped', reason=str(exc))
    finally:
        result['kept'] = {str(p): why for p, why in inventory.items()
                          if str(p) not in result['removed']}
        if result['before']:
            try:
                result['after'] = _free()
                result['released'] = {k: result['after'][k] - v for k, v in result['before'].items()}
            except (OSError, ValueError, RuntimeError) as exc:
                result.update(status='stopped', reason=str(exc))
    return result
