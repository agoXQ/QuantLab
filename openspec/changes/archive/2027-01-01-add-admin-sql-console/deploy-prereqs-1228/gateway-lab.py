#!/usr/bin/env python3
"""Offline Linux permission rehearsal for the gateway. Run with python3 -B."""
import hashlib
import os
from pathlib import Path
import socket
import stat
import struct
import subprocess
import sys
import traceback

IMAGE = "python:3.12-alpine"
LAB = Path("/lab")


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def host():
    source = Path(__file__).read_bytes()
    host = os.getenv("DOCKER_HOST", "")
    context_host = subprocess.check_output([
        "docker", "context", "inspect", "--format", '{{(index .Endpoints "docker").Host}}',
    ], text=True).strip()
    require(context_host.startswith("unix://") and (not host or host.startswith("unix://")),
            "local Docker Unix socket required")
    image = subprocess.check_output([
        "docker", "image", "inspect", "--format", "{{.Id}}", IMAGE,
    ], text=True).strip()
    require(image.startswith("sha256:") and len(image) == 71, "cached Alpine image required")
    cmd = [
        "docker", "run", "--pull=never", "--network", "none", "--rm", "--read-only",
        "--tmpfs", "/lab:rw,nosuid,nodev,noexec,size=1m,mode=0755",
        "--security-opt", "no-new-privileges", "--pids-limit", "16", "--memory", "64m",
        "--cap-drop", "ALL", "--cap-add", "CHOWN", "--cap-add", "SETUID",
        "--cap-add", "SETGID", "--cap-add", "DAC_OVERRIDE",
        "-i", image, "python", "-I", "-B", "-",
    ]
    print("复演命令（规格主仓根目录）", flush=True)
    print("python3 -B openspec/changes/add-admin-sql-console/deploy-prereqs-1228/gateway-lab.py", flush=True)
    print("脚本 SHA256", hashlib.sha256(source).hexdigest(), flush=True)
    print("本机缓存", IMAGE, flush=True)
    print(" ".join(cmd), flush=True)
    subprocess.run(cmd, input=source, timeout=45, check=True)


