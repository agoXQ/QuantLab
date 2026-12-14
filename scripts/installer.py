"""Repository-local installation. Never import code from a fetched snapshot."""
import argparse
from contextlib import ExitStack
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import sys
import subprocess
import tempfile

OFFICIAL = "https://github.com/agoXQ/AiNativeDevFlow.git"
LOCK = ".devflow/lock.yaml"
RULES = "AGENTS.md"
CONFIG = "openspec/config.yaml"
BEGIN = b"<!-- devflow:begin -->"
END = b"<!-- devflow:end -->"
ISOLATION = "scripts/isolation.py"
LEGACY_ISOLATION = ".agents/skills/devflow-coding/scripts/isolation.py"
FIXED = {ISOLATION, RULES, "FLOW.md", "scripts/devflow.py", "scripts/installer.py", "review-template.md"}
DEPS = ".devflow/requirements.txt"
SCHEMA = "openspec/schemas/devflow/"
PREFIXES = (SCHEMA,) + tuple(".agents/skills/devflow-" + s + "/" for s in "prd td coding test deploy".split())
REQUIRED = (FIXED - {ISOLATION}) | {DEPS, SCHEMA+"schema.yaml"} | {p+"SKILL.md" for p in PREFIXES[1:]}


class Problem(Exception):
    def __init__(self, message, code=2):
        super().__init__(message)
        self.code = code


def git(root, *args, remote=False):
    try:
        result = subprocess.run(["git", "-C", root, *args], env=dict(os.environ,
            GIT_TERMINAL_PROMPT="0", GIT_OPTIONAL_LOCKS="0"), timeout=90,
            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, check=True)
        return result.stdout
    except (subprocess.SubprocessError, OSError):
        if remote:
            raise Problem("Git fetch failed. Check authentication, connectivity and version.", 4) from None
        raise Problem("Check Git installation and repository root") from None


def source(value):
    if re.fullmatch(r"(?:https://|ssh://(?:[\w.-]+@)?)[\w.-]+(?::\d+)?/[\w./-]+", value):
        return value, value
    if re.fullmatch(r"[\w.-]+@[\w.-]+:[\w./-]+", value):
        return value, value
    if not value.startswith("-") and ":" not in value and value and Path(value).is_dir():
        return str(Path(value).resolve()), "local"
    raise Problem("Use HTTPS, SSH or a local repository without embedded secrets")


def allowed(name):
    return (name in FIXED or name == DEPS or name.startswith(PREFIXES)) and all(
        re.fullmatch(r"[\w.-]+", x) and x.lower() not in (".", "..", ".git")
        for x in name.split("/"))


def snapshot(location, revision):
    ref = "HEAD"
    if revision is not None:
        if re.fullmatch(r"[a-f0-9]{40}", revision):
            ref = revision
        elif re.fullmatch(r"[\w][\w./-]*", revision) and ".." not in revision:
            ref = "refs/tags/" + revision
        else:
            raise Problem("Use a full commit ID or an exact tag")
    with tempfile.TemporaryDirectory() as tmp:
        def run(*args):
            return git(tmp, *args, remote=True)
        run("init", "-q", "--bare")
        run("fetch", "--quiet", "--depth=1", "--no-tags", "--no-recurse-submodules", "--", location, ref)
        commit = run("rev-parse", "--verify", "FETCH_HEAD^{commit}").decode().strip()
        blobs, paths = {}, set()
        for line in run("ls-tree", "-rz", commit).split(b"\0"):
            if not line:
                continue
            header, raw = line.split(b"\t", 1)
            name = raw.decode()
            if name == "requirements.txt":
                name = DEPS
            elif name not in FIXED and not name.startswith(PREFIXES):
                continue
            if not allowed(name) or name.casefold() in paths or not header.startswith(b"100644 blob "):
                raise Problem("Invalid managed source file", 4)
            paths.add(name.casefold())
            blobs[name] = run("cat-file", "blob", header.split()[-1])
        if b"import isolation" in blobs.get("scripts/devflow.py", b"") and ISOLATION not in blobs:
            raise Problem("Missing isolation module", 4)
        if LEGACY_ISOLATION in blobs and blobs[LEGACY_ISOLATION] != blobs.get(ISOLATION):
            raise Problem("Isolation compatibility copy differs from source", 4)
        if REQUIRED - blobs.keys():
            raise Problem("Selected commit lacks required framework files", 4)
        return commit, blobs


def read(root, name):
    path = root
    for part in name.split("/"):
        path = path/part
        if path.is_symlink():
            raise Problem("Linked path: " + name, 3)
    if not path.exists():
        return None
    if not path.is_file():
        raise Problem("Not a regular file: " + name, 3)
    return path.read_bytes(), path.stat().st_mode & 0o777


def fingerprint(data):
    return hashlib.sha256(data).hexdigest()


