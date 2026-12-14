"""Project skill routing, worktree management and evidence checks."""
import hashlib
from functools import lru_cache
import json
from pathlib import Path
import re
import sys

if __name__ == "__main__" and sys.argv[1:2] and sys.argv[1] not in ("inspect", "check", "workspace", "candidate"):
    sys.dont_write_bytecode = True
    from installer import main as install_main
    sys.exit(install_main())

try:
    import yaml
except ImportError:
    if "--json" in sys.argv:
        print(json.dumps({"status":"error","diagnostics":["Install PyYAML 6.x"]}))
        sys.exit(2)
    print("请安装 PyYAML 6.x")
    sys.exit(2)

sys.dont_write_bytecode = True
if __package__:
    from . import installer
else:
    import installer


@lru_cache(maxsize=1)
def isolation_module():
    # Older launchers only copied the two original scripts and managed skill trees.
    import importlib.util
    root = Path(__file__).resolve().parents[1]
    name = "scripts/isolation.py"
    legacy = ".agents/skills/devflow-coding/scripts/isolation.py"
    lock = root / ".devflow/lock.yaml"
    if lock.is_file():
        entries = yaml.load(lock.read_bytes(), Loader)["entries"]
        if not isinstance(entries, dict):
            raise ValueError("invalid lock entries")
        if name not in entries:
            name = legacy
            file = root / name
            if (file.resolve() != file or not file.is_file() or
                    hashlib.sha256(file.read_bytes()).hexdigest() != entries[name]["sha256"]):
                raise ValueError("restore the managed legacy isolation module")
    spec = importlib.util.spec_from_file_location("devflow_isolation", root / name)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


# Bump this marker if retained scope calculation or manifest semantics change.
RETAINED_PROTOCOL = "retained-v1"
STAGES = "prd td coding test deploy".split()


class Invalid(Exception):
    pass


def require(ok, hint):
    if not ok:
        raise Invalid(hint)


def unique(pairs):
    result = {}
    for key, value in pairs:
        require(isinstance(key, str) and key not in result, "use unique string keys")
        result[key] = value
    return result


class Loader(yaml.SafeLoader):
    def construct_mapping(self, node, deep=False):
        return unique(self.construct_pairs(node, deep))

    def compose_node(self, parent, index):
        require(not self.check_event(yaml.AliasEvent), "remove YAML alias")
        return super().compose_node(parent, index)


def mapping(value, keys):
    require(isinstance(value, dict) and set(value) <= set(keys), "check mapping fields")
    return value


def local(root, relative):
    require(isinstance(relative, str) and relative.strip() and not Path(relative).is_absolute(),
            "use a relative path")
    path = (root / relative).resolve(strict=True)
    require(root in path.parents, "use a path inside the repository")
    return path


def skill(root, folder):
    path = local(root, folder)
    file = local(root, str(path.relative_to(root) / "SKILL.md"))
    require(file.is_file(), "provide a regular SKILL.md")
    sections = re.split(r"^---[ \t]*$", file.read_text(), maxsplit=2, flags=re.M)
    require(len(sections) == 3 and not sections[0] and sections[2].strip(), "add frontmatter and body")
    meta = yaml.load(sections[1], Loader)
    require(isinstance(meta, dict) and all(isinstance(meta.get(k), str) and meta[k].strip()
                                           for k in ("name", "description")), "add name and description")
    return str(file.relative_to(root))


def select(root, stage, stack, entry):
    mapping(entry, ["mode", "path", "base"])
    mode = entry.get("mode")
    require(mode in ("inherit", "extend", "override"), "check mode")
    require(mode == "extend" or "base" not in entry, "base requires extend")
    require(("path" in entry) == (mode != "inherit"), "check path for mode")
    base = entry.get("base", "stack" if stage in stack else "default")
    require(base in ("default", "stack"), "use stack or default")
    sources = []
    reasons = []
    selected = skill(root, stack[stage]) if stage in stack else None
    if mode != "override":
        if base == "stack":
            require(selected, "define stack mapping")
            sources.append(selected)
        else:
            sources.append(skill(root, ".agents/skills/devflow-" + stage))
        reasons.append(base)
    if mode != "inherit":
        custom = skill(root, entry["path"])
        if custom in sources:
            reasons.append("duplicate skipped")
        else:
            sources.append(custom)
            reasons.append("project")
    return dict(mode=mode, sources=sources, reason=reasons)


def inspect(root):
    name = ".devflow/config.yaml"
    cfg = {"version": 1}
    if (root / name).exists() or (root / name).is_symlink():
        cfg = yaml.load(local(root, name).read_text(), Loader)
    mapping(cfg, ["version", "stack", "skills"])
    require(type(cfg.get("version")) is int and cfg["version"] == 1, "set version: 1")
    stack = mapping(cfg.get("stack", {}), STAGES)
    entries = mapping(cfg.get("skills", {}), STAGES)
    result = {}
    for stage in STAGES:
        try:
            result[stage] = select(root, stage, stack, entries.get(stage, {"mode": "inherit"}))
        except Invalid as exc:
            raise Invalid(f"skills/stack.{stage}: {exc}") from None
        except (OSError, RuntimeError, ValueError, yaml.YAMLError):
            raise Invalid(f"skills/stack.{stage}: check paths and SKILL.md syntax") from None
    return result


