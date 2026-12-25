import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import yaml from 'js-yaml';

const spec = yaml.load(readFileSync(new URL('../api/openapi.yaml', import.meta.url), 'utf8'));
const schema = spec.paths['/v1/privacy/export'].get.responses['200'].content['application/json'].schema;
const additions = ['skills', 'projects', 'worktrees'];

test('v1 keeps the original required fields and accepts older documents without additions', () => {
  assert.deepEqual(schema.required, [
    'manifest',
    'agents',
    'memories',
    'conversations',
    'provider_accounts',
    'routines',
    'tasks',
    'devices',
    'vault_items',
  ]);
  assert.deepEqual(schema.properties.manifest.properties.counts.required, [
    'agents',
    'memories',
    'conversations',
    'messages',
    'provider_accounts',
    'routines',
    'tasks',
    'devices',
    'vault_items',
  ]);
});

test('new v1 collections and counts remain documented and do not infer absent values', () => {
  const counts = schema.properties.manifest.properties.counts.properties;
  for (const key of additions) {
    assert.equal(schema.properties[key].type, 'array');
    assert.equal(counts[key].type, 'integer');
    assert.equal(Object.hasOwn(schema.properties[key], 'default'), false);
    assert.equal(Object.hasOwn(counts[key], 'default'), false);
  }
});
