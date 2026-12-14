"""Change-local Git worktrees and release evidence. Never run project commands."""
from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile


class Blocked(Exception):
    pass


def ensure(condition, message):
    if not condition:
        raise Blocked(message)


def arguments(parser):
    parser.add_argument("--seal", action="store_true")
    parser.add_argument("--base")
    parser.add_argument("--path", type=Path)
    parser.add_argument("--generation", type=int)
    parser.add_argument("--reason")
    parser.add_argument("--commit")
    parser.add_argument("--observed-base")


def git_env():
    return {k: v for k, v in os.environ.items() if k not in
            ("GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY")}


def raw(root, *args):
    result = subprocess.run(["git", "--no-replace-objects", "-C", root, *args],
                            capture_output=True, env=git_env())
    ensure(result.returncode == 0, f"{root}: check git {args[0]} and repository state")
    return result.stdout


def git(root, *args):
    return raw(root, *args).decode().rstrip("\n")


def object_id(value):
    if not re.fullmatch(r"[a-f0-9]{40}(?:[a-f0-9]{24})?", value or ""):
        raise ValueError("full object ID required")
    return value


def unique(items):
    if len(dict(items)) != len(items):
        raise ValueError("duplicate fields")
    return dict(items)


def load(file, default=None):
    ensure(not file.is_symlink(), f"unsafe link {file}")
    if not file.exists():
        return default
    data = json.loads(file.read_bytes(), object_pairs_hook=unique)
    if not isinstance(data, dict):
        raise ValueError("invalid evidence")
    return data


def save(file, data, previous=None):
    with tempfile.NamedTemporaryFile(dir=file.parent, delete=False) as tmp:
        tmp.write(json.dumps(data, ensure_ascii=False, indent=2).encode()+b"\n")
        tmp.flush()
        os.fsync(tmp.fileno())
    try:
        ensure(load(file) == previous, f"{file}: concurrent change, inspect journal")
        os.replace(tmp.name, file)
    finally:
        Path(tmp.name).unlink(missing_ok=True)


@contextmanager
def lock(directory):
    # Advisory locks on directory descriptors release even after process death.
    import fcntl
    fd = os.open(directory, os.O_RDONLY)
    try:
        try:
            fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise Blocked(f"{directory}: busy, retry later") from None
        yield
    finally:
        os.close(fd)


def trees(root):
    result = []
    for entry in raw(root, "worktree", "list", "--porcelain", "-z").split(b"\0\0"):
        if entry:
            fields = dict(line.decode().partition(" ")[::2] for line in entry.split(b"\0"))
            result.append((Path(fields["worktree"]), fields.get("branch")))
    return result


def destination(path, registered):
    if not path or not path.is_absolute() or ".." in path.parts:
        raise ValueError("provide a new absolute path")
    path = path.absolute()
    ensure(path == path.resolve() and not path.is_symlink() and not path.exists(),
           f"{path}: choose a new path without links")
    for folder, _ in registered:
        ensure(path != folder and folder not in path.parents and path not in folder.parents,
               f"{path}: overlaps {folder}")
    return path