ACTIONS = ["td", "coding", "test", "prepare-release", "production", "archive"]


def digest(*parts):
    return hashlib.sha256(json.dumps(parts, sort_keys=True).encode()).hexdigest()


def file_records(root, change, check_types=True):
    import subprocess
    proc = subprocess.run(["git", "-C", root, "ls-files", "-z", "--cached", "--others",
                           "--exclude-standard"], capture_output=True, check=False)
    require(proc.returncode == 0, "use a Git working tree")
    records = {}
    for name in sorted(filter(None, proc.stdout.decode().split("\0"))):
        file = root / name
        if change in file.parents or not file.exists():
            continue
        if file.is_symlink() or not file.is_file():
            require(not check_types, "review symlinks and submodules manually")
            records[name] = (0, "unsupported")
            continue
        with file.open("rb") as stream:
            h = hashlib.sha256()
            for chunk in iter(lambda: stream.read(65536), b""):
                h.update(chunk)
        records[name] = (file.stat().st_mode & 0o111, h.hexdigest())
    return records


def implementation(root, change, view=None):
    records = file_records(root, change)
    if view:
        installer.project_records(root, view, records)
    return digest(str(root), [(name, *records[name]) for name in sorted(records)])


def check(args, root, stages):
    isolation = isolation_module()
    require(args.action in ACTIONS, "choose a supported action")
    require(re.fullmatch(r"[a-z0-9][a-z0-9-]*", args.change or ""), "check change id")
    change = local((args.change_root or root).resolve(), "openspec/changes/" + args.change)
    if args.seal:
        require(args.action == "archive", "seal only after archive checks")
        checked = isolation.evidence(change)
    view = getattr(args, "view", None)
    shared = getattr(args, "shared", False)
    if shared and (change/"isolation.json").exists():
        raise isolation.Blocked("Verify change migration and workspace binding")
    ws = None if shared else isolation.for_check(args, root, change)
    repo = ws.repo if ws else root.name
    index = change / "gates.json"
    if not index.exists():
        return dict(allowed=False, missing=["recover gates.json from review.md"])
    data = json.loads(local(change, "gates.json").read_text(), object_pairs_hook=unique)
    mapping(data, ["version", "change", "approvals", "tasks", "checks", "deliveries"])
    require(type(data.get("version")) is int and data["version"] == 1 and
            data.get("change") == args.change, "check gates.json version and change")
    for key in ("tasks", "checks", "deliveries"):
        values = data.get(key, {})
        require(isinstance(values, dict), f"check {key} mapping")
        if key != "checks":
            require(all(isinstance(v, dict) for v in values.values()), f"check {key} records")
    approvals = data.get("approvals", [])
    require(isinstance(approvals, list) and all(isinstance(x, dict) for x in approvals),
            "check approvals array")
    missing, scopes = [], {}

    def read(name):
        if not (change / name).exists():
            missing.append(name)
            return ""
        value = local(change, str(name)).read_text()
        if not value.strip():
            missing.append(name)
        return value

    review = read("review.md")

    def decision(action, *parts):
        scope = digest(args.change, action, *parts)
        scopes[action] = scope
        records = [a for a in approvals if a.get("action") == action and
                   (action not in ("production", "prepare-release") or a.get("repo") == repo)]
        last = records[-1] if records else {}
        ref = last.get("reference")
        if not (last.get("status") == "approved" and last.get("scope") == scope and
                isinstance(ref, str) and ref.strip() and ref in review and last.get("date")):
            missing.append(action)
        return scope

    specs = {str(p.relative_to(change)): read(p.relative_to(change))
             for p in sorted(change.glob("specs/**/spec.md"))}
    if not specs:
        missing.append("specs")
    prd = decision("td", read("proposal.md"), read("prd.md"), specs)
    level = ACTIONS.index(args.action)
    if level >= 1:
        tasks = read("tasks.md")
        design = decision("coding", prd, read("design.md"),
                          re.sub(r"(?m)^([ \t]*[-*+] )\[[ xX]\]", r"\1[]", tasks))
    if level >= 2:
        read("coding.md")
        items = re.findall(r"(?m)^[ \t]*[-*+] \[(.)\]\s+(\S+)", tasks)
        evidence = data.get("tasks", {})
        if not items or len(set(k for _, k in items)) != len(items):
            missing.append("unique task IDs")
        for mark, key in items:
            item = evidence.get(key, {})
            if not (mark.lower() == "x" and item.get("red") in ("assertion", "scenario") and
                    item.get("green") == item.get("regression") == "pass" and
                    isinstance(item.get("evidence"), str) and item["evidence"].strip()):
                missing.append("TDD " + key)
    if level >= 3:
        checks = data.get("checks", {})
        ids = set(re.findall(r"\bAC-\d+(?:\.\d+)*", "\n".join(specs.values())))
        if not checks or ids - checks.keys() or any(v != "pass" for v in checks.values()):
            missing.append("required checks")
        delivery = data.get("deliveries", {}).get(repo, {})
        if ws:
            isolation.baseline(ws, args, delivery)
            isolation.receipts(ws, args.action, delivery)
        version = isolation.version(ws, delivery) if ws else implementation(root, change, view)
        accepted = decision("prepare-release", design, version, read("test-report.md"), checks)
    if level >= 4:
        read("release.md")
        if not all(isinstance(delivery.get(k), str) and delivery[k].strip()
                   for k in ("environment", "artifact")):
            missing.append("delivery target")
        prefix = view["prefix"] if view else ""
        plan = []
        for path in stages["deploy"]["sources"]:
            origin = args.home if Path(path).is_absolute() else root
            name = str(Path(path).relative_to(origin)) if Path(path).is_absolute() else path
            plan.append((name.removeprefix(prefix), local(origin, name).read_text()))
        if not (level == 5 and delivery.get("environment") == "documentation"
                and delivery.get("reason") and delivery.get("status") == "success"):
            if ws:
                plan.append(isolation.production(ws, delivery))
            decision("production", accepted, delivery.get("environment"), delivery.get("artifact"), plan)
        if level == 5 and (delivery.get("smoke") != "pass" or delivery.get("status") != "success"):
            missing.append("verified delivery")
    result = dict(allowed=not missing, missing=missing, scopes=scopes)
    if args.seal and not missing:
        require(ws is not None, "seal only isolated changes")
        result["allSealed"] = isolation.seal(ws, checked)
    return result


