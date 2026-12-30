"""Run init DIR, then run DIR inside the isolated PostgreSQL network namespace.

Copy DIR/gateway.json to the isolated gateway between steps. Use an empty
private directory. Remove both copies when discarding the test containers.
"""
import base64
import hashlib
import hmac
import http.client
import json
import os
import re
import secrets
import stat
import subprocess
import sys
import time
import uuid
from pathlib import Path


NAME = "ql-core-web-d6fe46c-926455a-02"
KID = "ql-isolated"
STAGE = "isolation"


def require(ok):
    if not ok:
        raise RuntimeError("check failed")


def docker(*args, sql=""):
    return subprocess.run(
        ["docker", "--host", "unix:///var/run/docker.sock", *args],
        input=sql, text=True, capture_output=True, timeout=12, check=True,
        env={"PATH": "/usr/sbin:/usr/bin:/sbin:/bin"},
    ).stdout.strip()


def isolated_id():
    fields = "{{.Id}} {{.Name}} {{.State.Pid}} {{.State.Running}} {{.HostConfig.NetworkMode}}"
    cid, name, pid, running, network = docker(
        "inspect", "--type", "container", "--format", fields, NAME
    ).split()
    require(re.fullmatch("[0-9a-f]{64}", cid) and name == "/" + NAME)
    require(running == "true" and network == "none" and int(pid) > 1)
    require(os.path.samefile("/proc/self/ns/net", f"/proc/{pid}/ns/net"))
    require(not os.path.samefile("/proc/self/ns/net", "/proc/1/ns/net"))
    return cid


def gateway(secret):
    return {
        "HttpPort": 8000,
        "Token": {"Issuer": KID, "ActiveKeyID": KID,
                  "Keys": [{"ID": KID, "Secret": secret}]},
        "Community": {"Endpoints": ["127.0.0.1:8096"], "Timeout": 3000},
    }


def access(secret, user):
    # Same access claims as app/user/infrastructure/token/jwt.go, test key only.
    def encode(raw):
        return base64.urlsafe_b64encode(raw).rstrip(b"=")
    now = int(time.time())
    header = {"alg": "HS256", "typ": "JWT", "kid": KID}
    claims = {"iss": KID, "sub": str(user), "aud": ["access"], "iat": now,
              "exp": now + 180, "jti": str(uuid.uuid4())}
    raw = b".".join(encode(json.dumps(v).encode()) for v in (header, claims))
    sig = hmac.new(secret.encode(), raw, hashlib.sha256).digest()
    return "Bearer " + (raw + b"." + encode(sig)).decode()


def request(auth, method, path, status):
    conn = http.client.HTTPConnection("127.0.0.1", 8000, timeout=5)
    try:
        headers = {"Authorization": auth} if auth else {}
        conn.request(method, "/api/v1/community/" + path, headers=headers)
        response = conn.getresponse()
        require(response.status == status)
        if method == "GET":
            require(response.getheader("Cache-Control") == "private, no-store")
        if status == 200:
            body = json.loads(response.read(8192))
            require(body["code"] == 0)
            return body["data"]
    finally:
        conn.close()