class Workspace:
    def __init__(self, args, root):
        key = args.change
        if not re.fullmatch("[a-z0-9][a-z0-9-]*", key or ""):
            raise ValueError("invalid change")
        self.key, self.root = key, root
        self.change = (args.change_root or root).resolve() / "openspec/changes" / key
        ensure(self.change.resolve() == self.change and self.change.is_dir(),
               f"{self.change}: specify original --change-root")
        ensure(Path(git(root, "rev-parse", "--show-toplevel")) == root, "use worktree root")
        self.common = Path(git(root, "rev-parse", "--path-format=absolute", "--git-common-dir"))
        self.store = self.common / "devflow-isolation"
        ensure(not self.store.is_symlink(), f"unsafe index {self.store}")
        self.index = self.store / (key+".json")
        self.intent = self.store / (key+".pending")
        self.file = self.change / "isolation.json"
        self.registered = trees(root)
        self.repo = self.registered[0][0].name

    def read(self):
        ensure(not self.intent.exists(), f"{self.intent}: reconcile interrupted transaction")
        self.old = load(self.file)
        data = self.old if self.old is not None else dict(version=1, change=self.key, repos={})
        ensure(data.get("version") == 1 and data.get("change") == self.key and
               isinstance(data.get("repos"), dict), f"review {self.file}")
        self.data = json.loads(json.dumps(data))
        self.record = self.data["repos"].setdefault(self.repo, dict(history=[], exports=[], attempts=[]))
        if not isinstance(self.record, dict) or not all(
                isinstance(self.record.get(k), list) and all(isinstance(x, dict) for x in self.record[k])
                for k in ("history", "exports", "attempts")):
            raise ValueError("check isolation record")
        history = self.record["history"]
        self.binding = history[-1] if history else None
        self.pointer = load(self.index)
        ensure(self.binding == self.pointer and (not history or self.binding),
               f"{self.file}: reconcile with {self.index}")
        if self.binding:
            ensure(self.binding["change"] == self.key and self.binding["repo"] == self.repo and
                   self.binding["branch"] == f"codex/{self.key}-{len(history)}" and
                   self.binding["common"] == str(self.common) and
                   self.binding["changeRoot"] == str(self.change) and
                   self.binding["generation"] == len(history), f"{self.file}: binding mismatch")

    def verify(self, primary=False):
        b = self.binding
        ensure(b, f"{self.key}: no binding, verify original workspace")
        path = Path(b["path"])
        ref = "refs/heads/"+b["branch"]
        matches = [row for row in self.registered if row[0] == path or row[1] == ref]
        ensure(matches == [(path, ref)] and path.resolve() == path and path.is_dir(),
               f"{path}: restore original worktree and branch {ref}")
        ensure(self.root == path or (primary and self.root == self.registered[0][0]),
               f"switch to {path}")
        ensure(Path(git(path, "rev-parse", "--path-format=absolute", "--git-common-dir")) == self.common
               and git(path, "symbolic-ref", "HEAD") == ref and
               git(path, "rev-parse", "--show-toplevel") == str(path), f"{path}: wrong repository")
        git(path, "merge-base", "--is-ancestor", object_id(b["base"]), "HEAD")
        return b

    def create(self, args):
        base = object_id(args.base)
        if args.action == "replace":
            ensure(self.binding and args.reason and args.reason.strip() and
                   args.reason in (self.change/"review.md").read_text(), "record migration decision")
            if args.generation == self.binding["generation"]:
                self.verify(primary=True)
                return self.add(args, base)
            ensure(args.generation == self.binding["generation"]-1 and
                   self.binding.get("reason") == args.reason, "stale generation")
        if self.binding:
            ensure(str(args.path) == self.binding["path"] and base == self.binding["base"],
                   "different request, check workspace status")
            return self.verify(primary=True)
        return self.add(args, base)

    def new_path(self, requested):
        reserved = list(self.registered)
        reserved.append((self.change.parents[2], None))
        for index in self.store.glob("*.json"):
            b = load(index)
            file = Path(b["changeRoot"])/"isolation.json"
            data = load(file)
            ensure(data, f"{file}: finish archive release or restore evidence")
            record = data["repos"][self.repo]
            ensure(record["history"][-1] == b, f"reconcile {index}")
            reserved.extend((Path(run["path"]), None) for run in record["exports"])
        return destination(requested, reserved)

    def add(self, args, base):
        path = self.new_path(args.path)
        ensure(git(self.root, "rev-parse", "--verify", base+"^{commit}") == base, "invalid base")
        generation = len(self.record["history"])+1
        branch = f"codex/{self.key}-{generation}"
        ensure(not git(self.root, "branch", "--list", branch), f"branch occupied: {branch}")
        binding = dict(repo=self.repo, change=self.key, generation=generation, base=base,
                       path=str(path), branch=branch, common=str(self.common), changeRoot=str(self.change))
        if args.action == "replace":
            binding["reason"] = args.reason
        save(self.intent, binding)
        git(self.root, "worktree", "add", "-b", branch, str(path), base)
        self.record["history"].append(binding)
        save(self.file, self.data, self.old)
        save(self.index, binding, self.pointer)
        self.intent.unlink()
        return binding


def execute(args, root):
    if args.command == "workspace" and args.action == "release":
        return release(args, root)
    ws = Workspace(args, root)
    if args.command == "workspace" and args.action == "status":
        ws.read()
        return ws.verify(primary=True)
    if args.command == "workspace" and args.action in ("start", "replace"):
        ws.store.mkdir(exist_ok=True)
        with lock(ws.store), lock(ws.change):
            ws.registered = trees(root)
            ws.read()
            return ws.create(args)
    if args.command == "candidate":
        ws.read()
        c = candidate(ws)
        if args.action == "inspect":
            return c
        if args.action == "export":
            ensure(c["commit"] == args.commit, "candidate changed")
            reviewed(ws, c)
            return export(ws, c, args.path)
    raise ValueError("unknown action")


def sha(data):
    return hashlib.sha256(data).hexdigest()


