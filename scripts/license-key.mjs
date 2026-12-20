// Validação da chave pública de licença embutida no binário de release (#75).
//
// A chave é pública (Ed25519, 32 bytes, base64 padrão com padding). Ela chega pela variável
// CALANGO_LICENSE_PUBLIC_KEY_EMBED e vira `-X calango/internal/license.embeddedPublicKey=...`.
// Valor vazio ou ausente significa build de desenvolvimento, sem chave embutida. Valor
// presente e malformado interrompe o build: um binário com chave inválida recusaria toda licença.
import { createHash } from 'node:crypto';

export const EMBED_ENV = 'CALANGO_LICENSE_PUBLIC_KEY_EMBED';
export const EMBED_SYMBOL = 'calango/internal/license.embeddedPublicKey';

// Base64 de 32 bytes tem sempre 43 caracteres do alfabeto padrão e um "=" de padding.
const FORMAT = /^[A-Za-z0-9+/]{43}=$/;

/** Devolve a chave válida, '' quando não há chave, ou lança Error com a causa. */
export function parseEmbeddedKey(raw) {
  if (raw === undefined || raw === '') {
    return '';
  }
  if (!FORMAT.test(raw)) {
    throw new Error(
      `${EMBED_ENV}: deve ser a chave pública Ed25519 em base64 padrão (32 bytes, sem espaços nem quebras de linha)`,
    );
  }
  const bytes = Buffer.from(raw, 'base64');
  if (bytes.length !== 32 || bytes.toString('base64') !== raw) {
    throw new Error(`${EMBED_ENV}: deve decodificar para exatamente 32 bytes em base64 canônico`);
  }
  return raw;
}

/** Impressão curta da chave (SHA-256), segura para log: só identifica qual chave entrou. */
export function keyFingerprint(key) {
  return createHash('sha256').update(Buffer.from(key, 'base64')).digest('hex').slice(0, 16);
}

/** Argumento de ldflags para a chave, ou '' sem chave. */
export function embedLdflag(key) {
  return key === '' ? '' : ` -X ${EMBED_SYMBOL}=${key}`;
}

// ALLOW_DEV_ENV libera explicitamente um pacote sem chave (build de desenvolvimento/homologação).
export const ALLOW_DEV_ENV = 'CALANGO_ALLOW_DEV_PACKAGE';

/**
 * Chave para empacotar distribuível: exige CALANGO_LICENSE_PUBLIC_KEY_EMBED válida, salvo quando
 * ALLOW_DEV_ENV=1 marca o pacote como build de desenvolvimento. Sem isso, um .deb/.exe/.dmg sairia
 * aceitando CALANGO_LICENSE_PUBLIC_KEY do ambiente e qualquer um autoemitiria licença Pro — o
 * mesmo risco que a imagem Docker de release já recusa.
 */
export function requirePackagingKey(raw, allowDev) {
  if (allowDev === '1') {
    return parseEmbeddedKey(raw);
  }
  if (raw === undefined || raw === '') {
    throw new Error(
      `${EMBED_ENV} é obrigatória para empacotar; para um build de desenvolvimento, defina ${ALLOW_DEV_ENV}=1 e o pacote não deve ser distribuído`,
    );
  }
  return parseEmbeddedKey(raw);
}
