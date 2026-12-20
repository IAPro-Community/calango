// Guarda de empacotamento: um instalador distribuível não pode sair sem a chave pública de
// licença embutida, senão o daemon aceitaria CALANGO_LICENSE_PUBLIC_KEY do ambiente e qualquer
// pessoa autoemitiria licença Pro. O build de desenvolvimento só passa com opt-in explícito.
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { ALLOW_DEV_ENV, EMBED_ENV, requirePackagingKey } from './license-key.mjs';

// 32 bytes de zeros em base64 padrão: formato válido, nunca uma chave real.
const KEY = Buffer.alloc(32).toString('base64');

describe('guard de chave no empacotamento', () => {
  it('recusa empacotar sem a chave, apontando o opt-in de desenvolvimento', () => {
    for (const raw of [undefined, '']) {
      assert.throws(
        () => requirePackagingKey(raw, undefined),
        (error) => error.message.includes(EMBED_ENV) && error.message.includes(ALLOW_DEV_ENV),
      );
    }
  });

  it('aceita a chave válida e a devolve intacta', () => {
    assert.equal(requirePackagingKey(KEY, undefined), KEY);
  });

  it('recusa chave malformada mesmo com o opt-in de desenvolvimento', () => {
    for (const raw of [`${KEY.slice(0, -1)}A`, 'não-é-base64', `${KEY}=`]) {
      assert.throws(() => requirePackagingKey(raw, '1'), /base64/);
      assert.throws(() => requirePackagingKey(raw, undefined), /base64/);
    }
  });

  it('permite pacote de desenvolvimento sem chave apenas com opt-in', () => {
    assert.equal(requirePackagingKey(undefined, '1'), '');
    assert.equal(requirePackagingKey('', '1'), '');
  });
});
