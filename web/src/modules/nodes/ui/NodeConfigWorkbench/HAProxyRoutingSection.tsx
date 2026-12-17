import { Link } from '@tanstack/react-router';
import { FormField, Pill, Select, StatusBadge, Switch } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatTransitFamilyLabel } from '@/modules/chains';
import {
  updateTopConfigField,
  type ActiveHAProxyRoute,
  type HAProxyResolvedConfig,
} from '../../model/nodeCoreModel';

export interface HAProxyActiveRoutesTableProps {
  routes: readonly ActiveHAProxyRoute[];
  hideHeader?: boolean;
}

export function HAProxyActiveRoutesTable({ routes, hideHeader = false }: HAProxyActiveRoutesTableProps) {
  const { t } = useI18n();

  return (
    <div className={hideHeader ? 'flex flex-col gap-2' : 'flex flex-col gap-2 pt-1'}>
      {!hideHeader ? (
        <span className="type-meta font-semibold text-fg-secondary">
          {t('cores.haproxyForm.activeRoutesTitle')}
        </span>
      ) : null}
      {routes.length === 0 ? (
        <div className="rounded-md border border-line-divider bg-input/50 px-3.5 py-2.5 text-[0.8125rem] text-fg-muted">
          {t('cores.haproxyForm.activeRoutesEmpty')}
        </div>
      ) : (
        <div className="overflow-x-auto rounded-md border border-line-hairline bg-input/40">
          <table className="w-full border-collapse text-left" data-testid="haproxy-active-routes-table">
            <thead>
              <tr className="h-9 border-b border-line-divider bg-elevated/60">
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
                        {route.targetPort
                          ? `${route.targetNodeName}:${route.targetPort}`
                          : route.targetNodeName}
                      </span>
                      {route.clientInboundTag ? (
                        <Pill
                          size="xs"
                          translate="no"
                          className="mono max-w-[116px] truncate border-line-hairline bg-surface text-fg-secondary"
                        >
                          {route.clientInboundTag}
                        </Pill>
                      ) : null}
                      <StatusBadge
                        tone="info"
                        label={formatTransitFamilyLabel(route.transitFamily, t('chains.transitPrivateShort'))}
                        size="sm"
                      />
                    </div>
                  </td>
                  <td className="px-3">
                    <Link
                      to="/chains/$id"
                      params={{ id: String(route.chainId) }}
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
  values: HAProxyResolvedConfig;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function HAProxyRoutingSection({ values, coreConfig, onChangeConfig }: HAProxyRoutingSectionProps) {
  const { t } = useI18n();
  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));

  return (
    <section id="sec-routing" className="flex flex-col gap-4 px-6 py-5">
      <div className="flex flex-col gap-0.5">
        <h3 className="type-heading text-fg">{t('cores.haproxyForm.routingTitle')}</h3>
        <p className="type-meta text-fg-secondary">{t('cores.haproxyForm.routingSubtitle')}</p>
      </div>

      <div className="flex min-w-0 flex-col gap-4">
        <div className="max-w-xs">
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
        </div>

        <div className="flex flex-wrap gap-x-6 gap-y-3">
          {(
            [
              {
                id: 'core-ha-proxy-v2',
                key: 'send_proxy_v2',
                checked: values.send_proxy_v2,
                label: t('cores.haproxyForm.sendProxyV2'),
              },
              {
                id: 'core-ha-tcpka',
                key: 'tcpka',
                checked: values.tcpka,
                label: t('cores.haproxyForm.tcpka'),
              },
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
            <div key={item.key} className="flex items-center gap-2">
              <Switch
                id={item.id}
                aria-label={item.label}
                checked={item.checked}
                onCheckedChange={(checked) => update(item.key, checked)}
              />
              <label htmlFor={item.id} className="cursor-pointer text-[0.8125rem] text-fg">
                {item.label}
              </label>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
