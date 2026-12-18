#!/usr/bin/python3
"""Run inside the wrapper's private Xvfb/D-Bus and credential-free environment."""
import base64
import os
import re
import secrets
import socket
import tempfile
import signal
import subprocess
import sys
import time
import threading
from pathlib import Path

LABELS = (('Agents', 'Add account'), ('Agentes', 'Adicionar conta'), ('Agentes', 'Añadir cuenta'))
BAD = {'--no-sandbox','--disable-sandbox','--disable-setuid-sandbox','--disable-seccomp-filter-sandbox',
       '--disable-namespace-sandbox','--disable-gpu-sandbox','--single-process','--in-process-gpu',
       '--disable-web-security','--no-zygote-sandbox','--remote-debugging-port','--remote-debugging-pipe',
       '--inspect','--inspect-brk'}
class UndiciSignature:
    """Retain at most one short line; publish only a fixed boolean."""
    ERROR = b"TypeError: Cannot read properties of undefined (reading 'markResourceTiming')"
    FRAME = re.compile(rb'at lib/web/fetch/index[.]js [(]node:internal/deps/undici(?:/undici)?:[0-9]+:[0-9]+[)]')

    def __init__(self):
        self.pending = bytearray()
        self.discard_line = False
        self.after_error = False
        self.matched = threading.Event()

    def feed(self, chunk):
        for byte in chunk:
            if self.matched.is_set():
                return
            if byte == 10:
                line = bytes(self.pending).strip()
                if not self.discard_line:
                    if self.after_error and self.FRAME.fullmatch(line):
                        self.matched.set()
                    self.after_error = line == self.ERROR
                else:
                    self.after_error = False
                self.pending.clear()
                self.discard_line = False
            elif not self.discard_line:
                if len(self.pending) < 1024:
                    self.pending.append(byte)
                else:
                    self.pending.clear()
                    self.discard_line = True

    def drain(self, pipe):
        with pipe:
            try:
                while True:
                    chunk = os.read(pipe.fileno(), 4096)
                    if not chunk:
                        return
                    self.feed(chunk)
            except OSError:
                return


def prohibited(args):
    return any(a.partition('=')[0] in BAD or a.startswith('--remote-debugging-') for a in args)
def record(proc):
    # After the comm field: state, ppid, pgrp, session.
    parts = (proc / 'stat').read_text().rsplit(')', 1)[1].split()
    return parts[0], int(parts[3])

def has_exited(process):
    # Observe exit without reaping: the private session leader's PID cannot
    # be reused while we still need to signal its process group.
    return os.waitid(os.P_PID, process.pid, os.WEXITED | os.WNOHANG | os.WNOWAIT) is not None

def stop_private_group(process):
    pid = process.pid
    try:
        if os.getpgid(pid) != pid or os.getsid(pid) != pid:
            raise RuntimeError('unverified process group')
        os.killpg(pid, signal.SIGTERM)
        time.sleep(.35)
        os.killpg(pid, signal.SIGKILL)
    except ProcessLookupError:
        pass
    process.wait(timeout=2)

def attest(pid):
    proc = Path('/proc')

    def status(p):
        return dict(line.split(':', 1) for line in (p / 'status').read_text().splitlines() if ':' in line)

    try:
        baseline = int(status(proc / str(pid))['Seccomp_filters'])
    except (OSError, KeyError, ValueError):
        return "main-uninspectable"
    renderers = []
    child_issue = False
    missing_seccomp = False
    main_seen = False
    for p in proc.iterdir():
        if not p.name.isdecimal():
            continue
        try:
            state, session = record(p)
        except (OSError, IndexError, ValueError):
            continue
        # start_new_session isolates the app from all other groups on the runner.
        if session != pid or state in ('Z', 'X'):
            continue
        try:
            argv = (p / 'cmdline').read_bytes()
            if not argv:
                raise ValueError("empty command line")
            args = os.fsdecode(argv).split('\0')
            if prohibited(args):
                return "forbidden-flags"
            if int(p.name) == pid:
                main_seen = True
            if '--type=renderer' in args:
                st = status(p)
                try:
                    mode, filters = int(st['Seccomp']), int(st['Seccomp_filters'])
                except (KeyError, ValueError):
                    missing_seccomp = True
                else:
                    renderers.append(mode == 2 and filters > baseline)
        except (OSError, KeyError, ValueError):
            # A disappearing descendant does not contribute evidence, but
            # an unreadable known descendant cannot yield a successful probe.
            if p.exists():
                child_issue = True
    if not main_seen:
        return "main-uninspectable"
    if child_issue:
        return "known-child-uninspectable"
    if missing_seccomp:
        return "renderer-seccomp-unavailable"
    if not renderers:
        return "renderer-not-seen"
    if not all(renderers):
        return "renderer-seccomp-insufficient"
    return "attested"

