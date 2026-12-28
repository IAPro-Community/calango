// O roteiro do beta (#285) só pode sugerir a instalação de um pacote conferido: conteúdo exato,
// checksums e origem na CI. Usa pacotes sintéticos e um gh falso; nada é instalado.
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('./gate-beta-linux.sh', import.meta.url));
const has = (command) => spawnSync('sh', ['-c', `command -v ${command}`]).status === 0;
const skip = process.platform !== 'linux' || !['zip', 'unzip', 'dpkg-deb', 'python3'].every(has);
const sha256 = (data) => createHash('sha256').update(data).digest('hex');
const COMMIT = 'a'.repeat(40);
const DEB = 'Calango-0.1.0-linux-amd64.deb';
const ENTRY_APP = `${'1'.repeat(32)}  opt/Calango/calango-desktop\n`;
const ENTRY_DAEMON = `${'3'.repeat(32)}  opt/Calango/resources/bin/calango\n`;
const BUILD = ENTRY_APP + ENTRY_DAEMON;
const REORDERED = ENTRY_DAEMON + ENTRY_APP;
const OTHER_BUILD = `${'2'.repeat(32)}  opt/Calango/calango-desktop\n${ENTRY_DAEMON}`;
const CURRENT = { status: 'install ok installed 0.1.0', manifest: BUILD };
const PREVIOUS = { status: 'install ok installed 0.1.0', manifest: OTHER_BUILD };
const APPIMAGE = 'Calango-0.1.0-linux-x86_64.AppImage';

