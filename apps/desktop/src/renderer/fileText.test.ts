import { describe, expect, it } from 'vitest';
import { decodeEditableText, textToBase64 } from './fileText';

const base64 = (...bytes: number[]) => Buffer.from(bytes).toString('base64');

describe('fileText', () => {
  it.each(['', 'olá, ação 🦎\n', 'a\r\nb\r\n', 'sem fim de linha'])('ida e volta preserva os bytes de %j', (text) => {
    const encoded = Buffer.from(text, 'utf8').toString('base64');
    expect(decodeEditableText(encoded)).toBe(text);
    expect(textToBase64(text)).toBe(encoded);
  });

  it.each([
    ['UTF-8 inválido', base64(0x61, 0xff, 0x62)],
    ['Latin-1', base64(0x61, 0xe7, 0xe3, 0x6f)],
    ['BOM', base64(0xef, 0xbb, 0xbf, 0x61)],
    ['binário com NUL', base64(0x61, 0x00)],
    ['finais de linha misturados', base64(0x61, 0x0d, 0x0a, 0x62, 0x0a)],
    ['CR isolado', base64(0x61, 0x0d, 0x62)],
  ])('não oferece edição para %s', (_name, encoded) => {
    expect(decodeEditableText(encoded)).toBeNull();
  });
});