def target_visible(A, pid):
    desktop=A.get_desktop(0)
    for i in range(min(32,desktop.get_child_count())):
        app=desktop.get_child_at_index(i)
        if app is None or app.get_process_id()!=pid: continue
        for win_i in range(min(16,app.get_child_count())):
            window=app.get_child_at_index(win_i)
            seen=set(); queue=[(window,0)]; budget=512
            while queue and budget:
                obj,depth=queue.pop(); budget-=1
                if obj is None: continue
                flags=obj.get_state_set()
                role=obj.get_role()
                if flags.contains(A.StateType.SHOWING) and flags.contains(A.StateType.VISIBLE):
                    name=obj.get_name()
                    seen.add((role,name))
                if depth<24:
                    queue.extend((obj.get_child_at_index(j),depth+1) for j in range(min(64,obj.get_child_count())))
            for heading, add in LABELS:
                if (A.Role.HEADING, heading) in seen and (A.Role.PUSH_BUTTON, add) in seen:
                    return True
    return False


def observe(A, p):
    deadline = time.monotonic() + 40
    stage = 'main-uninspectable'
    pending_target_seen = False
    while time.monotonic() < deadline:
        if has_exited(p):
            return 'package-exited'
        evidence = attest(p.pid)
        if evidence == 'forbidden-flags':
            return evidence
        stage = 'target-not-observed' if evidence == 'attested' else evidence
        if target_visible(A, p.pid):
            if has_exited(p):
                return 'package-exited'
            evidence = attest(p.pid)
            if evidence == 'forbidden-flags':
                return evidence
            if evidence == 'attested':
                return 'agents-observed'
            stage = evidence
            pending_target_seen = True
        time.sleep(.25)
    # Stdout carries only fixed enums. The caller must match the entire
    # envelope; a pending observation never changes the failure exit code.
    return (stage + '\ntarget-observed-attestation-pending'
            if pending_target_seen else stage)


def main():
    if (len(sys.argv) != 2 or os.geteuid() == 0 or sys.argv[1] != '/opt/Calango/calango-desktop'
        or not all(os.getenv(k) for k in ('DISPLAY', 'XAUTHORITY', 'DBUS_SESSION_BUS_ADDRESS'))):
        return 'invalid-environment'
    import gi
    gi.require_version('Atspi', '2.0')
    from gi.repository import Atspi
    if Atspi.init() != 0:
        return 'observer-unavailable'

    def timed_out(sig, frame):
        raise TimeoutError()
    signal.signal(signal.SIGALRM, timed_out)
    signal.signal(signal.SIGTERM, timed_out)

    with tempfile.TemporaryDirectory(prefix='calango-observer-profile-') as tmp:
        profile = Path(tmp)
        env = {k: os.environ[k] for k in ('DISPLAY', 'XAUTHORITY', 'DBUS_SESSION_BUS_ADDRESS')}
        env.update(HOME=tmp, PATH='/usr/bin:/bin', LANG='C.UTF-8', LC_ALL='C.UTF-8')
        for var, subdir in (
            ('XDG_CONFIG_HOME', 'config'), ('XDG_DATA_HOME', 'data'),
            ('XDG_CACHE_HOME', 'cache'), ('XDG_RUNTIME_DIR', 'runtime'),
            ('CODEX_HOME', 'codex'), ('CALANGO_DATA_DIR', 'calango')
        ):
            directory = profile / subdir
            directory.mkdir(mode=0o700)
            env[var] = str(directory)
        env['CALANGO_VAULT_KEY'] = base64.b64encode(secrets.token_bytes(32)).decode('ascii')
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as lease:
            lease.bind(('127.0.0.1', 0))
            env['CALANGO_ADDR'] = '127.0.0.1:' + str(lease.getsockname()[1])

        signature = UndiciSignature()
        reader = None
        reader_started = False
        p = subprocess.Popen(
            [sys.argv[1], '--lang=en-US'], env=env, cwd=tmp, stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, start_new_session=True,
        )
        try:
            reader = threading.Thread(target=signature.drain, args=(p.stderr,), daemon=True)
            reader.start()
            reader_started = True
            signal.alarm(47)
            status = observe(Atspi, p)
        except TimeoutError:
            status = 'observer-timeout'
        finally:
            signal.alarm(0)
            try:
                stop_private_group(p)
            finally:
                if reader_started:
                    reader.join(timeout=.25)
                elif p.stderr is not None:
                    p.stderr.close()
        if signature.matched.is_set():
            status += '\nundici-signature-observed'
        return status

if __name__ == '__main__':
    try:
        result = main()
    except TimeoutError:
        result = 'observer-timeout'
    except Exception:
        result = 'observer-unavailable'
    print(result, flush=True)
    sys.exit(0 if result == 'agents-observed' else 78)