def load_lock(raw, flow):
    if raw is None:
        return None
    value = flow.yaml.load(raw[0], flow.Loader)
    keys = {"version", "source", "commit", "entries"}
    if isinstance(value, dict) and value.get("version") == 2:
        keys.update(("release", "profile", "retained", "migrations"))
        if value.get("profile") not in PROFILES or not isinstance(value.get("retained"), dict) or not isinstance(value.get("migrations"), list):
            raise Problem("Invalid version history")
        if value["release"] is not None and not re.fullmatch(SEMVER, value["release"]):
            raise Problem("Invalid release label")
        pins = list(value["retained"].items())
        for row in value["migrations"]:
            if (not isinstance(row, dict) or set(row) != {"key", "plan", "previous", "to", "review"}
                    or not re.fullmatch("[a-f0-9]{64}", row["plan"])
                    or not re.fullmatch("[a-f0-9]{40}", row["to"]) or not isinstance(row["review"], list)):
                raise Problem("Invalid migration history")
            pins.append((row["key"], row["previous"]))
        for token, pin in pins:
            if (not re.fullmatch(r"[^/]+/[a-z0-9][a-z0-9-]*", token) or not isinstance(pin, dict)
                    or set(pin) != {"commit", "release", "profile", "repo", "snapshot"}
                    or not isinstance(pin["repo"], str) or pin.get("profile") not in PROFILES
                    or (pin["release"] is not None and not re.fullmatch(SEMVER, pin["release"]))
                    or not re.fullmatch("[a-f0-9]{64}", pin.get("snapshot", ""))
                    or not re.fullmatch("[a-f0-9]{40}", pin.get("commit", ""))):
                raise Problem("Invalid retained profile")
    if not isinstance(value, dict) or set(value) != keys:
        raise Problem("Malformed lock")
    if type(value["version"]) is not int or value["version"] not in (1, 2) or not re.fullmatch("[0-9a-f]{40}", value["commit"]):
        raise Problem("Unknown lock format or invalid commit")
    remote = value["source"]
    if remote is not None and source(remote)[1] == "local":
        raise Problem("Invalid lock source")
    entries = value["entries"]
    if not isinstance(entries, dict) or REQUIRED - entries.keys():
        raise Problem("Incomplete lock")
    for name, entry in entries.items():
        if (not allowed(name) or not isinstance(entry, dict)
                or entry.get("kind") != ("section" if name == RULES else "file")
                or not re.fullmatch("[0-9a-f]{64}", entry.get("sha256", ""))
                or entry.get("executable") is not False):
            raise Problem("Invalid managed entry")
    return value


def section(content):
    if not content.count(BEGIN) and not content.count(END):
        return None
    if content.count(BEGIN) != 1 or content.count(END) != 1 or content.index(END) < content.index(BEGIN):
        raise Problem("Conflicting markers in AGENTS.md", 3)
    return content[content.index(BEGIN):content.index(END)+len(END)]


def metadata(name, data):
    return {"kind": "section" if name == RULES else "file",
            "sha256": fingerprint(data), "executable": False}


def matches(name, state, entry):
    if state is None:
        return False
    data, mode = state
    if name == RULES:
        data = section(data)
    return data is not None and not mode & 0o111 and metadata(name, data) == entry


def configure(state, flow, out):
    data = state[0] if state else b""
    cfg = flow.yaml.load(data, flow.Loader)
    if cfg is None:
        cfg = {}
    if isinstance(cfg, dict) and "schema" in cfg:
        if cfg["schema"] != "devflow":
            out["diagnostics"].append("Existing schema preserved. Select --schema devflow explicitly.")
        return data
    merged = data + (b"\n" if data and not data.endswith(b"\n") else b"") + b"schema: devflow\n"
    if not isinstance(cfg, dict) or flow.yaml.load(merged, flow.Loader) != dict(cfg, schema="devflow"):
        raise Problem("Cannot safely merge openspec/config.yaml", 3)
    return merged


def plan(root, old, lock_state, commit, blobs, remote, locked, flow, out, folders, release):
    entries = old["entries"] if old else {}
    before, changes, updated = {LOCK: lock_state}, {}, {}
    for name in sorted(entries.keys() | blobs.keys()):
        state = before[name] = read(root, name)
        data, mode = state or (b"", 0o644)
        payload = blobs.get(name)
        target = payload
        if name == RULES:
            previous = section(data)
            newline = b"\r\n" if b"\r\n" in data else b"\n"
            payload = newline.join([BEGIN, newline.join(payload.splitlines()), END])
            target = data.replace(previous, payload) if previous else data + (newline if data else b"") + payload + newline
            if previous and not old:
                out["conflicts"].append(name)
                continue
        if payload is not None:
            updated[name] = metadata(name, payload)
        if name in entries:
            if not matches(name, state, entries[name]):
                if not (locked and (not state or name == RULES and previous is None)):
                    out["conflicts"].append(name)
                    continue
        elif state and name != RULES:
            out["conflicts"].append(name)
            continue
        if target != data or state is None:
            changes[name] = None if target is None else (target, mode)
    if locked:
        if updated != entries:
            raise Problem("Snapshot does not match lock", 3)
    else:
        state = before[CONFIG] = read(root, CONFIG)
        config = configure(state, flow, out)
        if not state or state[0] != config:
            changes[CONFIG] = config, state[1] if state else 0o644
        preference = remote if remote != "local" else (old or {}).get("source")
        value = dict(version=1, source=preference, commit=commit, entries=updated)
        # Compare an explicit protocol declaration in the trusted source without
        # executing fetched Python. Older releases require exact known hashes.
        target_profile = profile(updated)
        if (b'RETAINED_PROTOCOL = "retained-v1"' in blobs["scripts/devflow.py"].splitlines()
                and b'CURRENT = "retained-v1"' in blobs["scripts/installer.py"].splitlines()):
            target_profile = CURRENT
        if target_profile == CURRENT:
            value.update(version=2, release=release, profile=CURRENT,
                         retained=dict((old or {}).get("retained", {})),
                         migrations=list((old or {}).get("migrations", [])))
        if old and old["commit"] != commit and folders:
            if target_profile != CURRENT:
                raise Problem("Target cannot preserve active profiles. Keep the current version", 3)
            captured = None
            for key, folder in folders.items():
                token = pin_key(folder.parents[2], key)
                if token not in value["retained"]:
                    if captured is None:
                        captured = capture(root, old, lock_state, before, changes)
                    value["retained"][token] = dict(captured, repo=root.name)
        if old and old["commit"] == commit and old["entries"] == updated and old["source"] == preference:
            value = old
        out["retained"] = {k:v["commit"] for k,v in value.get("retained", {}).items()
                           if k.split("/")[-1] in folders}
        out["toRelease"] = value.get("release")
        raw = lock_state[0] if value is old else flow.yaml.safe_dump(value, sort_keys=True).encode()
        if not lock_state or lock_state[0] != raw:
            changes[LOCK] = raw, lock_state[1] if lock_state else 0o644
    out["changes"] = {k: "delete" if v is None else "update" if before[k] else "create"
                      for k,v in changes.items()}
    return before, changes