// run monta o artefato, deixa change alterar os arquivos e devolve a saída do roteiro.
function run(
  t,
  {
    change = () => {},
    archiveChange = () => {},
    manifest,
    github = {},
    noGitHub = false,
    noDirectories = false,
    input = '',
    before,
    after = before,
    hasData = true,
    candidateManifest = BUILD,
  } = {},
) {
  const base = mkdtempSync(path.join(tmpdir(), 'gate-beta-'));
  t.after(() => rmSync(base, { recursive: true, force: true }));
  const release = path.join(base, 'zip', 'apps', 'desktop', 'release');
  mkdirSync(release, { recursive: true });
  mkdirSync(path.join(base, 'pkg', 'DEBIAN'), { recursive: true });
  writeFileSync(
    path.join(base, 'pkg', 'DEBIAN', 'control'),
    'Package: calango-desktop\nVersion: 0.1.0\nArchitecture: amd64\nMaintainer: teste <teste@example.com>\nDescription: teste\n',
  );
  writeFileSync(path.join(base, 'pkg', 'DEBIAN', 'md5sums'), candidateManifest);
  execFileSync('dpkg-deb', ['--build', path.join(base, 'pkg'), path.join(release, DEB)], { stdio: 'ignore' });
  writeFileSync(path.join(release, APPIMAGE), 'appimage sintético');
  writeFileSync(path.join(release, 'ORIGEM.txt'), `commit ${COMMIT}\nrun 42\n`);
  const names = manifest ?? [DEB, APPIMAGE, 'ORIGEM.txt'];
  writeFileSync(
    path.join(release, 'SHA256SUMS'),
    names.map((name) => `${sha256(readFileSync(path.join(release, name)))}  ${name}\n`).join(''),
  );
  const dev = path.join(base, 'zip', 'DEV');
  mkdirSync(dev);
  writeFileSync(path.join(dev, 'PACOTE_DESKTOP_LINUX_MACOS.md'), 'documentação sintética');
  change(release);
  const zip = path.join(base, 'artefato.zip');
  execFileSync('zip', ['-qr', ...(noDirectories ? ['-D'] : []), zip, '.'], { cwd: path.join(base, 'zip') });
  archiveChange(zip);

  const bin = path.join(base, 'bin');
  mkdirSync(bin);
  const answer = {
    run: `${COMMIT} develop push .github/workflows/ci.yml success`,
    digest: `sha256:${sha256(readFileSync(zip))}`,
    ...github,
  };
  const events = path.join(base, 'events');
  writeFileSync(events, '');
  const ghRun = noGitHub || answer.run === null ? 'exit 1' : `echo '${answer.run}'`;
  const ghDigest = noGitHub || answer.digest === null ? 'exit 1' : `echo '${answer.digest}'`;
  writeFileSync(
    path.join(bin, 'gh'),
    `#!/bin/sh\ncase "$2" in */artifacts) echo gh-digest >> "$EVENTS"; ${ghDigest} ;; *) echo gh-run >> "$EVENTS"; ${ghRun} ;; esac\n`,
  );
  const states = path.join(base, 'states');
  mkdirSync(states);
  for (const [phase, state] of [
    ['before', before],
    ['after', after],
  ]) {
    const phaseDir = path.join(states, phase);
    mkdirSync(phaseDir);
    writeFileSync(path.join(phaseDir, 'status'), state?.status ?? '');
    writeFileSync(path.join(phaseDir, 'status-code'), String(state?.statusCode ?? (state ? 0 : 1)));
    writeFileSync(path.join(phaseDir, 'manifest'), state?.manifest ?? '');
    writeFileSync(path.join(phaseDir, 'manifest-code'), String(state?.manifestCode ?? (state?.manifest ? 0 : 1)));
    writeFileSync(path.join(phaseDir, 'verify-out'), state?.verifyOut ?? '');
    writeFileSync(path.join(phaseDir, 'verify-err'), state?.verifyErr ?? '');
    writeFileSync(path.join(phaseDir, 'verify-code'), String(state?.verifyCode ?? (state ? 0 : 1)));
  }
  // A primeira consulta -W registra o estado anterior; a próxima simula o
  // estado de depois da pausa para instalação, sem executar apt/dpkg de verdade.
  writeFileSync(
    path.join(bin, 'dpkg-query'),
    `#!/bin/sh
case "$1" in
  -W)
    if [ -f "$STATES/phase" ]; then phase=after; else phase=before; fi
    printf '%s' "$phase" > "$STATES/phase"
    echo "status-$phase" >> "$EVENTS"
    cat "$STATES/$phase/status"
    exit "$(cat "$STATES/$phase/status-code")"
    ;;
  --control-show)
    phase="$(cat "$STATES/phase")"
    echo "manifest-$phase" >> "$EVENTS"
    cat "$STATES/$phase/manifest"
    exit "$(cat "$STATES/$phase/manifest-code")"
    ;;
  *) exit 99 ;;
esac
`,
  );
  writeFileSync(
    path.join(bin, 'dpkg'),
    `#!/bin/sh
[ "$#" = 2 ] && [ "$1" = --verify ] && [ "$2" = calango-desktop ] || exit 99
phase="$(cat "$STATES/phase")"
echo "verify-$phase" >> "$EVENTS"
cat "$STATES/$phase/verify-out"
cat "$STATES/$phase/verify-err" >&2
exit "$(cat "$STATES/$phase/verify-code")"
`,
  );
  if (hasData) {
    mkdirSync(path.join(base, 'calango'), { recursive: true });
    writeFileSync(path.join(base, 'calango', 'calango.db'), '');
  }
  writeFileSync(path.join(bin, 'unzip'), '#!/bin/sh\necho unzip >> "$EVENTS"\nexec "$REAL_UNZIP" "$@"\n');
  // No fixture requests a living daemon or reads the actual package state.
  writeFileSync(path.join(bin, 'curl'), '#!/bin/sh\nexit 1\n');
  for (const command of ['gh', 'unzip', 'curl', 'dpkg-query', 'dpkg']) {
    chmodSync(path.join(bin, command), 0o755);
  }
  const report = path.join(base, 'relatorio.md');
  const result = spawnSync('bash', [script, zip, report], {
    input,
    encoding: 'utf8',
    env: {
      PATH: `${bin}:${process.env.PATH}`,
      HOME: base,
      XDG_CONFIG_HOME: base,
      TMPDIR: base,
      EVENTS: events,
      STATES: states,
      REAL_UNZIP: execFileSync('sh', ['-c', 'command -v unzip'], { encoding: 'utf8' }).trim(),
    },
  });
  return {
    status: result.status,
    output: result.stdout + result.stderr,
    report: readFileSync(report, 'utf8'),
    events: readFileSync(events, 'utf8').trim().split('\n').filter(Boolean),
  };
}

function refused(outcome, reason) {
  assert.equal(outcome.status, 1);
  assert.match(outcome.output, reason);
  assert.match(outcome.output, /Não instale este pacote/);
  assert.doesNotMatch(outcome.output, /apt install/);
  assert.match(outcome.report, /Interrompido antes da instalação/);
}

test('pacote conferido segue, e o que ninguém demonstrou fica pendente', { skip }, (t) => {
  const outcome = run(t);
  assert.match(outcome.output, /sudo apt install ".*Calango-0\.1\.0-linux-amd64\.deb"/);
  assert.match(outcome.report, /\| Origem do artefato \| PASSOU \| digest e commit conferidos no GitHub \|/);
  assert.doesNotMatch(outcome.report, /\| Pop!_OS real \|/);
  assert.match(outcome.report, /\| Bandeja \| PENDENTE \|/);
  assert.equal(outcome.status, 1);
  assert.deepEqual(outcome.events.slice(0, 3), ['gh-run', 'gh-digest', 'unzip']);
  assert.deepEqual(run(t, { noDirectories: true }).events.slice(0, 3), ['gh-run', 'gh-digest', 'unzip']);
});

