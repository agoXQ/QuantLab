#!/usr/bin/env python3
"""Offline SQL generator for first commissioning of the D9 console.

Print a read-only inventory with --probe DATABASE. Prepare a private, new
directory with --plan FILE --system-id ID --out DIR. No connection or execution.
The plan is the reviewed object of 11 ordered JSON arrays from direct-grants.py.
Run each phase separately, following manifest.json, with psql -XAtqw
-v ON_ERROR_STOP=1 -d DATABASE -f FILE. Never use --single-transaction.
Verify the primary, backups, HBA, lock ownership and absence of conflicting
work before provisioning. Stop and inspect on error, never repeat a CREATE.
The revoke phase is a separate rollback operation. It preserves the NOLOGIN
roles, schema, database, application data, audit, receipts and generation.
This tool grants no membership, supplies no password and never enables LOGIN.
Administrator ID 1 is enforced by the application, not by a PG role alias.
"""
import argparse
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import tarfile

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("direct_grants", HERE / "direct-grants.py")
g = importlib.util.module_from_spec(spec)
spec.loader.exec_module(g)
CONTROL = g.CONTROL
OWNER = "ql_console_owner"
ROLE_FILTER = "^(sql_(ctl$|ro_|rw_)|ql_console_owner$)"
STANDALONE = "-- Standalone statement, never wrap CREATE DATABASE in a transaction.\n"
POLICY = {
    "search_path": "pg_catalog", "log_statement": "none", "log_min_duration_statement": "-1",
    "log_min_duration_sample": "-1", "log_parameter_max_length": "0",
    "log_parameter_max_length_on_error": "0", "log_min_error_statement": "panic",
    "log_min_messages": "fatal", "log_error_verbosity": "terse",
}


def sha(data):
    return hashlib.sha256(data).hexdigest()


def canonical(obj):
    # Same representation used by backup-targets.py via backup-console.stable_digest.
    return (json.dumps(obj, ensure_ascii=True, sort_keys=True, separators=(",", ":"), allow_nan=False)
            + "\n").encode()


def probe(db):
    """Counts only. The role-aware checks in direct-grants remain authoritative."""
    g.require(db in g.DBS + (CONTROL, "postgres"), "wrong inventory database")
    return f"""BEGIN READ ONLY;
SET LOCAL search_path=pg_catalog;
SET LOCAL statement_timeout='10s';
DO $check$ BEGIN IF current_database()<>'{db}' THEN RAISE EXCEPTION 'wrong database'; END IF; END $check$;
WITH rel AS (
 SELECT c.oid,n.nspname,c.relacl,
  EXISTS(SELECT FROM pg_depend d WHERE d.classid='pg_class'::regclass AND d.objid=c.oid
         AND d.deptype='e') AS extension
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname !~ '^pg_' AND n.nspname<>'information_schema'
), exposed AS (
 SELECT DISTINCT oid,extension FROM rel CROSS JOIN LATERAL aclexplode(relacl) x WHERE grantee=0
), elevated AS (
 SELECT p.oid FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
 WHERE n.nspname !~ '^pg_' AND n.nspname<>'information_schema' AND p.prosecdef
 AND EXISTS(SELECT FROM aclexplode(coalesce(p.proacl,acldefault('f',p.proowner)))
            WHERE grantee=0 AND privilege_type='EXECUTE')
 AND EXISTS(SELECT FROM aclexplode(n.nspacl) WHERE grantee=0 AND privilege_type='USAGE')
)
SELECT jsonb_build_object(
 'database',current_database(),'primary',NOT pg_is_in_recovery(),
 'system',(SELECT system_identifier::text FROM pg_control_system()),
 'version',current_setting('server_version_num'),'publicDatabase',({g.PUBLIC_DB}),
 'reservedRoles',(SELECT count(*) FROM pg_roles WHERE rolname ~ '{ROLE_FILTER}'),
 'controlExists',EXISTS(SELECT FROM pg_database WHERE datname='{CONTROL}'),
 'schemaExists',to_regnamespace('ql_console') IS NOT NULL,
 'publicCreate',(SELECT count(*) FROM pg_namespace n CROSS JOIN LATERAL aclexplode(n.nspacl)
    WHERE grantee=0 AND privilege_type='CREATE' AND n.nspname !~ '^pg_'),
 'publicObjects',(SELECT count(*) FROM exposed WHERE NOT extension),
 'publicExtensionObjects',(SELECT count(*) FROM exposed WHERE extension),
 'publicColumns',(SELECT count(*) FROM rel JOIN pg_attribute a ON a.attrelid=rel.oid
   CROSS JOIN LATERAL aclexplode(a.attacl) WHERE grantee=0),
 'publicDefiner',(SELECT count(*) FROM elevated));
ROLLBACK;
"""