def replace(path, state):
    if state is None:
        path.unlink()
        return
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as stream:
        temp = Path(stream.name)
        try:
            stream.write(state[0])
            stream.close()
            temp.chmod(state[1])
            temp.replace(path)
        finally:
            temp.unlink(missing_ok=True)


def apply(root, journal, before, changes, verify):
    try:
        journal.mkdir(mode=0o700)
    except FileExistsError:
        raise Problem("Unfinished transaction. Review Git devflow-active backups.", 6)
    written, created = [], []
    try:
        for name, state in before.items():
            if read(root, name) != state:
                raise Problem("Plan expired: " + name, 3)
        log = {}
        for n, name in enumerate(changes):
            state = before[name]
            log[name] = None
            if state:
                (journal/str(n)).write_bytes(state[0])
                log[name] = [n, state[1]]
        (journal/"before.json").write_text(json.dumps(log))
        for name in changes:
            if name == LOCK:
                continue
            path = root/name
            if read(root, name) != before[name]:
                raise Problem("Concurrent edit: " + name, 3)
            for parent in reversed(path.relative_to(root).parents):
                if not (root/parent).exists():
                    (root/parent).mkdir()
                    created.append(root/parent)
            replace(path, changes[name])
            written.append(name)
        verify()
        for name, state in before.items():
            expected = changes[name] if name in written else state
            if read(root, name) != expected:
                raise Problem("Concurrent edit: " + name, 3)
        if LOCK in changes:
            (root/LOCK).parent.mkdir(exist_ok=True)
            replace(root/LOCK, changes[LOCK])
            written.append(LOCK)
    except (Exception, KeyboardInterrupt) as exc:
        failed = []
        for name in reversed(written):
            try:
                if read(root, name) != changes[name]:
                    raise OSError()
                replace(root/name, before[name])
                if read(root, name) != before[name]:
                    raise OSError()
            except (OSError, Problem):
                failed.append(name)
        for folder in reversed(created):
            try:
                folder.rmdir()
            except OSError:
                pass
        if failed:
            raise Problem("Review Git devflow-active backups for " + ", ".join(failed), 6)
        shutil.rmtree(journal)
        if isinstance(exc, Problem) and exc.code == 3:
            exc.restored = bool(written)
            raise
        raise Problem("Write or validation failed. Prior state restored.", 5) from None
    shutil.rmtree(journal)


def validate(root, flow):
    flow.inspect(root)
    config = read(root, CONFIG)
    if not config:
        raise Problem("Missing openspec/config.yaml")
    settings = flow.yaml.load(config[0], flow.Loader)
    if not isinstance(settings, dict) or not isinstance(settings.get("schema"), str):
        raise Problem("Invalid openspec/config.yaml")
    schema = flow.yaml.load(read(root, SCHEMA+"schema.yaml")[0], flow.Loader)
    if schema["name"] != "devflow" or not schema["artifacts"]:
        raise Problem("Invalid schema")
    for item in schema["artifacts"]:
        name = item["template"]
        if not re.fullmatch(r"[\w.-]+\.md", name) or not read(root, SCHEMA+"templates/"+name):
            raise Problem("Missing template")


# A retained profile is data, never an import path for historical Python code.
VERSIONS = ".devflow/versions/"
SHARED = "shared-v1"
ISOLATED = "worktree-v1"
CURRENT = "retained-v1"
PROFILES = (SHARED, ISOLATED, CURRENT)
SEMVER = r"v(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)"
HISTORICAL = {
    "af8ddf346c7bd49630b32f22beb152b9bb77d7700d8ab33ee5b3eff854aa45ad": SHARED,
    "7865ddeb9d540668d4d4afd5bcd7f5132b0d6bd7a2b2746dae05679a7fdfdc0c": ISOLATED,
}


def profile(entries):
    script = entries["scripts/devflow.py"]["sha256"]
    if script == fingerprint(Path(__file__).with_name("devflow.py").read_bytes()):
        return CURRENT
    return HISTORICAL.get(script)


def identity(lock):
    return dict(commit=lock["commit"], release=lock.get("release"),
                profile=lock.get("profile") or profile(lock["entries"]))


def change_id(value):
    if not isinstance(value, str) or not re.fullmatch(r"[a-z0-9][a-z0-9-]*", value):
        raise Problem("Check change ID")
    return value


def change_path(master, key):
    folder = master/"openspec/changes"/change_id(key)
    if folder.resolve() != folder or not folder.is_dir():
        raise Problem(f"Unknown change {key}. Check --change-root")
    return folder


def inventory(root, master, flow):
    """Read both sides of existing bindings. Pending transactions are not pins."""
    iso = flow.isolation_module()
    store = root/git(root, "rev-parse", "--git-common-dir").decode().strip()/"devflow-isolation"
    result = {}
    def add(parent, key):
        folder = change_path(parent, key)
        if key in result and result[key] != folder:
            raise Problem(f"Ambiguous change {key}. Verify --change-root", 3)
        result[key] = folder

    for parent in {root, master}:
        directory = parent/"openspec/changes"
        if directory.is_dir():
            for child in sorted(directory.iterdir()):
                if child.name != "archive" and child.is_dir():
                    add(parent, child.name)
    if store.is_symlink():
        raise Problem("Linked devflow-isolation index", 3)
    for file in sorted(store.glob("*")):
        if file.suffix == ".pending":
            raise Problem(f"Unfinished {file.name}. Reconcile isolation transaction", 3)
        if file.suffix != ".json":
            continue
        try:
            binding = iso.load(file)
            folder = Path(binding["changeRoot"])
            key = file.stem
            add(folder.parents[2], key)
            if result[key] != folder or binding["common"] != str(store.parent.resolve()):
                raise ValueError()
            record = iso.load(folder/"isolation.json")["repos"][binding["repo"]]
            if Path(binding["path"]) == root:
                raise Problem("请从主工作树升级，保留已绑定工作区的版本。", 3)
            if record["history"][-1] != binding or not Path(binding["path"]).is_dir():
                raise ValueError()
        except (KeyError, TypeError, ValueError, IndexError, iso.Blocked) as exc:
            raise Problem(f"Reconcile binding {file.name} with the specification repository", 3) from exc
    return result


