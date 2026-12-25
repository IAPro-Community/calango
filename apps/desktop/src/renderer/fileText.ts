/**
 * decodeEditableText decodes a base64 payload only when the editor can write back the same
 * bytes. Monaco drops the byte order mark and unifies line endings, and a lossy decode
 * replaces invalid sequences, so files with any of those return null and are not editable.
 */
export function decodeEditableText(base64: string): string | null {
  const bytes = Uint8Array.from(atob(base64), (char) => char.charCodeAt(0));
  let text: string;
  try {
    text = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes);
  } catch {
    return null;
  }
  if (text.startsWith('\uFEFF') || text.includes('\0')) return null;
  const withoutCrlf = text.replaceAll('\r\n', '');
  if (withoutCrlf.includes('\r')) return null;
  if (withoutCrlf.includes('\n') && withoutCrlf.length !== text.length) return null;
  return text;
}

/** textToBase64 encodes UTF-8 text as base64. */
export function textToBase64(text: string): string {
  let binary = '';
  for (const byte of new TextEncoder().encode(text)) binary += String.fromCharCode(byte);
  return btoa(binary);
}