def routed(root, args, lock):
    args.view = None
    args.shared = False
    master = (args.change_root or root).resolve(strict=True)
    home, lock = installer.linked_profile(root, master, args.change, lock, sys.modules[__name__])
    stages = inspect(root)
    result = dict(version=1, stages=stages)
    args.home = home
    if home != root:
        result["effectiveRoot"] = str(home)
    if not lock:
        return result
    if args.change and args.action != "release":
        args.view = installer.resolve(home, master, args.change, lock)
    prefix = args.view["prefix"] if args.view else ""
    if prefix or home != root:
        for stage, plan in stages.items():
            original = ".agents/skills/devflow-"+stage+"/SKILL.md"
            if plan["sources"][0] == original:
                plan["sources"][0] = skill(home, prefix+original.removesuffix("/SKILL.md"))
                if home != root:
                    plan["sources"][0] = str(home/plan["sources"][0])
    effective = args.view["pin"] if args.view else installer.identity(lock)
    args.shared = effective["profile"] == installer.SHARED
    result.update(commit=lock["commit"], release=lock.get("release"),
                  effective=effective,
                  schema=prefix+"openspec/schemas/devflow", guide=prefix+"FLOW.md",
                  reviewTemplate=prefix+"review-template.md")
    return result


def main():
    parser = installer.Parser(prog="devflow")
    parser.add_argument("command", choices=["inspect", "check", "workspace", "candidate"])
    parser.add_argument("--root", type=Path, default=Path("."))
    parser.add_argument("--json", action="store_true")
    parser.add_argument("--verbose", action="store_true")
    parser.add_argument("--change-root", type=Path)
    parser.add_argument("--change")
    parser.add_argument("--action")
    try:
        isolation = isolation_module()
    except (OSError, TypeError, ValueError, KeyError, yaml.YAMLError):
        if "--json" in sys.argv:
            print(json.dumps(dict(error="INVALID_INPUT", hint="check isolation files and lock, use the current launcher to repair")))
        else:
            print("隔离模块或锁文件异常，请使用独立启动器修复。")
        return 2
    isolation.arguments(parser)
    args = parser.parse_args()
    try:
        root = args.root.resolve(strict=True)
        raw = installer.read(root, installer.LOCK)
        if raw and (root/".git").exists():
            journal = root/installer.git(root, "rev-parse", "--git-path", "devflow-active").decode().strip()
            if journal.exists():
                raise installer.Problem("Inspect unfinished devflow-active transaction", 6)
        lock = installer.load_lock(raw, sys.modules[__name__])
        output = routed(root, args, lock)
        stages = output["stages"]
        if args.command in ("workspace", "candidate"):
            if args.shared:
                raise isolation.Blocked("旧共享目录需求请先用 devflow migrate 预演迁移。")
            result = isolation.execute(args, root)
            if lock:
                result["effective"] = output["effective"]
            output = result
        elif args.command == "check":
            output.update(check(args, root, stages))
        return installer.emit(args, output, 0 if output.get("allowed", True) else 3)
    except installer.Problem as exc:
        return installer.emit(args, dict(allowed=False, missing=[str(exc)]), exc.code)
    except isolation.Blocked as exc:
        return installer.emit(args, dict(allowed=False, missing=[str(exc)]), 3)
    except (Invalid, OSError, RuntimeError, ValueError, KeyError, TypeError, IndexError, yaml.YAMLError) as exc:
        hint = str(exc) if isinstance(exc, Invalid) else "check file paths, permissions and syntax"
        return installer.emit(args, dict(error="INVALID_INPUT", location=".devflow/config.yaml or change", hint=hint), 2)


if __name__ == "__main__":
    sys.exit(main())