def exercise(cid, secret):
    global STAGE

    def sql(statement):
        require(isolated_id() == cid)
        return docker("exec", "-i", cid, "psql", "-XAtq", "-v", "ON_ERROR_STOP=1",
                      "-w", "-h", "/var/run/postgresql", "-U", "quantlab",
                      "-d", "quantlab_community", sql=statement)

    # Explicit IDs do not advance any sequence. Never use a restored post.
    post = 8_000_000_000_000_000 + secrets.randbelow(900_000_000_000_000)
    users = (post + 1, post + 2)
    marker = "ql-isolated-" + secrets.token_hex(16)
    tokens = [access(secret, u) for u in users]
    read = f"reactions?ids={post}"
    STAGE = "anonymous"
    request(None, "GET", read, 401)
    STAGE = "fixture"
    require(sql(f"""
        SELECT NOT EXISTS (SELECT FROM public.community_content WHERE id={post}
                OR author_id IN {users})
           AND NOT EXISTS (SELECT FROM public.community_comment
                WHERE content_id={post} OR user_id IN {users})
           AND NOT EXISTS (SELECT FROM public.community_content_like
                WHERE content_id={post} OR user_id IN {users})
           AND NOT EXISTS (SELECT FROM public.community_content_favorite
                WHERE content_id={post} OR user_id IN {users});
    """) == "t")
    where = f"id={post} AND title='{marker}' AND author_id={users[0]}"
    require(sql(f"""INSERT INTO public.community_content
        (id, content_type, title, author_id, status, visibility)
        VALUES ({post}, 'post', '{marker}', {users[0]}, 2, 2) RETURNING 1;""") == "1")

    def check(likes, favorites):
        for i, token in enumerate(tokens):
            expected = {"content_id": post, "available": True, "liked": i in likes,
                        "favorited": i in favorites, "like_count": len(likes),
                        "favorite_count": len(favorites)}
            items = request(token, "GET", read, 200)["items"]
            require(json.dumps(items, sort_keys=True) == json.dumps([expected], sort_keys=True))
        tests = []
        for kind, active in (("like", likes), ("favorite", favorites)):
            ids = ",".join(str(users[i]) for i in sorted(active))
            tests.append(f"""{kind}_count={len(active)} AND
                ARRAY(SELECT user_id FROM public.community_content_{kind}
                      WHERE content_id={post} ORDER BY user_id)=ARRAY[{ids}]::bigint[]""")
        require(sql("SELECT " + " AND ".join(tests) +
                    f" FROM public.community_content WHERE {where};") == "t")

    try:
        STAGE = "initial"
        check(set(), set())
        STAGE = "add"
        for _ in range(2):
            request(tokens[0], "POST", f"contents/{post}/likes", 200)
            request(tokens[1], "POST", f"contents/{post}/favorites", 200)
        check({0}, {1})
        request(tokens[1], "POST", f"contents/{post}/likes", 200)
        request(tokens[0], "POST", f"contents/{post}/favorites", 200)
        check({0, 1}, {0, 1})
        STAGE = "remove"
        for _ in range(2):
            request(tokens[0], "DELETE", f"contents/{post}/likes", 204)
            request(tokens[1], "DELETE", f"contents/{post}/favorites", 204)
        check({1}, {0})
        request(tokens[1], "DELETE", f"contents/{post}/likes", 204)
        request(tokens[0], "DELETE", f"contents/{post}/favorites", 204)
        STAGE = "restored"
        check(set(), set())
    finally:
        # Restrict even failure cleanup to this run's marked fixture and identities.
        prior = STAGE
        STAGE = "cleanup"
        require(sql(f"""
            BEGIN;
            DELETE FROM public.community_content_like WHERE content_id={post}
                AND user_id IN {users} AND EXISTS (SELECT FROM public.community_content WHERE {where});
            DELETE FROM public.community_content_favorite WHERE content_id={post}
                AND user_id IN {users} AND EXISTS (SELECT FROM public.community_content WHERE {where});
            DELETE FROM public.community_content WHERE {where} RETURNING 1;
            COMMIT;
            SELECT NOT EXISTS (SELECT FROM public.community_content WHERE id={post})
               AND NOT EXISTS (SELECT FROM public.community_content_like WHERE content_id={post})
               AND NOT EXISTS (SELECT FROM public.community_content_favorite WHERE content_id={post});
        """) == "1\nt")
        STAGE = prior
    print("PASS isolated reactions anonymous dual-user add remove idempotency database restored cleanup")


def main():
    global STAGE
    _, command, directory = sys.argv
    cid = isolated_id()
    STAGE = "private config"
    root = Path(directory)
    info = root.lstat()
    require(stat.S_ISDIR(info.st_mode) and info.st_uid == os.geteuid() and not info.st_mode & 0o077)
    path = root / "gateway.json"
    prefix = KID + "-" + cid + "-"
    if command == "init":
        fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        with os.fdopen(fd, "w") as output:
            json.dump(gateway(prefix + secrets.token_hex(32)), output)
        print("PASS isolated gateway init")
        return
    require(command == "run")
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode) and info.st_uid == os.geteuid() and not info.st_mode & 0o077)
    config = json.loads(path.read_text())
    secret = config["Token"]["Keys"][0]["Secret"]
    require(re.fullmatch(prefix + "[0-9a-f]{64}", secret) and config == gateway(secret))
    exercise(cid, secret)


if __name__ == "__main__":
    try:
        main()
    except Exception:
        print("FAIL isolated reactions", STAGE, file=sys.stderr)
        sys.exit(1)