def candidate(ws):
    b = ws.verify()
    root = ws.root
    ensure(not raw(root, "status", "--porcelain=v1", "-z", "--untracked-files=all",
                   "--ignore-submodules=none"), f"{root}: review uncommitted changes")
    head = git(root, "rev-parse", "HEAD")
    base = b["base"]
    commits = git(root, "rev-list", base+".."+head).splitlines()
    ensure(commits, "no changes since base")
    for index in ws.store.glob("*.json"):
        if index == ws.index:
            continue
        other = load(index)
        ref = "refs/heads/"+other["branch"]
        foreign = git(root, "rev-list", ref, "--not", base, object_id(other["base"]))
        ensure(not set(commits).intersection(foreign.splitlines()), f"shared commits with {index}")
    ensure(not git(root, "rev-list", "--merges", base+".."+head), "review merge and replay selected changes")
    diff = raw(root, "diff", "--no-ext-diff", "--no-textconv", "--binary", "--full-index", base, head)
    ensure(diff, "empty candidate")
    return dict(binding=b, commit=head, tree=git(root, "rev-parse", head+"^{tree}"),
                commits=commits, digest=sha(diff), diff=diff.decode(errors="replace"))


def reviewed(ws, c):
    token = f"reviewed {ws.repo} {ws.binding['generation']} {c['commit']} {c['digest']} "
    ensure(any(line.startswith(token) and line[len(token):].strip()
               for line in (ws.change/"review.md").read_text().splitlines()),
           "record source review: "+token+"<basis>")


def extract(root, tree, path):
    entries = []
    for row in raw(root, "ls-tree", "-rz", tree).split(b"\0"):
        if not row:
            continue
        header, name = row.split(b"\t", 1)
        mode, kind, oid = header.split()
        relative = Path(name.decode())
        ensure(kind == b"blob" and mode in (b"100644", b"100755") and not relative.is_absolute()
               and not any(x.casefold() in (".git", "..") for x in relative.parts),
               f"unsupported tree entry: {relative}")
        entries.append((relative, mode, oid))
    path.mkdir(parents=True, exist_ok=False)
    with subprocess.Popen(["git", "--no-replace-objects", "-C", root, "cat-file", "--batch"],
                          env=git_env(), stdin=subprocess.PIPE, stdout=subprocess.PIPE) as proc:
        try:
            for name, mode, oid in entries:
                proc.stdin.write(oid+b"\n")
                proc.stdin.flush()
                header = proc.stdout.readline().split()
                ensure(header[:2] == [oid, b"blob"], "missing git object")
                target = path/name
                target.parent.mkdir(exist_ok=True, parents=True)
                ensure(target.resolve() == target, f"unsafe output path {target}")
                with target.open("xb") as out:
                    size = int(header[2])
                    while size:
                        chunk = proc.stdout.read(min(size, 1024*1024))
                        ensure(chunk, "short git object")
                        out.write(chunk)
                        size -= len(chunk)
                ensure(proc.stdout.read(1) == b"\n", "invalid git object boundary")
                target.chmod(0o755 if mode == b"100755" else 0o644)
        finally:
            proc.stdin.close()
    ensure(proc.returncode == 0, "failed to extract snapshot")


def export(ws, c, path):
    with lock(ws.store), lock(ws.change):
        ws.read()
        ensure(c == candidate(ws), "candidate changed")
        reviewed(ws, c)
        ws.registered = trees(ws.root)
        path = ws.new_path(path)
        extract(ws.root, c["tree"], path)
        run = dict(commit=c["commit"], tree=c["tree"], digest=c["digest"],
                   generation=ws.binding["generation"], path=str(path),
                   run=len(ws.record["exports"])+1)
        ws.record["exports"].append(run)
        save(ws.file, ws.data, ws.old)
        return run


def for_check(args, root, change):
    if args.action == "td":
        return None
    parallel = any(p.is_dir() and p.name not in (change.name, "archive")
                   for p in change.parent.iterdir())
    if not (root/".git").exists():
        ensure(not parallel and not (change/"isolation.json").exists(), "use a bound Git root")
        return None
    ws = Workspace(args, root)
    occupied = ws.store.exists() and any(ws.store.glob("*.json"))
    interrupted = ws.store.exists() and any(ws.store.glob("*.pending"))
    if not (parallel or occupied or interrupted or ws.file.exists()):
        return None
    ws.read()
    ws.verify()
    if args.action != "coding":
        ws.c = candidate(ws)
        reviewed(ws, ws.c)
    return ws


def version(ws, delivery):
    c = ws.c
    ensure(delivery.get("commit") == c["commit"], "retest changed candidate")
    if delivery.get("environment") != "documentation":
        runs = {}
        for run in ws.record["exports"]:
            if (run["commit"], run["tree"], run["digest"], run["generation"]) == (
                    c["commit"], c["tree"], c["digest"], ws.binding["generation"]):
                runs[run["run"]] = run
        test, build = delivery.get("testRun"), delivery.get("buildRun")
        ensure(type(test) is int and type(build) is int and test != build and
               test in runs and build in runs and delivery.get("result") == "pass" and
               all(isinstance(delivery.get(k), str) and delivery[k].strip()
                   for k in ("testCommand", "buildCommand", "dependencyLock")),
               "record separate verified test and build runs")
        ws.build = Path(runs[build]["path"])
    return [ws.binding, c["commit"], c["tree"], c["digest"],
            delivery.get("testRun"), delivery.get("testCommand"), delivery.get("dependencyLock")]


