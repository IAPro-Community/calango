// Confere que toda imagem base do repositório está fixada por digest (tag@sha256:...).
// Tag sozinha muda sem aviso; o digest garante a mesma base em cada build.
// Atualizar: `docker buildx imagetools inspect <tag>` e usar o "Digest:" do ÍNDICE (lista de
// manifestos). O digest de uma arquitetura só quebra o build na outra (amd64 x arm64).
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const DIGEST = /@sha256:[0-9a-f]{64}(?![0-9a-f])/;
// Bases usadas pelo projeto: qualquer uso delas com tag e sem digest é erro, em qualquer arquivo de build, deploy ou teste.
const BASES = [
  'nginxinc/nginx-unprivileged',
  'golang',
  'gcr.io/distroless/static-debian12',
  'busybox',
  'caddy',
  'debian',
  'ubuntu',
  'docker',
];
const KNOWN = new RegExp(`(?<![\\w./]|\\w-)(?:${BASES.map((b) => b.replace(/[./]/g, '\\$&')).join('|')}):[\\w.-]+(?![\\w.@-])`, 'g');
// Só o que o usuário escolhe pode ficar sem digest: variável de ambiente (CALANGO_IMAGE, $IMAGE).
const isVariable = (ref) => ref.startsWith('$') || ref.startsWith('"$');

const SCOPE = /^(Dockerfile[^/]*|deploy\/.*|scripts\/.*|\.github\/workflows\/.*)$/;
const SKIP = /(^|\/)image-pins(\.test)?\.mjs$|\.md$/;

/** Devolve [{ file, line, ref, why }] para cada base sem digest. */
export function findUnpinned(file, text) {
  const out = [];
  const isDockerfile = /(^|\/)Dockerfile[^/]*$/.test(file);
  const stages = new Set();
  text.split('\n').forEach((raw, i) => {
    const line = raw.trim();
    if (line.startsWith('#')) return;
    const from = isDockerfile ? /^FROM\s+(?:--platform=\S+\s+)?(\S+)(?:\s+AS\s+(\S+))?/i.exec(line) : null;
    if (from) {
      const [, ref, alias] = from;
      if (!stages.has(ref) && ref !== 'scratch' && !isVariable(ref) && !DIGEST.test(ref)) out.push({ file, line: i + 1, ref, why: 'FROM sem @sha256' });
      if (alias) stages.add(alias);
      return;
    }
    const image = /^-?\s*image:\s*["']?(\S+?)["']?\s*$/.exec(line);
    if (image && !isVariable(image[1]) && !DIGEST.test(image[1])) out.push({ file, line: i + 1, ref: image[1], why: 'image: sem @sha256' });
    for (const m of line.matchAll(KNOWN)) {
      const ref = m[0];
      if (!line.slice(m.index + ref.length).startsWith('@sha256:')) {
        if (!out.some((o) => o.line === i + 1 && o.ref === ref)) out.push({ file, line: i + 1, ref, why: 'base conhecida sem @sha256' });
      }
    }
  });
  return out;
}

export function scanRepo(root) {
  const files = execFileSync('git', ['ls-files'], { cwd: root, encoding: 'utf8' }).split('\n').filter((f) => f && SCOPE.test(f) && !SKIP.test(f));
  return files.flatMap((f) => findUnpinned(f, readFileSync(path.join(root, f), 'utf8')));
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const bad = scanRepo(path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..'));
  for (const b of bad) console.error(`${b.file}:${b.line}: ${b.ref} (${b.why})`);
  process.exit(bad.length ? 1 : 0);
}
