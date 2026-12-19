import { expect, test } from './app';

// Exercise the real native protocol, including error responses: a constructor
// failure must not turn a missing/forbidden resource into ERR_UNEXPECTED.
test('protocolo app: serve o renderer com CSP e rejeita recursos fora da raiz', async ({ desktop }) => {
  const result = await desktop.app.evaluate(async ({ net }) => {
    const renderer = await net.fetch('app://calango/');
    const missing = await net.fetch('app://calango/no-such-resource-e2e.js');
    const wrongHost = await net.fetch('app://other/index.html');
    const outside = await net.fetch('app://calango/%2e%2e%2fpackage.json');
    return {
      renderer: {
        status: renderer.status,
        contentType: renderer.headers.get('content-type'),
        csp: renderer.headers.get('content-security-policy'),
      },
      missing: missing.status,
      wrongHost: wrongHost.status,
      outside: outside.status,
    };
  });

  expect(result.renderer.status).toBe(200);
  expect(result.renderer.contentType).toBe('text/html; charset=utf-8');
  expect(result.renderer.csp).toContain("default-src 'self'");
  expect(result.renderer.csp).toContain("object-src 'none'");
  expect(result.renderer.csp).toContain("frame-ancestors 'none'");
  expect(result.missing).toBe(404);
  expect(result.wrongHost).toBe(404);
  expect(result.outside).toBe(403);
});