def production(ws, delivery):
    name = delivery.get("file")
    ensure(isinstance(name, str) and name and not Path(name).is_absolute() and
           ".." not in Path(name).parts, "record relative artifact file")
    file = ws.build/name
    ensure(file.resolve() == file and file.is_file(), f"check artifact {file}")
    digest = hashlib.sha256()
    with file.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024*1024), b""):
            digest.update(chunk)
    ensure(digest.hexdigest() == delivery.get("artifact"), "artifact digest mismatch")
    return {k:delivery.get(k) for k in ("buildRun", "file", "buildCommand", "base", "attempt", "guard")}


def baseline(ws, args, delivery):
    if delivery.get("environment") == "documentation":
        ensure(args.action != "production", "documentation cannot enter production")
        if args.action == "archive":
            ensure(delivery.get("reason") and delivery.get("status") == "success",
                   "record documentation delivery reason and result")
        return
    if args.action != "archive":
        ensure(args.observed_base == delivery.get("base") == ws.binding["base"],
               "unknown or changed baseline: verify dependencies, replace and retest")
    if args.action in ("production", "archive"):
        ensure(delivery.get("guard") in ("cas", "mutex"), "require deployment guard: cas or mutex")
        ensure(isinstance(delivery.get("attempt"), str) and delivery["attempt"].strip(),
               "record unique attempt ID")


def receipts(ws, action, delivery):
    if delivery.get("environment") == "documentation":
        return
    seen = {}
    last = None
    for item in ws.record["attempts"]:
        key = item["attempt"]
        ensure(key and item.get("receipt"), "missing deployment receipt")
        if key in seen:
            ensure(item == last, "out-of-order or conflicting receipt")
        seen[key] = last = item
    if action == "production":
        ensure(delivery["attempt"] not in seen, "attempt already recorded, inspect result")
        if last and (last.get("status") != "success" or last.get("smoke") != "pass"):
            ensure(last.get("recovery"), "verify previous failed deployment before retry")
    if action == "archive":
        ensure(last == delivery and last is not None, "verify latest deployment receipt")


def evidence(change):
    files = {}
    for p in sorted(change.rglob("*")):
        ensure(not p.is_symlink(), f"unsafe evidence {p}")
        if p.is_file() and p.name != ".openspec.yaml" and p != change/"archive-seals.json":
            files[str(p.relative_to(change))] = sha(p.read_bytes())
    return sha(json.dumps(files, sort_keys=True).encode())


def seal(ws, checked):
    with lock(ws.store), lock(ws.change):
        ensure(checked == evidence(ws.change) and ws.old == load(ws.file)
               and ws.binding == load(ws.index), "evidence changed, repeat archive checks")
        file = ws.change/"archive-seals.json"
        previous = load(file)
        seals = dict(previous or {})
        seals[ws.repo] = checked
        save(file, seals, previous)
        return set(ws.data["repos"]) == set(seals) and set(seals.values()) == {checked}


def release(args, root):
    key = args.change or ""
    if not re.fullmatch("[a-z0-9][a-z0-9-]*", key) or not args.path:
        raise ValueError("change and archived path required")
    changes = (args.change_root or root).resolve()/"openspec/changes"
    path = args.path.absolute()
    ensure(path.parent == changes/"archive" and path.is_dir() and path.resolve() == path and
           path.name.endswith("-"+key) and not (changes/key).exists(), "verify completed archive")
    store = Path(git(root, "rev-parse", "--path-format=absolute", "--git-common-dir"))/"devflow-isolation"
    ensure(store.resolve() == store and store.is_dir(), "verify isolation store")
    repo = trees(root)[0][0].name
    index = store/(key+".json")
    with lock(store), lock(path):
        data = load(path/"isolation.json", {})
        seals = load(path/"archive-seals.json", {})
        ensure(data.get("change") == key and set(data["repos"]) == set(seals)
               and set(seals.values()) == {evidence(path)}, "repeat all repository archive checks")
        binding = data["repos"][repo]["history"][-1]
        ensure(binding["common"] == str(store.parent) and binding["changeRoot"] == str(changes/key)
               and not (store/(key+".pending")).exists(), "wrong repository or interrupted transaction")
        if index.exists():
            ensure(load(index) == binding, "wrong archived binding")
            index.unlink()
        return dict(released=key, repo=repo)