def evidence_state(folders):
    """Fingerprint change records, not unrelated business files."""
    result = {}
    for key, folder in sorted(folders.items()):
        files = {}
        for p in sorted(folder.rglob("*")):
            if p.is_symlink():
                raise Problem(f"Linked evidence in {key}", 3)
            if p.is_file():
                stat = p.stat()
                files[str(p.relative_to(folder))] = (stat.st_ino, stat.st_mode, stat.st_size, stat.st_mtime_ns)
        result[key] = (folder, folder.stat().st_ino, files)
    return result


def pin_key(master, key):
    return master.name + "/" + key


def retainable(name):
    return name in (RULES, "FLOW.md", "review-template.md", DEPS) or name.startswith(PREFIXES)


def capture(root, old, raw, before, changes):
    """One content-addressed copy per original installation, regardless of task count."""
    info = identity(old)
    if not info["profile"]:
        raise Problem("Unknown original check implementation. Restore a supported version", 3)
    visible = set(git(root, "ls-files", "-z", "--cached", "--others",
                      "--exclude-standard").decode().split("\0"))
    files, payloads = {}, {}
    for name, entry in old["entries"].items():
        state = read(root, name)
        if not matches(name, state, entry):
            raise Problem("Cannot retain modified or missing " + name, 3)
        data = section(state[0]) if name == RULES else state[0]
        files[name] = entry["sha256"]
        if retainable(name):
            payloads[name] = data
    files[LOCK] = fingerprint(raw[0])
    # A later generation may already include older snapshots in its Git digest.
    for name in visible:
        if name.startswith(VERSIONS) and (root/name).is_file():
            files[name] = fingerprint(read(root, name)[0])
    manifest = dict(**info, files=files, visible=sorted(visible.intersection(files)))
    encoded = json.dumps(manifest, sort_keys=True).encode()
    ref = fingerprint(encoded)
    payloads["manifest.json"] = encoded
    for name, data in payloads.items():
        path = VERSIONS + ref + "/" + name
        state = before[path] = read(root, path)
        if state is None:
            changes[path] = data, 0o644
        elif state[0] != data or state[1] & 0o111:
            raise Problem("Snapshot conflict: " + path, 3)
    return dict(**info, snapshot=ref)


def snapshot_files(root, pin, repairs=None):
    ref = pin["snapshot"]
    if not re.fullmatch("[0-9a-f]{64}", ref):
        raise Problem("Invalid snapshot ID", 3)
    prefix = VERSIONS+ref+"/"
    name = prefix+"manifest.json"
    def checked(path, expected):
        state = read(root, path)
        if state is None and repairs is not None and path != name:
            repairs[path] = (pin["commit"], path[len(prefix):], expected)
            return None
        if not state or state[1] & 0o111 or fingerprint(state[0]) != expected:
            raise Problem(f"Restore verified snapshot {path} from project backup", 3)
        return state[0]

    manifest = json.loads(checked(name, ref))
    if any(pin[k] != manifest[k] for k in ("commit", "release", "profile")):
        raise Problem("Snapshot identity mismatch", 3)
    paths = {name}
    for path, digest in manifest["files"].items():
        if path in (LOCK,) or path.startswith(VERSIONS):
            continue
        if not allowed(path):
            raise Problem("Invalid snapshot member", 3)
        if retainable(path):
            checked(prefix+path, digest)
            paths.add(prefix+path)
    return manifest, paths


def verified(root, lock, repairs=None):
    snapshots, paths = {}, set()
    history = [entry["previous"] for entry in lock.get("migrations", [])]
    for pin in list(lock.get("retained", {}).values()) + history:
        ref = pin["snapshot"]
        if ref not in snapshots:
            manifest, members = snapshot_files(root, pin, repairs)
            snapshots[ref] = manifest
            paths.update(members)
        elif any(snapshots[ref][k] != pin[k] for k in ("commit", "release", "profile")):
            raise Problem("Conflicting retained versions", 3)
    return snapshots, paths


def restore_snapshots(location, repairs, before, changes, out):
    """Restore only missing data from the exact revision and verify every byte."""
    sources = {}
    for path, (commit, name, expected) in repairs.items():
        if commit not in sources:
            revision, sources[commit] = snapshot(location, commit)
            if revision != commit:
                raise Problem("Snapshot source mismatch", 4)
        data = sources[commit].get(name)
        if data is None:
            raise Problem("Missing historical content: "+name, 3)
        if name == RULES:
            for newline in (b"\n", b"\r\n"):
                segment = newline.join([BEGIN, newline.join(data.splitlines()), END])
                if fingerprint(segment) == expected:
                    data = segment
                    break
        if fingerprint(data) != expected:
            raise Problem("Restore verified content from backup: "+path, 3)
        before[path] = None
        changes[path] = data, 0o644
        out["changes"][path] = "create"


def linked_profile(root, master, key, lock, flow):
    """A migrated branch can be based on a commit predating the installation upgrade."""
    if not key or not (root/".git").is_file():
        return root, lock
    iso = flow.isolation_module()
    primary = iso.trees(root)[0][0]
    if primary == root:
        return root, lock
    current = load_lock(read(primary, LOCK), flow)
    if not current:
        return root, lock
    token = pin_key(master, key)
    migrations = [row for row in current.get("migrations", []) if row["key"] == token]
    if not migrations:
        return root, lock
    try:
        ws = iso.Workspace(argparse.Namespace(change=key, change_root=master), root)
        ws.read()
        ws.verify()
    except iso.Blocked as exc:
        raise Problem("Verify migrated workspace and --change-root", 3) from exc
    target = current["retained"].get(token, current)
    if target["commit"] != migrations[-1]["to"]:
        raise Problem("Verify migration history before resuming", 3)
    journal = primary/git(primary, "rev-parse", "--git-path", "devflow-active").decode().strip()
    if journal.exists():
        raise Problem("Unfinished primary upgrade. Inspect devflow-active", 6)
    for name, entry in current["entries"].items():
        if not matches(name, read(primary, name), entry):
            raise Problem("Check migrated framework: "+name, 3)
    return primary, current


