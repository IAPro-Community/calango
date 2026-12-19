#!/usr/bin/env python3
"""Private CI helper; logs fixed result labels only."""
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import subprocess
import sys
import time
import zipfile

ZIP_SHA = "30df608f178a12e8c464b212a69e7be433e96086e070396b9970315554a7ce2d"
DEB_SHA = "83b4da4dc406103e3544600ec33b20d0e9d54ae8619b6138fd1ebaabfac0e2df"
RELEASE = "apps/desktop/release/"
DEB_NAME = "Calango-0.1.0-linux-amd64.deb"


def digest(path):
    with path.open("rb") as source:
        return hashlib.file_digest(source, "sha256").hexdigest()


def require(condition):
    if not condition:
        raise RuntimeError("smoke assertion")


def extract(archive, root):
    require(digest(archive) == ZIP_SHA)
    with zipfile.ZipFile(archive) as zipped:
        names = zipped.namelist()
        deb = RELEASE + DEB_NAME
        sums = RELEASE + "SHA256SUMS"
        require(names.count(deb) == 1 and names.count(sums) == 1)
        require(zipped.getinfo(sums).file_size < 4096)
        expected = [
            m.group(1)
            for line in zipped.read(sums).decode("ascii").splitlines()
            if (m := re.fullmatch(r"([0-9a-f]{64}) [ *]" + re.escape(DEB_NAME), line))
        ]
        require(expected == [DEB_SHA])
        package = root / "candidate.deb"
        require(zipped.getinfo(deb).file_size == 109_299_952)
        with zipped.open(deb) as source, package.open("xb") as target:
            shutil.copyfileobj(source, target)
        require(digest(package) == DEB_SHA)
    subprocess.run(
        ["dpkg-deb", "--extract", package, root / "pkg"],
        check=True, timeout=30, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    daemon = root / "pkg/opt/Calango/resources/bin/calango"
    require(daemon.is_file() and not daemon.is_symlink() and os.access(daemon, os.X_OK)
            and daemon.resolve().is_relative_to((root / "pkg").resolve()))


def restart(binary, root):
    # Only the caller's empty, private environment may reach the daemon.
    require(not any(k.startswith("CALANGO_VAULT_KEY") for k in os.environ))
    data = root / "daemon-data"
    data.mkdir(mode=0o700)
    with socket.socket(socket.AF_INET) as lease:
        lease.bind(("127.0.0.1", 0))
        port = lease.getsockname()[1]
    env = dict(os.environ, CALANGO_ADDR=f"127.0.0.1:{port}", CALANGO_DATA_DIR=str(data))
    marker = "ci-keyring-restart-marker"
    value = secrets.token_hex(32)

    def read_token():
        result = subprocess.run(
            [binary, "print-token"], env=env, check=True, timeout=12,
            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
        ).stdout.strip().decode("ascii")
        require(16 <= len(result) <= 512 and result.isascii() and result.isprintable())
        return result

    def request(method, path, token=None, body=None):
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=1)
        try:
            headers = {"Authorization": "Bearer " + token} if token else {}
            if body is not None:
                headers["Content-Type"] = "application/json"
            conn.request(method, path, json.dumps(body) if body is not None else None, headers)
            response = conn.getresponse()
            payload = response.read(32769)
            require(len(payload) <= 32768 and value.encode() not in payload
                    and (token is None or token.encode() not in payload))
            return response.status, payload
        finally:
            conn.close()

    def start():
        return subprocess.Popen(
            [binary], env=env, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )

    def await_ready(proc):
        until = time.monotonic() + 10
        while time.monotonic() < until:
            require(proc.poll() is None)
            try:
                if request("GET", "/healthz")[0] == 200:
                    return
            except (OSError, http.client.HTTPException):
                pass
            time.sleep(0.1)
        raise RuntimeError("startup")

    def stop(proc):
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait(timeout=2)
                raise RuntimeError("forced daemon teardown")

    token = read_token()
    first = start()
    try:
        await_ready(first)
        require(request("GET", "/v1/vault")[0] == 401)
        status, data_before = request("PUT", "/v1/vault/" + marker, token, {"value": value})
        require(status == 200)
        row = json.loads(data_before)
        require(row["name"] == marker and set(row) == {"name", "created_at", "updated_at"})
    finally:
        stop(first)
    # A second invocation must decrypt the existing token, not mint a new one.
    require(secrets.compare_digest(token, read_token()))
    second = start()
    try:
        await_ready(second)
        require(request("GET", "/v1/vault")[0] == 401)
        status, data_after = request("GET", "/v1/vault", token)
        require(status == 200 and [r for r in json.loads(data_after) if r.get("name") == marker] == [row])
    finally:
        stop(second)


def main():
    if len(sys.argv) != 4 or sys.argv[1] not in {"extract", "restart"}:
        return 2
    stage = sys.argv[1]
    try:
        if stage == "extract":
            extract(Path(sys.argv[2]), Path(sys.argv[3]))
        else:
            restart(Path(sys.argv[2]), Path(sys.argv[3]))
    except Exception:
        print("FAIL: packaged keyring smoke (" + stage + ").", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