def package():
    exports = json.loads((HERE / "market-exports.json").read_bytes())
    candidates = json.loads((HERE / "market-candidates.json").read_bytes())
    reviewed, = [item for item in candidates if item["binding"]["repo"] == "QuantLab"]
    be = exports["QuantLab"]
    g.require(all(be[k] == reviewed[k] for k in ("commit", "tree", "digest"))
              and be["generation"] == reviewed["binding"]["generation"]
              and be["buildRun"] != be["testRun"] and be["build"] != be["test"],
              "candidate and exports do not match")
    archive = Path(be["build"]) / be["file"]
    digest = sha(archive.read_bytes())
    g.require((Path(exports["qa"]) / "logs/backend-archive.sha256").read_text().split()
              == [digest, be["file"]], "backend package mismatch")
    with tarfile.open(archive) as a:
        g.require(len(a.getnames()) == len(set(a.getnames())) == 20 and all(m.isfile() for m in a),
                  "unexpected package contents")
        candidate = json.load(a.extractfile("candidate.json"))
        g.require(all(candidate[k] == be[k] for k in ("commit", "tree", "buildRun"))
                  and candidate["enabledByDefault"] is False and candidate["change"] == HERE.parent.name
                  and candidate["platform"] == "linux/amd64"
                  and candidate["dependencyLockSHA256"] == be["dependencyLock"], "unexpected candidate")
        scripts = {}
        for path in ("app/sqlconsole/migrations/control.sql", "app/sqlconsole/migrations/target.sql",
                     "deploy/production/sql-console/role-policy.sql"):
            raw = a.extractfile(path).read()
            g.require(all(raw == (Path(be[k]) / path).read_bytes() for k in ("test", "build"))
                      and raw == (Path(reviewed["binding"]["path"]) / path).read_bytes(),
                      "migration drift: " + path)
            scripts[Path(path).stem] = raw.decode()
    return be["commit"], digest, scripts


def checked(condition, message):
    return ("DO $guard$ BEGIN IF (" + condition + ") IS DISTINCT FROM TRUE THEN RAISE EXCEPTION '"
            + message + "'; END IF; END $guard$;\n")


def array(names):
    g.require(all(re.fullmatch("[a-z_][a-z_0-9]*", name) for name in names), "invalid name")
    return "ARRAY[" + ",".join("'" + n + "'" for n in names) + "]::text[]"


def alone(sql, read_only):
    start = "BEGIN READ ONLY;\n" if read_only else "BEGIN;\n"
    end = "ROLLBACK;\n" if read_only else "COMMIT;\n"
    g.require(sql.startswith(start) and sql.endswith(end), "unexpected transaction wrapper")
    return sql[len(start):-len(end)]


