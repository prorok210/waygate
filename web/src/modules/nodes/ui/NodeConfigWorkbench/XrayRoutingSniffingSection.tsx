import { cn } from '@/common/cn';
import { FormField, PillLabel, Select } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  setNestedConfigField,
  updateTopConfigField,
  type XrayResolvedConfig,
} from '../../model/nodeCoreModel';

export interface XrayRoutingSniffingSectionProps {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

const DEST_OVERRIDES = ['http', 'tls', 'quic'] as const;

export function XrayRoutingSniffingSection({
  values,
  coreConfig,
  onChangeConfig,
}: XrayRoutingSniffingSectionProps) {
  const { t } = useI18n();

  const toggleDestOverride = (proto: string) => {
    const exists = values.sniffing_dest_override.includes(proto);
    const nextList = exists
      ? values.sniffing_dest_override.filter((item) => item !== proto)
      : [...values.sniffing_dest_override, proto];
    onChangeConfig(setNestedConfigField(coreConfig, 'sniffing', 'dest_override', nextList));
  };

  return (
    <section className="flex flex-col gap-3 rounded-md border border-line-divider bg-input/60 p-4">
      <div className="flex flex-col gap-0.5">
        <h4 className="type-header text-fg-secondary">{t('cores.xrayForm.routingTitle')}</h4>
        <span className="type-meta text-fg-muted">{t('cores.xrayForm.routingSubtitle')}</span>
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <FormField id="core-xray-domain-strategy" label={t('cores.xrayForm.domainStrategy')}>
          <Select
            id="core-xray-domain-strategy"
            value={values.domain_strategy}
            onChange={(e) =>
              onChangeConfig(updateTopConfigField(coreConfig, 'domain_strategy', e.target.value))
            }
          >
            <option value="auto">auto</option>
            <option value="AsIs">AsIs</option>
            <option value="IPIfNonMatch">IPIfNonMatch</option>
            <option value="IPOnDemand">IPOnDemand</option>
          </Select>
        </FormField>

        <FormField id="core-xray-sniffing-enabled" label={t('cores.xrayForm.sniffingEnabled')}>
          <Select
            id="core-xray-sniffing-enabled"
            value={values.sniffing_enabled}
            onChange={(e) =>
              onChangeConfig(setNestedConfigField(coreConfig, 'sniffing', 'enabled', e.target.value))
            }
          >
            <option value="auto">{t('cores.xrayForm.modeAuto')}</option>
            <option value="true">{t('cores.xrayForm.modeTrue')}</option>
            <option value="false">{t('cores.xrayForm.modeFalse')}</option>
          </Select>
        </FormField>

        <FormField id="core-xray-block-private" label={t('cores.xrayForm.blockPrivateIps')}>
          <Select
            id="core-xray-block-private"
            value={values.block_private_ips}
            onChange={(e) =>
              onChangeConfig(updateTopConfigField(coreConfig, 'block_private_ips', e.target.value))
            }
          >
            <option value="auto">{t('cores.xrayForm.modeAuto')}</option>
            <option value="true">{t('cores.xrayForm.modeTrue')}</option>
            <option value="false">{t('cores.xrayForm.modeFalse')}</option>
          </Select>
        </FormField>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-4 pt-1">
        <div className="flex flex-wrap items-center gap-2">
          <span className="type-meta text-fg-secondary">{t('cores.xrayForm.sniffingDestOverride')}:</span>
          {DEST_OVERRIDES.map((proto) => {
            const checked = values.sniffing_dest_override.includes(proto);
            return (
              <label
                key={proto}
                className={cn(
                  'waygate-touch-target waygate-pill inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-full border px-2.5 text-[0.75rem] leading-none font-medium transition-[background-color,border-color,color] duration-150',
                  checked
                    ? 'border-ok/40 bg-ok-tint text-ok'
                    : 'border-line-hairline bg-surface text-fg-secondary hover:text-fg',
                )}
              >
                <input
                  id={`core-xray-sniff-dest-${proto}`}
                  type="checkbox"
                  checked={checked}
                  onChange={() => toggleDestOverride(proto)}
                  className="sr-only"
                />
                <span translate="no" className="mono">
                  <PillLabel>{proto}</PillLabel>
                </span>
              </label>
            );
          })}
        </div>

        <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
          <input
            id="core-xray-sniff-route-only"
            type="checkbox"
            checked={values.sniffing_route_only}
            onChange={(e) =>
              onChangeConfig(setNestedConfigField(coreConfig, 'sniffing', 'route_only', e.target.checked))
            }
            className="size-4 accent-accent"
          />
          <span>{t('cores.xrayForm.sniffingRouteOnly')}</span>
        </label>
      </div>
    </section>
  );
}
