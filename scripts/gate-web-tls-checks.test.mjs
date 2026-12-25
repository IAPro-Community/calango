import assert from 'node:assert/strict';
import test from 'node:test';
import { isUntrustedCA, logsContainNoSecrets } from './gate-web-tls-checks.mjs';

test('accepts only certificate chain trust errors as evidence of CA refusal', () => {
  for (const code of [
    'DEPTH_ZERO_SELF_SIGNED_CERT',
    'SELF_SIGNED_CERT_IN_CHAIN',
    'UNABLE_TO_GET_ISSUER_CERT',
    'UNABLE_TO_GET_ISSUER_CERT_LOCALLY',
    'UNABLE_TO_VERIFY_LEAF_SIGNATURE',
    'CERT_UNTRUSTED',
  ]) {
    assert.equal(isUntrustedCA(Object.assign(new Error('fixture'), { code })), true, code);
  }
  for (const code of ['ECONNREFUSED', 'ECONNRESET', 'ETIMEDOUT', 'ERR_TLS_CERT_ALTNAME_INVALID', 'CERT_HAS_EXPIRED']) {
    assert.equal(isUntrustedCA(Object.assign(new Error('fixture'), { code })), false, code);
  }
  assert.equal(isUntrustedCA(new Error('timeout')), false);
  assert.equal(isUntrustedCA({ status: 200 }), false);
  assert.equal(isUntrustedCA({ code: 'CERT_UNTRUSTED' }), false);
});

test('detects a synthetic secret in node logs, proxy stdout or proxy stderr', () => {
  const secret = 'fixture-canary-938f41';
  const clean = { stdout: 'proxy access', stderr: 'proxy startup' };
  assert.equal(logsContainNoSecrets('daemon ready', clean, [secret]), true);
  assert.equal(logsContainNoSecrets(secret, clean, [secret]), false);
  assert.equal(logsContainNoSecrets('daemon ready', { ...clean, stdout: secret }, [secret]), false);
  assert.equal(logsContainNoSecrets('daemon ready', { ...clean, stderr: secret }, [secret]), false);
  assert.equal(logsContainNoSecrets('daemon ready', clean, ['']), false);
});