def resolve(root, master, key, lock):
    """Return a read-only view for one change, including digest reconstruction data."""
    folder = change_path(master, key)
    if not lock:
        return None
    token = pin_key(master, key)
    pins = lock.get("retained", {})
    if token not in pins:
        if any(k.endswith("/"+key) for k in pins):
            raise Problem(f"Verify original --change-root for {key}", 3)
        return None
    pin = pins[token]
    if pin["repo"] != root.name:
        raise Problem(f"Verify original repository for {key}", 3)
    if (folder.parent/"archive").is_dir() and any(
            p.name.endswith("-"+key) for p in (folder.parent/"archive").iterdir()):
        raise Problem(f"Verify reused change ID {key}", 3)
    manifests, paths = verified(root, lock)
    for name, entry in lock["entries"].items():
        if not matches(name, read(root, name), entry):
            raise Problem("Review changed managed file: "+name, 3)
    return dict(pin=pin, prefix=VERSIONS+pin["snapshot"]+"/", manifest=manifests[pin["snapshot"]],
                managed=set(lock["entries"]) | paths | {LOCK})


def project_records(root, view, records):
    """Recreate only verified framework contributions to the old digest."""
    manifest = view["manifest"]
    files = manifest["files"]
    # New files at a removed managed path are real project changes.
    unexpected = (set(files)-view["managed"]).intersection(records)
    if unexpected:
        raise Problem("Review recreated managed path: "+sorted(unexpected)[0], 3)
    agents = read(root, RULES)[0]
    original = read(root, view["prefix"]+RULES)[0]
    for path in view["managed"]:
        records.pop(path, None)
    for path in manifest["visible"]:
        digest = files[path]
        if path == RULES:
            digest = fingerprint(agents.replace(section(agents), original, 1))
        records[path] = (0, digest)
    return records


def protected_inputs(root, folders, lock, flow):
    """One Git scan per pass. Hash all inputs used by the legacy scope algorithm."""
    records = flow.file_records(root, None, check_types=False)
    fingerprints, results = {}, {}
    for key, folder in folders.items():
        view = resolve(root, folder.parents[2], key, lock)
        pin = view["pin"] if view else identity(lock)
        ref = pin.get("snapshot")
        if ref not in fingerprints:
            adjusted = project_records(root, view, records.copy()) if view else records
            fingerprints[ref] = flow.digest(str(root), adjusted)
        results[key] = fingerprints[ref]
    return results


def migration(args, root, master, raw, old, flow, journal, out):
    """Move one pin, never infer ownership of uncommitted business changes."""
    key = change_id(args.change)
    token = pin_key(master, key)
    folder = change_path(master, key)
    iso = flow.isolation_module()
    if old.get("profile") != CURRENT:
        raise Problem("Update the project with the current launcher before migration", 3)
    pin = old["retained"].get(token)
    if not pin:
        for entry in reversed(old["migrations"]):
            if entry["key"] == token and entry["plan"] == args.apply and entry["to"] == old["commit"]:
                out.update(plan=args.apply, repeated=True, to=old["commit"])
                return
        raise Problem(f"No retained version for {key}", 3)
    if bool(args.base) != bool(args.path):
        raise Problem("Use --base and --path together")
    args.action = "start"
    workspace = iso.Workspace(args, root)
    if git(root, "diff", "--cached", "--name-only", "--", LOCK):
        raise Problem("Review staged lock file before migration", 3)

    def preview():
        workspace.registered = iso.trees(root)
        workspace.read()
        view = resolve(root, master, key, old)
        if workspace.binding:
            workspace.verify(primary=True)
            if args.path:
                raise Problem("Already bound. Verify workspace status", 3)
        if args.path:
            workspace.new_path(args.path)
            iso.object_id(args.base)
            if iso.git(root, "rev-parse", "--verify", args.base+"^{commit}") != args.base:
                raise Problem("Check migration base", 3)
            if iso.git(root, "rev-parse", "HEAD") != args.base:
                raise Problem("Verify selected commits and migrate from the reviewed HEAD", 3)
            dirty = set()
            for query in (("diff", "--name-only", "-z", "HEAD"), ("diff", "--cached", "--name-only", "-z"),
                          ("ls-files", "--others", "--exclude-standard", "-z")):
                dirty.update(filter(None, git(root, *query).decode().split("\0")))
            mixed = [x for x in dirty-view["managed"] if not x.startswith("openspec/changes/")]
            if mixed:
                raise Problem("Separate mixed changes before migration: "+", ".join(sorted(mixed)[:5]), 3)
        folders = inventory(root, master, flow)
        requires_tree = not workspace.binding and len(folders) > 1
        if requires_tree and not args.path and (folder/"coding.md").exists():
            raise Problem("Review changes and supply --base and --path for isolated coding", 3)
        affected = ["prepare-release", "production"]
        stages = flow.routed(root, args, old)["stages"]
        current = flow.inspect(root)
        different = [stage for stage in stages if
                     [flow.local(root, p).read_bytes() for p in stages[stage]["sources"]] !=
                     [flow.local(root, p).read_bytes() for p in current[stage]["sources"]]]
        out.update(change=key, previous=pin, to=old["commit"], toRelease=old.get("release"),
                   changedStages=different, review=affected, needsWorkspace=requires_tree,
                   dryRun=args.dry_run)
        return flow.digest(token, fingerprint(raw[0]), iso.evidence(folder), str(args.path),
                           args.base, different, sorted(folders), flow.implementation(root, folder))

    try:
        plan_id = preview()
        out["plan"] = plan_id
        if args.dry_run:
            return
        if args.apply != plan_id:
            raise Problem("Migration plan expired. Repeat --dry-run", 3)
        with ExitStack() as locks:
            locks.enter_context(iso.lock(workspace.common))
            if args.path:
                workspace.store.mkdir(exist_ok=True)
            if workspace.store.is_dir():
                locks.enter_context(iso.lock(workspace.store))
            locks.enter_context(iso.lock(folder))
            if raw != read(root, LOCK) or preview() != plan_id:
                raise Problem("Migration plan expired. Repeat --dry-run", 3)
            updated = dict(old, retained=dict(old["retained"]), migrations=list(old["migrations"]))
            del updated["retained"][token]
            updated["migrations"].append(dict(key=token, plan=plan_id, previous=pin,
                                               to=old["commit"], review=out["review"]))
            data = flow.yaml.safe_dump(updated, sort_keys=True).encode()
            def verify():
                validate(root, flow)
                if args.path:
                    out["workspace"] = workspace.create(args)
            apply(root, journal, {LOCK:raw}, {LOCK:(data,raw[1])}, verify)
            out["changes"][LOCK] = "update"
    except iso.Blocked as exc:
        raise Problem(str(exc), 3) from exc