def guest():
    # Only the Docker stdin entry reaches this function. Refuse a non-tmpfs path.
    require(sys.platform == "linux" and Path("/etc/alpine-release").exists()
            and any(row.split()[1:3] == ["/lab", "tmpfs"]
                    for row in Path("/proc/mounts").read_text().splitlines()), "missing Alpine lab")
    require(os.getuid() == 0 and not list(LAB.iterdir()), "fresh fixture required")
    os.umask(0o077)
    listeners = []

    def create(path, owner, group, mode, directory=False):
        if directory:
            path.mkdir()
        else:
            path.write_text("SYNTHETIC ONLY\n")
        path.chmod(mode)
        os.chown(path, owner, group)
        return path

    def as_user(uid, gid, groups, action):
        pid = os.fork()
        if not pid:
            try:
                for server in listeners:
                    server.close()
                os.setgroups(groups)
                os.setgid(gid)
                os.setuid(uid)
                effective = next(l for l in Path("/proc/self/status").read_text().splitlines()
                                 if l.startswith("CapEff:"))
                require(os.geteuid() == uid and os.getegid() == gid
                        and sorted(os.getgroups()) == sorted(groups)
                        and int(effective.split()[1], 16) == 0, "unexpected privileges")
                action()
            except BaseException:
                traceback.print_exc()
                os._exit(1)
            os._exit(0)
        require(os.waitpid(pid, 0)[1] == 0, f"failed uid={uid} gid={gid} groups={groups}")
        return pid

    def endpoint(name, uid, gid):
        directory = create(LAB / name, uid, gid, 0o750, True)
        sock = directory / ("query.sock" if name == "ops" else "console.sock")
        server = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)

        def bind():
            server.bind(str(sock))
            sock.chmod(0o660)
            server.listen(4)

        as_user(uid, gid, [], bind)
        st = sock.stat()
        require(stat.S_ISSOCK(st.st_mode) and stat.S_IMODE(st.st_mode) == 0o660
                and (st.st_uid, st.st_gid) == (uid, gid), "incorrect socket metadata")
        server.settimeout(2)
        listeners.append(server)
        return sock

    legacy = create(LAB / "original-config", 998, 998, 0o700, True)
    mcp = create(LAB / "original-mcp", 0, 998, 0o750, True)
    private = create(LAB / "gateway-only", 0, 10001, 0o750, True)
    secrets = create(LAB / "sql-secrets", 10003, 10010, 0o700, True)
    env = create(LAB / "manager.env", 0, 0, 0o600)
    old = [create(legacy / f, 998, 998, 0o600) for f in ("gateway.yaml", "user.yaml")]
    old += [create(mcp / f, 0, 998, 0o640)
            for f in ("gateway.key", "gateway.crt", "control-ca.crt", "mcp.key")]
    needed = [create(private / f, 0, 10001, 0o640)
              for f in ("gateway.yaml", "gateway.key", "gateway.crt", "control-ca.crt")]
    isolated = [create(secrets / f, 10003, 10010, 0o600) for f in ("ctl", "hmac", "ca.pem")]
    sockets = [endpoint("ops", 10002, 48192), endpoint("sql", 10003, 10010)]

    def check_case(name, uid, gid, groups, readable, channels):
        def check():
            def expect(allowed, path, op):
                try:
                    op()
                except PermissionError:
                    require(not allowed, f"unexpected permission denial {path}")
                else:
                    require(allowed, f"unexpected access {path}")

            for f in old + needed + isolated + [env]:
                expect(f in readable, f, f.read_bytes)
                if f in needed:
                    expect(False, f, lambda: os.close(os.open(f, os.O_WRONLY)))
            for directory in (legacy, mcp, private, secrets):
                expect(any(f.parent == directory for f in readable), directory,
                       lambda: os.chdir(directory))
            expect(False, private, lambda: (private / "unexpected").touch())
            for path, allowed in zip(sockets, channels):
                expect(allowed, path.parent, lambda: os.chdir(path.parent))
                with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as c:
                    c.settimeout(2)
                    expect(allowed, path, lambda: c.connect(str(path)))

        pid = as_user(uid, gid, groups, check)
        for server, allowed in zip(listeners, channels):
            if allowed:
                client, _ = server.accept()
                with client:
                    peer = struct.unpack("3i", client.getsockopt(socket.SOL_SOCKET, socket.SO_PEERCRED, 12))
                    require(peer == (pid, uid, gid), "wrong Linux peer identity")
        # Mirror peer_linux.go's UID condition only. No server binary is running.
        peer_ok = channels[1] and uid == 10001
        print(f"PASS {name} uid={uid} gid={gid} supplementary={groups} "
              f"legacy={old[0] in readable} gatewayCopies={needed[0] in readable} "
              f"sqlSecrets={isolated[0] in readable} opsConnect={channels[0]} "
              f"sqlConnect={channels[1]} sqlPeerMatch={peer_ok}", flush=True)

    print("Alpine", Path("/etc/alpine-release").read_text().strip(), os.uname().machine)
    print("仅合成文件。原配置 998:998 0700/0600，原 MCP 0:998 0750/0640。")
    print("网关副本 0:10001 0750/0640，秘密 10003:10010 0700/0600，管理器环境 0:0 0600。")
    print("ops 10002:48192、SQL 10003:10010，目录 0750，真实 Unix 套接字 0660。", flush=True)
    check_case("gateway", 10001, 10001, [48192, 10010], needed, (True, True))
    check_case("without-ops", 10001, 10001, [10010], needed, (False, True))
    check_case("without-sql", 10001, 10001, [48192], needed, (True, False))
    check_case("legacy-even-with-ops", 998, 998, [48192], old, (True, False))
    check_case("executor", 10003, 10010, [], isolated, (False, True))
    check_case("wrong-uid-in-sql-group", 10004, 10004, [10010], [], (False, True))
    for s in listeners:
        s.close()
    print("六组通过。逐文件尝试打开、检查目录穿越与套接字连接，拒绝项要求实际权限错误。")
    print("所有测试身份均不能写网关副本、在副本目录创建文件或直接读取管理器环境。")
    print("模板 gateway.conf 仅列 SQL 附加组并重置 EnvironmentFile。")
    print("拟为专用网关补 ops 组并保留原业务环境。改用受限配置副本时，需另配")
    print("ExecStart 的 -f 和 MCP_CONTROL_* 路径，或以服务专属只读映射保留原路径。")
    print("旧共享账号仍可读取原配置与原 MCP 材料。若旧密钥仍有效，新副本不消除旧访问权。")
    print("真实轮换、原件权限收口、systemd 装载、容器 UID 映射、证书内容及服务切换均未验证。")
    print("只核对 Linux SO_PEERCRED 及 UID 条件，未启动网关、执行器或数据库。")


if __name__ == "__main__":
    if sys.argv[0] == "-":
        guest()
    else:
        host()
