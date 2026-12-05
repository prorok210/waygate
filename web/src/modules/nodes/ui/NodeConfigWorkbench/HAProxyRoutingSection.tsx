import { useMemo } from 'react';
import { Link } from '@tanstack/react-router';
import type { ChainDTO, NodeDTO } from '@/api/types';
import { FormField, Select, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  computeActiveHAProxyRoutes,
  updateTopConfigField,
  type ActiveHAProxyRoute,
  type HAProxyResolvedConfig,
} from '../../model/nodeCoreModel';

export interface HAProxyActiveRoutesTableProps {
  routes: readonly ActiveHAProxyRoute[];
}

export function HAProxyActiveRoutesTable({ routes }: HAProxyActiveRoutesTableProps) {
  const { t } = useI18n();

  return (
    <div className="flex flex-col gap-2 pt-1">
      <span className="type-header text-series-teal">{t('cores.haproxyForm.activeRoutesTitle')}</span>
      {routes.length === 0 ? (
        <div className="rounded-md border border-line-divider bg-surface px-3.5 py-3 text-[0.8125rem] text-fg-muted">
          {t('cores.haproxyForm.activeRoutesEmpty')}
        </div>
      ) : (
        <div className="overflow-x-auto rounded-md border border-line-hairline bg-surface">
          <table className="w-full border-collapse text-left" data-testid="haproxy-active-routes-table">
            <thead>
              <tr className="h-9 border-b border-line-divider bg-elevated">
                <th className="type-header px-3 text-fg-secondary">
                  {t('cores.haproxyForm.colDownstreamSni')}
                </th>
                <th className="type-header px-3 text-fg-secondary">{t('cores.haproxyForm.colEntryPort')}</th>
                <th className="type-header px-3 text-fg-secondary">{t('cores.haproxyForm.colTarget')}</th>
                <th className="type-header px-3 text-fg-secondary">{t('cores.haproxyForm.colChain')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line-divider">
              {routes.map((route) => (
                <tr key={route.chainId} className="h-10">
                  <td className="type-mono-sm px-3 text-fg">
                    {route.downstreamSni ? (
                      <span translate="no">{route.downstreamSni}</span>
                    ) : (
                      <span className="text-fg-muted">{t('cores.haproxyForm.sniDirectPassthrough')}</span>
                    )}
                  </td>
                  <td translate="no" className="type-mono-sm px-3 text-fg-secondary">
                    :{route.entryPort}
                  </td>
                  <td className="px-3">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span translate="no" className="type-mono-sm text-series-teal">
                        {route.targetNodeName}
                      </span>
                      <StatusBadge
                        tone="info"
                        label={
                          route.transitFamily === 'wg0'
                            ? t('chains.transitPrivateShort')
                            : route.transitFamily
                        }
                        size="sm"
                      />
                    </div>
                  </td>
                  <td className="px-3">
                    <Link
                      to="/chains"
                      search={{ chain: String(route.chainId) }}
                      className="type-mono-sm text-accent-signal hover:underline"
                    >
                      {route.chainLabel || route.chainName}
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <span className="type-meta text-fg-muted">{t('cores.haproxyForm.activeRoutesHint')}</span>
    </div>
  );
}

export interface HAProxyRoutingSectionProps {
  nodeId: number;
  values: HAProxyResolvedConfig;
  coreConfig: Record<string, unknown>;
  chains: readonly ChainDTO[];
  nodes?: readonly NodeDTO[];
  renderedConfig?: string;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function HAProxyRoutingSection({
  nodeId,
  values,
  coreConfig,
  chains,
  nodes,
  renderedConfig,
  onChangeConfig,
}: HAProxyRoutingSectionProps) {
  const { t } = useI18n();
  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));

  const routes = useMemo(
    () =>
      computeActiveHAProxyRoutes({
        nodeId,
        chains,
        defaultListenPort: values.default_listen_port,
        renderedConfig,
        nodes,
      }),
    [chains, nodeId, nodes, renderedConfig, values.default_listen_port],
  );

  return (
    <section className="flex flex-col gap-3 rounded-md border border-line-divider bg-input/60 p-4">
      <div className="flex flex-col gap-0.5">
        <h4 className="type-header text-fg-secondary">{t('cores.haproxyForm.routingTitle')}</h4>
        <span className="type-meta text-fg-muted">{t('cores.haproxyForm.routingSubtitle')}</span>
      </div>

      <FormField id="core-ha-sni-mode" label={t('cores.haproxyForm.sniRoutingMode')}>
        <Select
          id="core-ha-sni-mode"
          value={values.sni_routing_mode}
          onChange={(e) => update('sni_routing_mode', e.target.value)}
        >
          <option value="auto">{t('cores.haproxyForm.sniAuto')}</option>
          <option value="always">{t('cores.haproxyForm.sniAlways')}</option>
          <option value="off">{t('cores.haproxyForm.sniOff')}</option>
        </Select>
      </FormField>

      <div className="flex flex-wrap gap-4 pt-1">
        {(
          [
            {
              id: 'core-ha-proxy-v2',
              key: 'send_proxy_v2',
              checked: values.send_proxy_v2,
              label: t('cores.haproxyForm.sendProxyV2'),
            },
            { id: 'core-ha-tcpka', key: 'tcpka', checked: values.tcpka, label: t('cores.haproxyForm.tcpka') },
            {
              id: 'core-ha-splice',
              key: 'splice_auto',
              checked: values.splice_auto,
              label: t('cores.haproxyForm.spliceAuto'),
            },
            {
              id: 'core-ha-dontlognull',
              key: 'dontlognull',
              checked: values.dontlognull,
              label: t('cores.haproxyForm.dontlognull'),
            },
            {
              id: 'core-ha-tcplog',
              key: 'tcplog',
              checked: values.tcplog,
              label: t('cores.haproxyForm.tcplog'),
            },
          ] as const
        ).map((item) => (
          <label key={item.key} className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
            <input
              id={item.id}
              type="checkbox"
              checked={item.checked}
              onChange={(e) => update(item.key, e.target.checked)}
              className="size-4 accent-accent"
            />
            <span>{item.label}</span>
          </label>
        ))}
      </div>

      <HAProxyActiveRoutesTable routes={routes} />
    </section>
  );
}