def launcher_version(flow):
    home = Path(__file__).resolve().parents[1]
    lock = load_lock(read(home, LOCK), flow)
    if lock:
        return display_version(lock["commit"], lock.get("release"))
    try:
        head = git(home, "rev-parse", "HEAD").decode().strip()
        names = git(home, "tag", "--points-at", head).decode().splitlines()
        tags = [t for t in names if re.fullmatch(SEMVER, t)]
        suffix = "（本地修改）" if git(home, "diff", "--name-only", "HEAD", "--", "scripts") else ""
        return display_version(head, tags[0] if len(tags) == 1 else None) + suffix
    except Problem:
        return "未标版本"


def execute(args, out):
    if sys.version_info < (3, 9):
        raise Problem("Requires Python 3.9 or later")
    for module in ("git", "openspec"):
        if not shutil.which(module):
            out["diagnostics"].append("Missing " + module)
    try:
        import yaml
        if not yaml.__version__.startswith("6."):
            raise Problem("Requires PyYAML 6.x")
    except ImportError:
        raise Problem("Missing PyYAML 6.x")
    import devflow as flow
    root = args.root.resolve(strict=True)
    if Path(git(root, "rev-parse", "--show-toplevel").decode().strip()).resolve() != root:
        raise Problem("Use the Git worktree root")
    journal = root/git(root, "rev-parse", "--git-path", "devflow-active").decode().strip()
    raw = read(root, LOCK)
    old = load_lock(raw, flow)
    if old:
        out.update(source=old["source"] or "local", **{"from": old["commit"]})
    elif args.command != "init" or args.locked:
        raise Problem("Missing lock. Run devflow init")
    if journal.exists():
        raise Problem("Inspect git rev-parse --git-path devflow-active for unfinished transaction", 6)
    master = (args.change_root or root).resolve(strict=True)
    if old:
        out["fromRelease"] = old.get("release")
    if args.command == "migrate":
        return migration(args, root, master, raw, old, flow, journal, out)
    if args.command == "version":
        out.update(version=old["version"], commit=old["commit"], release=old.get("release"),
                   launcher=launcher_version(flow))
        out["retained"] = {k:v["commit"] for k,v in old.get("retained", {}).items()
                           if k.startswith(master.name+"/") and (master/"openspec/changes"/k.split("/")[1]).is_dir()}
        if args.change:
            home, selected = linked_profile(root, master, args.change, old, flow)
            view = resolve(home, master, args.change, selected)
            out["effective"] = view["pin"] if view else identity(selected)
        return
    if args.command == "doctor":
        try:
            verified(root, old)
        except Problem as exc:
            raise Problem(str(exc)) from exc
        for name, entry in old["entries"].items():
            state = read(root, name)
            if not matches(name, state, entry):
                out["diagnostics"].append(("Modified: " if state else "Missing: ") + name)
        if out["diagnostics"]:
            raise Problem("Check dependencies and installed files")
        validate(root, flow)
        out["diagnostics"].append("Git, PyYAML, OpenSpec, managed files, skills and schema OK")
        return
    if root == Path(__file__).resolve().parents[1] and not old:
        raise Problem("Choose a business repository")
    location, label = source(args.source or (old or {}).get("source") or OFFICIAL)
    if label == "local" and Path(location) == root:
        raise Problem("Source equals destination")
    out["source"] = label
    commit, blobs = snapshot(location, old["commit"] if args.locked else args.version)
    if args.locked and LEGACY_ISOLATION in old["entries"] and ISOLATION not in old["entries"]:
        blobs.pop(ISOLATION, None)
    out["to"] = commit
    out["dryRun"] = args.dry_run
    release = (old.get("release") if old and old["commit"] == commit else
               published_name(root, location, commit, args.version, out))
    out["toRelease"] = release
    repairs = {}
    if old:
        verified(root, old, repairs if args.locked else None)
        for token, pin in old.get("retained", {}).items():
            alias = token.split("/")[0]
            if alias not in (root.name, master.name):
                raise Problem(f"Specify original --change-root for {alias}", 3)
            if pin["repo"] != root.name:
                raise Problem("Verify original repository: "+pin["repo"], 3)
    try:
        folders = inventory(root, master, flow) if old else {}
        initial = evidence_state(folders)
    except Problem as exc:
        out["blockers"].append(str(exc))
        raise
    before, changes = plan(root, old, raw, commit, blobs, label, args.locked, flow, out, folders, release)
    restore_snapshots(location, repairs, before, changes, out)

    def staged():
        return set(git(root, "diff", "--cached", "--name-only", "-z", "--").decode().split("\0"))
    pending = staged().intersection(changes)
    out["conflicts"].extend(sorted(pending))
    if pending or (out["conflicts"] and not args.locked) or out["blockers"]:
        raise Problem("请先核对受管文件冲突和暂存区。", 3)
    if not args.dry_run and changes:
        compare = old and commit != old["commit"] and folders
        def verify():
            if (old and evidence_state(inventory(root, master, flow)) != initial) or staged().intersection(changes):
                raise Problem("Plan expired", 3)
            validate(root, flow)
            if LOCK in changes:
                proposed = load_lock(changes[LOCK], flow)
                verified(root, proposed)
                if compare and protected_inputs(root, folders, proposed, flow) != inputs:
                    raise Problem("Approval inputs changed. Review project files", 3)
            elif repairs:
                verified(root, old)
            if old and evidence_state(inventory(root, master, flow)) != initial:
                raise Problem("Concurrent change. Repeat --dry-run", 3)
        iso = flow.isolation_module()
        try:
            with ExitStack() as locks:
                common = root/git(root, "rev-parse", "--git-common-dir").decode().strip()
                locks.enter_context(iso.lock(common))
                store = common/"devflow-isolation"
                if store.is_dir():
                    locks.enter_context(iso.lock(store))
                for folder in sorted(folders.values()):
                    locks.enter_context(iso.lock(folder))
                if old and evidence_state(inventory(root, master, flow)) != initial:
                    raise Problem("Plan expired", 3)
                inputs = protected_inputs(root, folders, old, flow) if compare else None
                apply(root, journal, before, changes, verify)
        except iso.Blocked as exc:
            raise Problem("Workspace busy. Retry later", 3) from exc
    if out["conflicts"]:
        out["partial"] = bool(changes and not args.dry_run)
        raise Problem("Local edits retained. Review conflicts.", 3)


