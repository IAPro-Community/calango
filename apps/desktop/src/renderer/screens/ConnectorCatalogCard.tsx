import { Button, Card } from '@';
import type { ConnectorSummary } from '@calango/sdk-ts';
import { useEffect, useState } from 'react';
import type { ScreenProps } from './props';

type Row = ConnectorSummary;
type List = { state: 'loading' | 'failed' } | { state: 'ready'; rows: Row[] };
type Probe = 'busy' | 'failed' | number;

export function ConnectorCatalogCard({ client, t }: ScreenProps) {
  const [list, setList] = useState<List>({ state: 'loading' });
  const [version, setVersion] = useState(0);
  const [probes, setProbes] = useState<Map<string, Probe>>(new Map());

  // biome-ignore lint/correctness/useExhaustiveDependencies: version requests a fresh configuration list, never a tool probe.
  useEffect(() => {
    let active = true;
    void client.listConnectorSummaries().then(
      (items) => {
        if (active)
          setList({ state: 'ready', rows: items.map(({ id, name, transport }) => ({ id, name, transport })) });
      },
      () => {
        if (active) setList({ state: 'failed' });
      },
    );
    return () => {
      active = false;
    };
  }, [client, version]);

  async function testCatalog(id: string) {
    if (probes.get(id) === 'busy') return;
    const update = (probe: Probe) => setProbes((current) => new Map(current).set(id, probe));
    update('busy');
    try {
      update((await client.probeConnectorCatalog(id)).tool_count);
    } catch {
      update('failed');
    }
  }

  return (
    <Card title={t('settingsConnectorTitle')}>
      <p>{t('settingsConnectorHelp')}</p>
      {list.state === 'loading' && <output>{t('commonLoading')}</output>}
      {list.state === 'failed' && (
        <>
          <p role="alert">{t('settingsConnectorListError')}</p>
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              setList({ state: 'loading' });
              setVersion((n) => n + 1);
            }}
          >
            {t('commonRetry')}
          </Button>
        </>
      )}
      {list.state === 'ready' &&
        (list.rows.length === 0 ? (
          <p>{t('settingsConnectorEmpty')}</p>
        ) : (
          <ul className="flex flex-col gap-sm">
            {list.rows.map(({ id, name, transport }) => {
              const probe = probes.get(id);
              return (
                <li key={id} className="flex flex-wrap items-center gap-xs">
                  <span className="break-all">{name}</span>
                  <span>{t(transport === 'stdio' ? 'settingsConnectorStdio' : 'settingsConnectorHttp')}</span>
                  <Button size="sm" variant="ghost" disabled={probe === 'busy'} onClick={() => void testCatalog(id)}>
                    {t('settingsConnectorTest')}
                  </Button>
                  {probe === 'busy' && <output>{t('commonLoading')}</output>}
                  {probe === 'failed' && (
                    <span role="alert">
                      {t('settingsConnectorTestError')}{' '}
                      {t(transport === 'stdio' ? 'settingsConnectorHintStdio' : 'settingsConnectorHintHttp')}
                    </span>
                  )}
                  {typeof probe === 'number' && (
                    <output>{t('settingsConnectorToolCount').replace('{count}', String(probe))}</output>
                  )}
                </li>
              );
            })}
          </ul>
        ))}
    </Card>
  );
}