class Bundle:
    read_package = staticmethod(package)

    def __init__(self, plan, system):
        g.require(re.fullmatch("[1-9][0-9]{15,19}", system), "need decimal system identifier")
        g.require(set(plan) == set(g.DBS), "need all 11 business databases")
        self.system, self.plan = system, plan
        self.commit, self.archive, self.source = self.read_package()
        self.scope = sha(canonical(plan))
        self.marker = "d9-" + sha(canonical([self.system, self.scope, self.archive]))
        self.write = [db for db in g.DBS if any(row["delete"] is True for row in plan[db])]
        self.users = (["sql_ctl"] + ["sql_ro_" + db[9:] for db in g.DBS]
                      + ["sql_rw_" + db[9:] for db in self.write])
        self.roles = self.users + [OWNER]
        self.sql = []
        for db in g.DBS:
            # Validate names and snapshot metadata before creating any output.
            g.generate(db, "verify", 1 if db in self.write else None, self.plan)

    def primary(self, db):
        return checked(f"""current_database()='{db}' AND current_user=session_user
 AND NOT pg_is_in_recovery() AND current_setting('server_version_num')='160016'
 AND (SELECT system_identifier::text FROM pg_control_system())='{self.system}'
 AND (SELECT rolsuper FROM pg_roles WHERE rolname=current_user)""", "wrong primary or provisioning role")

    def members(self, frozen=True):
        identities = array(self.roles)
        flags = "rolcanlogin OR " if frozen else ""
        policy = "ARRAY[" + ",".join("'" + k + "=" + v + "'" for k, v in POLICY.items()) + "]::text[]"
        return checked(f"""(SELECT count(*) FROM pg_roles WHERE rolname ~ '{ROLE_FILTER}')={len(self.roles)}
 AND NOT EXISTS (SELECT FROM pg_roles r WHERE r.rolname ~ '{ROLE_FILTER}' AND (
      r.rolname<>ALL({identities}) OR {flags}rolsuper OR rolinherit OR rolcreatedb OR rolcreaterole
      OR rolreplication OR rolbypassrls OR (rolname='{OWNER}' AND rolcanlogin)
      OR shobj_description(r.oid,'pg_authid') IS DISTINCT FROM '{self.marker}'
      OR EXISTS(SELECT FROM pg_auth_members WHERE roleid=r.oid OR member=r.oid)
      OR (r.rolname<>'{OWNER}' AND NOT EXISTS(
         SELECT FROM pg_db_role_setting s WHERE s.setrole=r.oid AND setdatabase=0
         AND setconfig @> {policy} AND cardinality(setconfig)=cardinality({policy})))
      OR EXISTS(SELECT FROM pg_db_role_setting s WHERE s.setrole=r.oid AND setdatabase<>0)))""",
                       "role scope attributes policy or deployment tag mismatch")

    def quiet(self):
        return checked(f"""NOT EXISTS (SELECT FROM pg_stat_activity WHERE usename=ANY({array(self.roles)}))
 AND NOT EXISTS (SELECT FROM pg_prepared_xacts WHERE owner=ANY({array(self.roles)}))""",
                       "sessions or prepared transactions remain")

    def fresh(self):
        return checked(f"""NOT EXISTS(SELECT FROM pg_roles WHERE rolname ~ '{ROLE_FILTER}')
 AND NOT EXISTS(SELECT FROM pg_database WHERE datname='{CONTROL}')
 AND (SELECT count(*) FROM pg_database WHERE datname=ANY({array(g.DBS)}) AND datallowconn)={len(g.DBS)}""",
                       "role collision database collision or missing business database")

    def roles_sql(self):
        policy = self.source["role-policy"]
        g.require(policy.count('ALTER ROLE :"role" SET ') == len(POLICY), "unexpected log policy")
        body = self.fresh()
        for role in self.roles:
            body += (f"CREATE ROLE {role} NOLOGIN NOINHERIT NOSUPERUSER NOCREATEROLE NOCREATEDB "
                     "NOREPLICATION NOBYPASSRLS;\n" + f"COMMENT ON ROLE {role} IS '{self.marker}';\n")
            if role != OWNER:
                body += policy.replace(':"role"', role) + "\n"
        return body + self.members()

    def control_identity(self, enabled):
        tag = f"IS NOT DISTINCT FROM '{self.marker}'" if enabled else "IS NULL"
        return checked(f"""EXISTS(SELECT FROM pg_database d WHERE datname='{CONTROL}'
 AND datdba='{OWNER}'::regrole AND datallowconn={str(enabled).lower()} AND NOT datistemplate
 AND shobj_description(oid,'pg_database') {tag}
 AND (NOT datallowconn OR NOT EXISTS(SELECT FROM aclexplode(coalesce(d.datacl,acldefault('d',d.datdba)))
      WHERE grantee=0)))""",
                       "wrong control database identity")

    def migration(self, db):
        schema = checked("to_regnamespace('ql_console') IS NULL", "reserved schema collision")
        if db not in self.write + [CONTROL]:
            return schema
        source = self.source["control" if db == CONTROL else "target"]
        # Never merge with pre-existing objects. Only the newly created private
        # schema is owned by this NOLOGIN migration role in a business database.
        inner = alone(source, False)
        create = "CREATE SCHEMA IF NOT EXISTS ql_console;"
        g.require(inner.count(create) == 1, "migration shape changed")
        inner = inner.replace(create, f"CREATE SCHEMA ql_console AUTHORIZATION {OWNER};\nSET LOCAL ROLE {OWNER};")
        inner = inner.replace("CREATE TABLE IF NOT EXISTS", "CREATE TABLE")
        inner = inner.replace("INDEX IF NOT EXISTS", "INDEX")
        if db != CONTROL:
            inner += "INSERT INTO ql_console.instance(target,generation) VALUES(current_database(),1);\n"
        return schema + inner + f"COMMENT ON SCHEMA ql_console IS '{self.marker}';\nRESET ROLE;\n"

    def migrated(self, db):
        if db not in self.write + [CONTROL]:
            return checked("to_regnamespace('ql_console') IS NULL", "unexpected schema in reader database")
        tables = ["event", "intent", "policy_epoch", "workspace"] if db == CONTROL else ["instance", "receipt"]
        return checked(f"""EXISTS(SELECT FROM pg_namespace n WHERE nspname='ql_console'
      AND nspowner='{OWNER}'::regrole AND obj_description(n.oid,'pg_namespace')='{self.marker}')
 AND (SELECT array_agg(relname::text ORDER BY relname::text COLLATE "C")
    FROM pg_class WHERE relnamespace='ql_console'::regnamespace AND relkind='r')={array(tables)}
 AND NOT EXISTS(SELECT FROM pg_class WHERE relnamespace='ql_console'::regnamespace
     AND (relowner<>'{OWNER}'::regrole OR relhastriggers OR relhasrules OR relrowsecurity OR relispartition
          OR relkind NOT IN ('r','S','i')))""", "unexpected console schema tables or owner")

    def reviewed(self, db):
        snapshot = canonical(self.plan[db]).hex()
        return checked(f"""(SELECT jsonb_agg(info) FROM ({g.database_plan(False)}) p)
 = convert_from(decode('{snapshot}','hex'),'UTF8')::jsonb""", "reviewed catalog or database ACL changed")

    def preflight(self, db):
        raw = probe(db)
        query = raw[raw.index("WITH rel AS"):].removesuffix(";\nROLLBACK;\n")
        counters = ("publicCreate", "publicObjects", "publicExtensionObjects", "publicColumns", "publicDefiner")
        condition = " AND ".join("(item->>'" + k + "')::int=0" for k in counters)
        return self.fresh() + self.reviewed(db) + checked(
            f"(SELECT {condition} FROM ({query}) AS inventory(item))",
            "unexpected PUBLIC exposure") + checked(
            "to_regnamespace('ql_console') IS NULL", "reserved schema collision")

    def no_pending(self):
        return checked("""NOT EXISTS (SELECT FROM ql_console.intent
 WHERE state IN ('PREVIEWED','EXECUTING','UNKNOWN'))""", "resolve pending operations first")

    def revoke(self, verify):
        # The exact ACL check and all normal D9 restrictions must succeed first.
        # Derive revocation only from the same effective privilege set, never
        # drop objects, revoke PUBLIC or remove evidence needed for recovery.
        original = "\nIF bad THEN RAISE EXCEPTION 'ACL mismatch'; END IF;"
        g.require(verify.count(original) == 1, "cannot bind revoke to ACL verification")
        revoke = g.GRANT.replace("@EXPECTED@", g.EXPECTED).replace("GRANT %s%s ON %s %I%s TO %I",
                                                                  "REVOKE %s%s ON %s %I%s FROM %I")
        g.require("REVOKE %s" in revoke and "GRANT %s" not in revoke, "unexpected grants")
        return verify.replace(original, original + "\n" + revoke + """
IF EXISTS(SELECT FROM pg_shdepend d JOIN pg_roles r
    ON d.refclassid='pg_authid'::regclass AND d.refobjid=r.oid WHERE r.rolname=ANY(roles))
 THEN RAISE EXCEPTION 'residual role dependencies'; END IF;""")

    def add(self, phase, db, label, body, readonly=False):
        statement = ("BEGIN READ ONLY;\n" if readonly else "BEGIN;\n")
        statement += "SET LOCAL search_path=pg_catalog;\nSET LOCAL lock_timeout='500ms';\n"
        statement += "SET LOCAL statement_timeout='20s';\n" + self.primary(db) + body
        statement += "ROLLBACK;\n" if readonly else "COMMIT;\n"
        self.sql.append((phase, db, label, statement))

    def generate(self):
        g.require(not self.sql, "a bundle is single-use")
        for db in g.DBS:
            self.add("preflight", db, "initial", self.preflight(db), True)
        self.add("initial", "postgres", "roles", self.roles_sql())
        # The one non-transactional operation is guarded in the same psql
        # session. Its new DB refuses connections until its ACL is installed.
        create = ("SET search_path=pg_catalog;\nSET statement_timeout='30s';\n" +
                  self.primary("postgres") + self.members() +
                  checked(f"NOT EXISTS(SELECT FROM pg_database WHERE datname='{CONTROL}')", "control DB exists") +
                  STANDALONE + f"CREATE DATABASE {CONTROL} OWNER {OWNER} TEMPLATE template0 ALLOW_CONNECTIONS false;\n")
        self.sql.append(("initial", "postgres", "create-control", create))
        self.add("initial", "postgres", "restrict-control", self.members() + self.control_identity(False) +
                 f"REVOKE ALL ON DATABASE {CONTROL} FROM PUBLIC;\nCOMMENT ON DATABASE {CONTROL} IS '{self.marker}';\n"
                 f"ALTER DATABASE {CONTROL} ALLOW_CONNECTIONS true;\n" + self.control_identity(True))
        for db in (CONTROL, *g.DBS):
            generation = 1 if db in self.write else None
            grant = alone(g.generate(db, "grant", generation, self.plan), False)
            verify = alone(g.generate(db, "verify", generation, self.plan), True)
            prefix = self.members() + self.control_identity(True) + self.quiet()
            self.add("initial", db, "migrate-grant", prefix + self.migration(db) + self.migrated(db) + grant)
            self.add("verify", db, "check", prefix + self.migrated(db) + verify, True)
        # Run only after the console is closed and all pending operations have
        # been resolved. NOLOGIN does not terminate sessions or alter passwords.
        self.add("revoke", CONTROL, "drain", self.members(False) + self.control_identity(True)
                 + self.migrated(CONTROL) + self.no_pending() + self.quiet(), True)
        self.add("revoke", "postgres", "freeze", self.members(False) + self.control_identity(True)
                 + "".join(f"ALTER ROLE {r} NOLOGIN;\n" for r in self.users) + self.members())
        self.add("revoke", CONTROL, "recheck", prefix + self.migrated(CONTROL) + self.no_pending(), True)
        for db in (*g.DBS, CONTROL):
            verify = alone(g.generate(db, "verify", 1 if db in self.write else None, self.plan), True)
            self.add("revoke", db, "revoke", prefix + self.migrated(db) +
                     (self.no_pending() if db == CONTROL else "") + self.revoke(verify))
        return self.sql

    def save(self, out):
        rows = self.generate()
        versions = json.loads((HERE / "market-exports.json").read_bytes())
        candidates = json.loads((HERE / "market-candidates.json").read_bytes())
        web, = [x for x in candidates if x["binding"]["repo"] == "QuantLab-FE"]
        g.require(versions["QuantLab"]["commit"] == self.commit and
                  all(web[k] == versions["QuantLab-FE"][k] for k in ("commit", "tree", "digest")),
                  "joint candidate drift")
        manifest = dict(commit=self.commit, webCommit=web["commit"], package=self.archive,
                        system=self.system, plan=self.scope,
                        admins=["1"], generation=1, roleMarker=self.marker, owner=OWNER,
                        roles=self.users, writable=self.write, entries=[],
                        sources={f: sha((HERE / f).read_bytes()) for f in
                                 ("market-exports.json", "market-candidates.json", "direct-grants.py",
                                  "prepare-roles.py")})
        out.mkdir(mode=0o700)
        for seq, (phase, db, label, statement) in enumerate(rows, 1):
            path = out / f"{seq:02d}-{phase}-{db}-{label}.sql"
            with path.open("x") as f:
                f.write(statement)
            manifest["entries"].append(dict(file=path.name, database=db, phase=phase, sha256=sha(path.read_bytes())))
        (out / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
        return manifest


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--probe", choices=(*g.DBS, "postgres", CONTROL))
    parser.add_argument("--plan", type=Path)
    parser.add_argument("--system-id")
    parser.add_argument("--out", type=Path)
    a = parser.parse_args()
    if a.probe:
        print(probe(a.probe), end="")
    else:
        g.require(a.plan and a.system_id and a.out, "supply --plan, --system-id and --out")
        os.umask(0o077)
        plans = json.loads(a.plan.read_bytes())
        result = Bundle(plans, a.system_id).save(a.out)
        print("Prepared", len(result["entries"]), "offline scripts. Review each phase in manifest.json.")