def published_name(root, location, commit, requested, out):
    """Match tags to the fetched object, never pick a nearest tag or fetch twice."""
    refs = git(root, "ls-remote", "--tags", "--", location, remote=True).decode()
    tags = {}
    for row in refs.splitlines():
        oid, ref = row.split("\t", 1)
        tag = ref.removeprefix("refs/tags/").removesuffix("^{}")
        if ref.endswith("^{}") or tag not in tags:
            tags[tag] = oid
    if requested and not re.fullmatch(r"[0-9a-f]{40}", requested) and tags.get(requested) != commit:
        raise Problem("Tag changed during fetch. Retry --dry-run", 4)
    names = [name for name, oid in tags.items() if oid == commit and re.fullmatch(SEMVER, name)]
    if len(names) > 1:
        out["diagnostics"].append("同一提交有多个版本标签，请核对发布记录")
    return names[0] if len(names) == 1 else None


def display_version(commit, release, other=None):
    if not commit:
        return "未安装"
    size = 7
    while other and commit != other and commit[:size] == other[:size] and size < len(commit):
        size += 1
    if release and not (other and commit != other):
        return release
    return f"{release or '未标版本'}（{commit[:size]}）"


def human(command, out, code, verbose):
    heading = {"init":"安装", "update":"更新", "version":"版本", "doctor":"环境检查",
               "inspect":"阶段指引", "check":"阶段检查", "workspace":"工作区",
               "candidate":"候选版本", "migrate":"需求迁移"}.get(command, "命令")
    lines = []
    if code:
        state = {2:"输入或依赖异常", 3:"操作受阻", 4:"获取版本失败",
                 5:"已恢复原状态", 6:"需人工核对恢复记录"}.get(code,"操作失败")
        if out.get("recovery") == "restored":
            state = "已恢复原状态"
        elif code in (2, 3, 4) and command in ("init", "update", "migrate") and not out.get("partial"):
            state += "，未写入"
        lines.append(f"DevFlow {heading}未完成    {state}")
        if out.get("from"):
            lines.append("当前版本    "+display_version(out["from"], out.get("fromRelease")))
        if out.get("partial"):
            lines.append("已恢复部分缺失文件，本地修改已保留")
        if out.get("conflicts"):
            lines.append("请核对本地修改    " + "、".join(out["conflicts"]))
        if out.get("missing"):
            lines.append("待处理    " + "、".join(out["missing"]))
        if out.get("hint"):
            lines.append(out["hint"])
        if out.get("diagnostics"):
            messages = {
                "Missing lock. Run devflow init":"未找到安装记录，请先运行 devflow init。",
                "Git fetch failed. Check authentication, connectivity and version.":"无法获取框架版本，请核对网络、仓库权限和版本。",
                "Check lock, YAML, directory permissions and framework files":"请核对锁文件、YAML、目录权限与框架文件。",
                "Check dependencies and installed files":"依赖或受管文件异常，请按上方路径检查。",
                "Target cannot preserve active profiles. Keep the current version":"目标版本无法保留进行中的需求，请继续使用当前版本。",
                "Migration plan expired. Repeat --dry-run":"迁移计划已过期，请重新预演。",
                "Plan expired":"项目发生变化，请重新预演。",
            }
            lines.extend(messages.get(msg, msg) for msg in out["diagnostics"])
        lines.append({2:"请检查参数与依赖，运行 devflow --help 查看用法。",
                      3:"处理上述问题后重试。升级前可运行 devflow update --dry-run。",
                      4:"请检查仓库访问权限、网络及指定版本。",
                      5:"请核对原版本并运行 devflow doctor。",
                      6:"暂停写入，备份 devflow-active 并按 FLOW.md 核对恢复记录。"}.get(code,""))
    elif command in ("init","update"):
        counts = list(out["changes"].values())
        status = ("预演，未写入" if out["dryRun"] else
                  ("成功" if counts else "无需更新"))
        lines.append(f"DevFlow {heading}{status}")
        same = out.get("fromRelease") == out.get("toRelease")
        start = display_version(out["from"], out.get("fromRelease"), out["to"] if same else None)
        end = display_version(out["to"], out.get("toRelease"), out["from"] if same else None)
        lines.append(f"项目版本    {start} → {end}")
        lines.append("文件变更    新增 %d，更新 %d，删除 %d" %
                     tuple(counts.count(k) for k in ("create","update","delete")))
        if out.get("retained"):
            lines.append(f"{len(out['retained'])} 个进行中的需求沿用原版本，进度和审批记录保留")
        if not out.get("dryRun"):
            lines.append("新需求使用    "+end)
        else:
            lines.append("执行后新需求将使用    "+end)
        lines.extend(out.get("diagnostics", []))
    elif command == "version":
        lines.append("DevFlow 项目版本    "+display_version(out["commit"], out["release"]))
        lines.append(f"沿用原版本的需求    {len(out['retained'])} 个")
    elif command == "migrate":
        lines.append("需求迁移预演，未写入" if out.get("dryRun") else "需求迁移已完成")
        if out.get("previous"):
            prev = out["previous"]
            lines.append(out["change"]+"    "+display_version(prev["commit"],prev["release"])+
                         " → "+display_version(out["to"],out.get("toRelease")))
            if out["changedStages"]:
                lines.append("指引变化    "+"、".join(out["changedStages"]))
        if out.get("review"):
            lines.append("复核范围    "+"、".join(out["review"]))
        if out.get("needsWorkspace"):
            lines.append("进入编码前需独立工作区")
        if out.get("dryRun"):
            lines.append("确认后将 --dry-run 替换为 --apply "+out["plan"])
    else:
        lines.append("DevFlow 阶段指引" if command == "inspect" else
                     f"DevFlow {heading}"+("完成" if command in ("workspace","candidate") else "通过"))
        if command == "inspect":
            for stage, data in out["stages"].items():
                sources = data["sources"]
                if not verbose:
                    sources = [re.sub(r"^\.devflow/versions/[a-f0-9]{64}/", "保留版本 · ", p)
                               for p in sources]
                lines.append(f"{stage:8}  "+" → ".join(sources))
        for key, label in (("path","目录"),("branch","分支"),("base","基线"),("commit","提交"),
                           ("digest","差异摘要"),("run","运行编号"),("allSealed","全部封存")):
            if key in out and command != "inspect":
                lines.append(f"{label}    {out[key]}")
        if command == "candidate" and "diff" in out and not verbose:
            lines.append("使用 --verbose 查看完整差异后再复核来源。")
    if out.get("effective"):
        value = out["effective"]
        lines.append("需求有效版本    "+display_version(value["commit"],value.get("release"),
                     out.get("commit") if value.get("release")==out.get("release") else None))
    if verbose:
        for key, label in (("source","来源"), ("from","原提交"), ("to","目标提交"),
                           ("version","格式号"), ("launcher","启动器"), ("commit","完整提交"),
                           ("schema","规格目录"), ("reviewTemplate","交接模板"), ("plan","计划")):
            if key == "from" and command == "version":
                continue
            if out.get(key) is not None:
                lines.append(f"{label}    {out[key]}")
        for key, label in (("retained","保留"),("changes","文件"),("scopes","审批范围"),("effective","实际")):
            for name, value in sorted(out.get(key, {}).items()):
                if value is None:
                    continue
                if key == "effective":
                    name = {"profile":"规则", "commit":"提交", "repo":"仓库",
                            "snapshot":"材料摘要", "release":"发布版本"}.get(name,name)
                lines.append(f"{label}    {name}    {value}")
        if "diff" in out:
            lines.extend(out["commits"])
            lines.append(out["diff"])
    return "\n".join(lines)


