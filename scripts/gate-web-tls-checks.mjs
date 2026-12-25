// Small, side-effect-free checks used by the local TLS gate.
const UNTRUSTED_CA_CODES = new Set([
  'DEPTH_ZERO_SELF_SIGNED_CERT',
  'SELF_SIGNED_CERT_IN_CHAIN',
  'UNABLE_TO_GET_ISSUER_CERT',
  'UNABLE_TO_GET_ISSUER_CERT_LOCALLY',
  'UNABLE_TO_VERIFY_LEAF_SIGNATURE',
  'CERT_UNTRUSTED',
]);

export function isUntrustedCA(error) {
  return error instanceof Error && UNTRUSTED_CA_CODES.has(error.code);
}

export function logsContainNoSecrets(nodeLogs, proxyLogs, secrets) {
  // Check both streams separately; do not manufacture matches across stream boundaries.
  return secrets.every(
    (secret) =>
      typeof secret === 'string' &&
      secret.length > 0 &&
      ![nodeLogs, proxyLogs.stdout, proxyLogs.stderr].some((stream) => stream.includes(secret)),
  );
}