test('conteúdo adulterado, faltando ou a mais interrompe antes da instalação', { skip }, (t) => {
  const contents = /não tem exatamente/;
  const rewrite = (name) => (dir) => writeFileSync(path.join(dir, name), 'outro');
  refused(run(t, { change: rewrite(APPIMAGE) }), /checksum divergente/);
  refused(run(t, { change: rewrite(DEB) }), /checksum divergente/);
  refused(run(t, { change: rewrite('ORIGEM.txt') }), contents);
  refused(run(t, { manifest: [APPIMAGE, 'ORIGEM.txt'] }), contents);
  refused(run(t, { manifest: [DEB, APPIMAGE] }), contents);
  refused(run(t, { change: (dir) => rmSync(path.join(dir, 'ORIGEM.txt')) }), contents);
  refused(run(t, { change: rewrite('Calango-0.0.9-linux-amd64.deb') }), contents);
  refused(run(t, { change: rewrite('extra.sh') }), contents);
});

test('índice e metadado inválidos jamais chegam à extração integral', { skip }, (t) => {
  const contents = /não tem exatamente/;
  const cases = [
    { change: (dir) => writeFileSync(path.join(dir, 'ORIGEM.txt'), 'x'.repeat(1025)) },
    { change: (dir) => writeFileSync(path.join(dir, '..', '..', '..', 'extra.txt'), 'extra sintético') },
    {
      change: (dir) => rmSync(path.join(dir, '..', '..', '..', 'DEV', 'PACOTE_DESKTOP_LINUX_MACOS.md')),
    },
    {
      noDirectories: true,
      archiveChange: (zip) =>
        execFileSync(
          'python3',
          [
            '-c',
            'import sys, zipfile; z = zipfile.ZipFile(sys.argv[1], "a"); z.writestr("apps/desktop/release/ORIGEM.txt", "duplicate"); z.close()',
            zip,
          ],
          { stdio: 'ignore' },
        ),
    },
  ];
  for (const fixture of cases) {
    const outcome = run(t, fixture);
    refused(outcome, contents);
    assert.deepEqual(outcome.events, []);
  }
});

test('origem divergente ou não confirmada interrompe antes de extrair ou instalar', { skip }, (t) => {
  const mismatch = run(t, { github: { digest: `sha256:${'0'.repeat(64)}` } });
  refused(mismatch, /não é o que a execução 42 publicou/);
  assert.deepEqual(mismatch.events, ['gh-run', 'gh-digest']);
  for (const answer of [
    `${'b'.repeat(40)} develop push .github/workflows/ci.yml success`,
    `${COMMIT} outra push .github/workflows/ci.yml success`,
    `${COMMIT} develop pull_request .github/workflows/ci.yml success`,
    `${COMMIT} develop push .github/workflows/ci.yml failure`,
  ]) {
    const outcome = run(t, { github: { run: answer, digest: null }, input: 's\n' });
    refused(outcome, /não é uma CI verde da develop/);
    assert.deepEqual(outcome.events, ['gh-run']);
  }
  for (const input of ['', 'n\n']) {
    const outcome = run(t, { noGitHub: true, input });
    refused(outcome, /origem não confirmada/);
    assert.deepEqual(outcome.events, ['gh-run', 'gh-digest']);
  }
  const partial = run(t, { github: { run: null, digest: `sha256:${'0'.repeat(64)}` }, input: 's\n' });
  refused(partial, /não é o que a execução 42 publicou/);
  assert.deepEqual(partial.events, ['gh-run', 'gh-digest']);
  const manual = run(t, { noGitHub: true, input: 's\n' });
  assert.match(manual.report, /verificação declarada pela pessoa na página da execução \(não automática\)/);
  assert.deepEqual(manual.events.slice(0, 3), ['gh-run', 'gh-digest', 'unzip']);
});

test('candidato sem manifesto MD5 não sugere instalação', { skip }, (t) => {
  const outcome = run(t, { candidateManifest: '' });
  refused(outcome, /md5sums/);
  assert.deepEqual(outcome.events, ['gh-run', 'gh-digest', 'unzip']);
});

