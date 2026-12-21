#!/usr/bin/env python3
"""Private Calango offline diagnostic. No model action or network access during run."""
import argparse, base64, hashlib, http.client, json, os, pathlib, re, shutil, socket, subprocess, sys, tarfile, tempfile, time, uuid, zipfile
P = pathlib.Path
ZIP_SHA = 'da8698335b125f1470e38c2369ca13b75563433c723aa2e6018ec3c29a55f6a7'
CLI_SHA = '8b465d21c85547983e2b4c789f5c05075b746fcff7cd67455b65481c78c93e74'
COMMIT = '3f914100f54d5cdbc463090be6d29789764f71c4'
DEB = 'Calango-0.1.0-linux-amd64.deb'
BIN = 'codex-x86_64-unknown-linux-musl'
class DiagnosticFailure(Exception):
    pass

def check(ok, label):
    if not ok:
        raise DiagnosticFailure(label)
def sha(path):
    with open(path,'rb') as stream:
        return hashlib.file_digest(stream,'sha256').hexdigest()
def one(seq):
    seq=list(seq); check(len(seq)==1,'expected exactly one member')
    return seq[0]
def copy(src,dest):
    with src, dest.open('xb') as out:
        shutil.copyfileobj(src,out)
def prepare(a):
    meta=json.loads(a.metadata.read_text())
    run=meta['workflow_run']
    check(meta['id']==17389165203 and meta['expired'] is False
          and run['id']==50681692140 and run['repository_id']==1468176786
          and run['head_repository_id']==1468176786 and run['head_branch']=='develop'
          and run['head_sha']==COMMIT and meta.get('digest') in (None,'sha256:'+ZIP_SHA),'artifact metadata')
    check(sha(a.zip)==ZIP_SHA and sha(a.tar)==CLI_SHA,'artifact digest')
    a.out.mkdir(mode=0o700)
    out=a.out.resolve()
    with zipfile.ZipFile(a.zip) as z:
        member=one(n for n in z.namelist() if P(n).name==DEB)
        check(not P(member).is_absolute() and '..' not in P(member).parts,'zip path')
        manifest=one(n for n in z.namelist() if n==str(P(member).with_name('SHA256SUMS')))
        check(z.getinfo(manifest).file_size<65536,'checksum manifest size')
        lines=z.read(manifest).decode('ascii').splitlines()
        digest=one(line[:64] for line in lines if re.fullmatch(r'[0-9a-f]{64} [ *](?:\./)?'+re.escape(DEB),line))
        copy(z.open(member),out/DEB)
        check(sha(out/DEB)==digest,'deb digest')
    with tempfile.TemporaryDirectory() as tmp:
        subprocess.run(['dpkg-deb','--extract',str(out/DEB),tmp],check=True,timeout=60,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        pkg=P(tmp)
        daemon=pkg/'opt/Calango/resources/bin/calango'
        check(daemon.is_file() and not daemon.is_symlink() and daemon.resolve().is_relative_to(pkg),'daemon path')
        shutil.copyfile(daemon,out/'calango')
    with tarfile.open(a.tar,'r:gz') as tar:
        member=one(m for m in tar.getmembers() if m.name in (BIN,'./'+BIN) and m.isfile())
        copy(tar.extractfile(member),out/'codex-real')
    (out/'codex').write_text(WRAP)
    for n in ('calango','codex-real','codex'):
        (out/n).chmod(0o755)
    (out/'SHA256.json').write_text(json.dumps({n:sha(out/n) for n in ('calango','codex-real','codex')}))
    (out/DEB).unlink()
    out.chmod(0o755)
def run(a):
    check(a.image=='docker.io/library/python@sha256:493c6c74ffc9a9c235ac232846b1fef2820e08dcdf3ac3218b31a9ca074ff66d','official Docker Hub Python digest required')
    check(re.fullmatch(r'[A-Za-z0-9_.-]{1,80}',a.model),'model')
    parts=['docker','run','--rm','--pull','never','--network','none','--platform','linux/amd64','--cap-drop','ALL',
           '--security-opt','no-new-privileges','--user','65532:65532','--read-only','--tmpfs','/tmp:rw,nosuid,nodev,mode=1777',
           '--pids-limit','128','--mount',f'type=bind,src={a.out.resolve()},dst=/fixtures,readonly',
           '--mount',f'type=bind,src={P(__file__).resolve()},dst=/diag.py,readonly',
           '--entrypoint','/usr/local/bin/python3',a.image,'/diag.py','inside',a.model]
    subprocess.run(parts,check=True,timeout=100)
WRAP = """#!/usr/local/bin/python3
import os, pathlib, subprocess, sys
home = pathlib.Path(os.environ.get('HOME','/nonexistent')).resolve()
root = home.parent
if home.name != 'home' or root.parent != pathlib.Path('/tmp') or not root.name.startswith('calango-diag-'):
    sys.exit(94)
if sys.argv[1:] != ['login','status']:
    (root/'unexpected').touch()
    sys.exit(91)
account_home = pathlib.Path(os.environ.get('CODEX_HOME','/nonexistent')).resolve()
if not account_home.is_relative_to(root):
    (root/'unexpected').touch()
    sys.exit(93)
env = {'HOME':str(root/'home'),'XDG_CONFIG_HOME':str(root/'config'),
       'XDG_DATA_HOME':str(root/'state'),'XDG_CACHE_HOME':str(root/'cache'),
       'PATH':'/usr/bin:/bin','CODEX_HOME':str(account_home)}
out=subprocess.run(['/fixtures/codex-real','login','status'],env=env,capture_output=True,timeout=8)
if out.returncode==1 and b'not logged in' in (out.stdout+out.stderr).lower():
    (root/'official-disconnected').touch()
else:
    (root/'unexpected').touch()
sys.stdout.buffer.write(out.stdout)
sys.stderr.buffer.write(out.stderr)
sys.exit(out.returncode if 0<=out.returncode<=125 else 92)
"""
def inside(a):
    check(os.getuid()!=0 and [name for _,name in socket.if_nameindex()]==['lo'],'loopback-only non-root')
    st=dict(l.split(':',1) for l in P('/proc/self/status').read_text().splitlines() if ':' in l)
    check(int(st['CapEff'],16)==0 and st['NoNewPrivs'].strip()=='1','container security')
    libc = os.confstr('CS_GNU_LIBC_VERSION')
    check(libc.startswith('glibc ') and tuple(map(int,libc.split()[1].split('.'))) >= (2,39),'glibc >= 2.39 required')
    manifest=json.loads(P('/fixtures/SHA256.json').read_text())
    check(set(manifest)=={'calango','codex-real','codex'},'prepared manifest')
    for n,digest in manifest.items():
        check(n in ('calango','codex-real','codex') and sha(P('/fixtures')/n)==digest,'prepared file digest')
    check(P('/fixtures/codex').read_bytes()==WRAP.encode() and os.access('/usr/local/bin/python3',os.X_OK),'CLI guard or interpreter mismatch')
    codex=subprocess.run(['/fixtures/codex-real','--version'],capture_output=True,env={'HOME':'/tmp','PATH':'/usr/bin:/bin'},timeout=8)
    check(codex.returncode==0,'CLI version command exit')
    check(codex.stdout.strip()==b'codex-cli 0.179.0','CLI version output mismatch')
    with tempfile.TemporaryDirectory(prefix='calango-diag-',dir='/tmp') as tmp:
        root=P(tmp)
        for n in ('home','config','state','cache','cli-home','daemon-data'):
            (root/n).mkdir(mode=0o700)
        probe=root/'mount-mode-probe'; probe.touch(); probe.chmod(0o700)
        print('Temporary mount: execute-access allowed' if os.access(probe,os.X_OK,effective_ids=True) else 'Temporary mount: execute-access denied')
        check(shutil.which('codex',path='/fixtures')=='/fixtures/codex','read-only CLI guard is not executable')
        with socket.socket() as sock:
            sock.bind(('127.0.0.1',0)); port=sock.getsockname()[1]
        env={'HOME':str(root/'home'),'XDG_CONFIG_HOME':str(root/'config'),'XDG_DATA_HOME':str(root/'state'),
             'XDG_CACHE_HOME':str(root/'cache'),'CODEX_HOME':str(root/'cli-home'),
             'PATH':'/fixtures:/usr/bin:/bin',
             'CALANGO_ADDR':f'127.0.0.1:{port}','CALANGO_DATA_DIR':str(root/'daemon-data'),
             'CALANGO_VAULT_KEY':base64.b64encode(os.urandom(32)).decode('ascii')}
        daemon='/fixtures/calango'
        t=subprocess.run([daemon,'print-token'],env=env,capture_output=True,check=True,timeout=12).stdout.strip().decode('ascii')
        check(t.isprintable() and 16<=len(t)<=512,'ephemeral token')
        def request(method,path,expected,body=None,key=None,auth=True):
            conn=http.client.HTTPConnection('127.0.0.1',port,timeout=2)
            try:
                h={'Authorization':'Bearer '+t} if auth else {}
                if body is not None: h['Content-Type']='application/json'
                if key: h['Idempotency-Key']=key
                conn.request(method,path,body=None if body is None else json.dumps(body),headers=h)
                resp=conn.getresponse(); raw=resp.read(1048577)
                check(resp.status==expected and len(raw)<=1048576,'local API response status or size')
                return json.loads(raw) if path.startswith('/v1/') and raw else None
            finally:
                conn.close()
        with subprocess.Popen([daemon],env=env,stdin=subprocess.DEVNULL,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL) as proc:
            try:
                for _ in range(60):
                    check(proc.poll() is None,'daemon startup')
                    try:
                        request('GET','/healthz',200,auth=False); break
                    except OSError: time.sleep(.1)
                else: raise DiagnosticFailure('daemon health deadline')
                account=request('POST','/v1/provider-accounts',201,{'kind':'codex','label':'diagnostic'})['id']
                agent=request('POST','/v1/agents',201,{'name':'Diagnostic','token_limit_month':10000,'providers':[{'account_id':account,'model':a.model}]})['id']
                conv=request('POST','/v1/conversations',201,{'agent_id':agent,'title':'Offline diagnostic'})['id']
                msgs=f'/v1/conversations/{conv}/messages'
                runid=request('POST',msgs,201,{'body':'Offline diagnostic'},uuid.uuid4().hex)['run']['id']
                for _ in range(200):
                    data=request('GET',f'/v1/runs/{runid}',200)
                    if data['status'] not in ('queued','running'): break
                    time.sleep(.1)
                check(data['status']=='failed','run terminal state mismatch')
                code = data.get('error_code')
                check(code != 'budget_exceeded','synthetic budget rejected before dispatch')
                check(code != 'harness_not_installed','daemon did not find the Codex CLI')
                check(code != 'model_not_supported','fixture model rejected before disconnect check')
                check(code == 'harness_signed_out','run disconnect code mismatch')
                check(not any(x['author_kind']=='agent' for x in request('GET',msgs,200)),'unexpected agent message')
                check((root/'official-disconnected').is_file() and not (root/'unexpected').exists(),'CLI invocation guard')
                print('CHECKPOINT: packaged daemon confirmed official Codex signed out; no model execution or agent output.',flush=True)
                check(data['tokens_in']==0 and data['tokens_out']==0,'run accounting nonzero despite no model execution')
            finally:
                proc.terminate()
                try: proc.wait(timeout=6)
                except subprocess.TimeoutExpired:
                    proc.kill(); proc.wait(timeout=2)
                    raise DiagnosticFailure('daemon teardown')
    print('PASS: packaged daemon classified official Codex CLI signed out, without model execution.')
def main():
    p=argparse.ArgumentParser()
    sub=p.add_subparsers(dest='cmd',required=True)
    x=sub.add_parser('prepare')
    for k in ('metadata','zip','tar','out'): x.add_argument(k,type=P)
    x=sub.add_parser('run'); x.add_argument('out',type=P); x.add_argument('image'); x.add_argument('model')
    x=sub.add_parser('inside'); x.add_argument('model')
    a=p.parse_args()
    try:
        {'prepare':prepare,'run':run,'inside':inside}[a.cmd](a)
    except DiagnosticFailure as e:
        print('FAIL: '+str(e),file=sys.stderr)
        return 1
    except Exception as e:
        print('FAIL: diagnostic precondition or assertion ('+type(e).__name__+')',file=sys.stderr)
        return 1
    return 0
if __name__=='__main__':
    sys.exit(main())