def emit(args, result, code=0):
    if args.json:
        print(json.dumps(result, ensure_ascii=False))
    else:
        print(human(args.command, result, code, args.verbose))
    return code


class Parser(argparse.ArgumentParser):
    def print_help(self, file=None):
        if "--json" in sys.argv:
            print(json.dumps({"help": self.format_help()}, ensure_ascii=False))
        else:
            super().print_help(file)

    def error(self, message):
        if "--json" in sys.argv:
            print(json.dumps({"status": "error", "diagnostics": ["Invalid arguments. Check --help and use --locked or --version separately."]}))
            self.exit(2)
        super().error("参数有误，请运行 devflow --help 查看用法")


def main():
    parser = Parser(prog="devflow", description="DevFlow 项目安装、在途升级与工作区管理", epilog="默认中文摘要，--verbose 展开明细，--json 用于自动化。")
    commands = parser.add_subparsers(dest="command", required=True)
    descriptions = {"init":"安装或更新框架", "update":"兼容升级或预演", "version":"离线查询项目和需求版本",
                        "doctor":"检查本地安装", "migrate":"显式迁移单个需求", "inspect":"查看有效指引",
                        "check":"核对阶段证据", "workspace":"管理工作区", "candidate":"核实候选版本"}
    for name, label in descriptions.items():
        cmd = commands.add_parser(name, help=label, description=label)
        cmd.add_argument("--root", type=Path, default=Path("."))
        cmd.add_argument("--json", action="store_true", help="输出机器可读 JSON")
        cmd.add_argument("--verbose", action="store_true", help="完整版本与操作明细")
        cmd.add_argument("--change-root", type=Path)
        if name == "migrate":
            cmd.add_argument("--change", required=True)
            cmd.add_argument("--base")
            cmd.add_argument("--path", type=Path)
            mode = cmd.add_mutually_exclusive_group(required=True)
            mode.add_argument("--dry-run", action="store_true")
            mode.add_argument("--apply")
        if name == "version":
            cmd.add_argument("--change")
        if name in ("init", "update"):
            cmd.add_argument("--source")
            cmd.add_argument("--dry-run", action="store_true")
            group = cmd.add_mutually_exclusive_group()
            group.add_argument("--version")
            group.add_argument("--locked", action="store_true")
    args = parser.parse_args()
    out = {"recovery": None, "command": args.command, "source": None, "from": None, "to": None,
           "changes": {}, "conflicts": [], "blockers": [], "diagnostics": []}
    code = 0
    try:
        execute(args, out)
    except Problem as exc:
        code = exc.code
        if code == 5 or getattr(exc, "restored", False):
            out["recovery"] = "restored"
        if code == 6:
            out["recovery"] = "manual"
        if code == 3 and not out["blockers"] and not out["conflicts"]:
            out["blockers"].append(str(exc))
        out["diagnostics"].append(str(exc))
    except Exception:
        code = 2
        out["diagnostics"].append("Check lock, YAML, directory permissions and framework files")
    out["status"] = "error" if code else "ok"
    return emit(args, out, code)