const metadataPassed = /\| Estado, versão e manifesto do pacote instalado \| PASSOU \|/;
const metadataFailed = /\| Estado, versão e manifesto do pacote instalado \| FALHOU \|/;
const filesPassed = /\| Arquivos com MD5 registrado \(dpkg --verify\) \| PASSOU \|/;
const filesPending = /\| Arquivos com MD5 registrado \(dpkg --verify\) \| PENDENTE \|/;
const filesFailed = /\| Arquivos com MD5 registrado \(dpkg --verify\) \| FALHOU \|/;
const upgradePassed = /\| Atualizar por cima sem perder dados \| PASSOU \|/;
const upgradePending = /\| Atualizar por cima sem perder dados \| PENDENTE \|/;
const approvalInput = '\ns\n';

test('build anterior instalada com dados e manifesto distinto seguida do candidato verificado', { skip }, (t) => {
  const outcome = run(t, { before: PREVIOUS, after: CURRENT, input: approvalInput });
  assert.match(outcome.report, metadataPassed);
  assert.match(outcome.report, filesPassed);
  assert.match(outcome.report, upgradePassed);
  assert.deepEqual(outcome.events, [
    'gh-run',
    'gh-digest',
    'unzip',
    'status-before',
    'manifest-before',
    'verify-before',
    'status-after',
    'manifest-after',
    'verify-after',
  ]);
});

test('estado anterior residual, ausente ou não demonstrado não habilita atualização', { skip }, (t) => {
  const beforeCases = [
    undefined,
    { ...PREVIOUS, status: 'deinstall ok config-files 0.1.0' },
    { ...PREVIOUS, statusCode: 1 },
    { ...PREVIOUS, manifest: '' },
    { ...PREVIOUS, manifestCode: 1 },
    { ...PREVIOUS, verifyCode: 1 },
    { ...PREVIOUS, verifyOut: 'missing /opt/Calango/calango-desktop\n' },
    CURRENT,
    { ...CURRENT, status: 'install ok installed 0.0.9' },
  ];
  for (const before of beforeCases) {
    const outcome = run(t, { before, after: CURRENT, input: approvalInput });
    assert.match(outcome.report, metadataPassed);
    assert.match(outcome.report, filesPassed);
    assert.match(outcome.report, upgradePending);
    assert.doesNotMatch(outcome.report, upgradePassed);
  }
  const withoutData = run(t, { before: PREVIOUS, after: CURRENT, hasData: false, input: approvalInput });
  assert.match(withoutData.report, upgradePending);
  assert.doesNotMatch(withoutData.report, upgradePassed);
});

test('ordenação de registros não torna outra build e não invalida o candidato', { skip }, (t) => {
  const reordered = { ...CURRENT, manifest: REORDERED };
  const same = run(t, { before: reordered, after: CURRENT, input: approvalInput });
  assert.match(same.report, upgradePending);
  assert.doesNotMatch(same.report, upgradePassed);
  const valid = run(t, { before: PREVIOUS, after: reordered, input: approvalInput });
  assert.match(valid.report, metadataPassed);
  assert.match(valid.report, filesPassed);
  assert.match(valid.report, upgradePassed);
});

test('estado, versão e manifesto do candidato devem coincidir depois da pausa', { skip }, (t) => {
  const afterCases = [
    { ...CURRENT, status: 'deinstall ok config-files 0.1.0' },
    { ...CURRENT, status: 'install ok installed 0.0.9' },
    { ...CURRENT, statusCode: 1 },
    { ...CURRENT, manifest: OTHER_BUILD },
    { ...CURRENT, manifest: '' },
    { ...CURRENT, manifestCode: 1 },
  ];
  for (const after of afterCases) {
    const outcome = run(t, { before: PREVIOUS, after, input: approvalInput });
    assert.match(outcome.report, metadataFailed);
    assert.match(outcome.report, filesPending);
    assert.match(outcome.report, upgradePending);
    assert.equal(outcome.events.includes('verify-after'), false);
  }
});

test('manifesto igual não basta quando dpkg verifica arquivos alterados, ausentes ou falha', { skip }, (t) => {
  const afterCases = [
    { ...CURRENT, verifyOut: '??5?????? /opt/Calango/calango-desktop\n' },
    { ...CURRENT, verifyOut: 'missing /opt/Calango/calango-desktop\n' },
    { ...CURRENT, verifyErr: 'diagnóstico inesperado\n' },
    { ...CURRENT, verifyOut: '\n' },
    { ...CURRENT, verifyCode: 1 },
  ];
  for (const after of afterCases) {
    const outcome = run(t, { before: PREVIOUS, after, input: approvalInput });
    assert.match(outcome.report, metadataPassed);
    assert.match(outcome.report, filesFailed);
    assert.match(outcome.report, upgradePending);
    assert.equal(outcome.events.includes('verify-after'), true);
  }
});
