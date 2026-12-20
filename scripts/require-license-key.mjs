// Porta de entrada dos alvos de empacotamento: recusa produzir instalador distribuível sem a
// chave pública de licença embutida (#75/#331). Roda antes do build, como o guard da imagem
// Docker de release; um erro aqui impede o .deb/.exe/.dmg de sair aceitando chave de ambiente.
//
// Uso: node scripts/require-license-key.mjs [--dev]
//   --dev (ou CALANGO_ALLOW_DEV_PACKAGE=1) marca o pacote como build de desenvolvimento.
import { ALLOW_DEV_ENV, EMBED_ENV, keyFingerprint, requirePackagingKey } from './license-key.mjs';

const allowDev = process.argv.includes('--dev') ? '1' : process.env[ALLOW_DEV_ENV];

try {
  const key = requirePackagingKey(process.env[EMBED_ENV], allowDev);
  if (key === '') {
    console.warn(`aviso: pacote de desenvolvimento sem chave de licença embutida (${ALLOW_DEV_ENV}=1); não distribuir`);
  } else {
    console.log(`pacote com chave pública de licença embutida (sha256 ${keyFingerprint(key)})`);
  }
} catch (error) {
  console.error(error.message);
  process.exit(1);
}
