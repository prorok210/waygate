import { useMemo } from 'react';
import { FormField, Select, Switch } from '@/common/ui';
import { useI18n } from '@/i18n';
import { updateTopConfigField } from '../../model/nodeCoreModel';
import { resolveSingboxGlobalValues } from '../../model/singboxModel';

export interface SingboxRoutingSectionProps {
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function SingboxRoutingSection({ coreConfig, onChangeConfig }: SingboxRoutingSectionProps) {
  const { t } = useI18n();
  const values = useMemo(() => resolveSingboxGlobalValues(coreConfig), [coreConfig]);
  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));

  return (
    <section
      id="sec-singbox-routing"
      data-testid="singbox-routing-section"
      className="flex flex-col gap-4 px-6 py-5"
    >
      <div className="flex flex-col gap-0.5">
        <h3 className="type-heading text-fg">{t('cores.singboxForm.routingTitle')}</h3>
        <p className="type-meta text-fg-secondary">{t('cores.singboxForm.routingSubtitle')}</p>
      </div>

      <div className="flex min-w-0 flex-col gap-4">
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
          <FormField id="sb-domain-strategy" label={t('nodes.coreTab.domainStrategyLabel')}>
            <Select
              id="sb-domain-strategy"
              value={values.domain_strategy}
              onValueChange={(next) => update('domain_strategy', next)}
              options={[
                { value: 'auto', label: t('nodes.coreTab.autoValue') },
                { value: 'prefer_ipv4', label: 'prefer_ipv4' },
                { value: 'prefer_ipv6', label: 'prefer_ipv6' },
                { value: 'ipv4_only', label: 'ipv4_only' },
                { value: 'ipv6_only', label: 'ipv6_only' },
              ]}
            />
          </FormField>

          <FormField id="sb-block-private" label={t('cores.xrayForm.blockPrivateIps')}>
            <Select
              id="sb-block-private"
              value={values.block_private_ips}
              onValueChange={(next) => update('block_private_ips', next)}
              options={[
                { value: 'auto', label: t('cores.xrayForm.modeAutoExit') },
                { value: 'true', label: t('cores.xrayForm.modeTrue') },
                { value: 'false', label: t('cores.xrayForm.modeFalse') },
              ]}
            />
          </FormField>

          <FormField id="sb-log-level" label={t('cores.singboxForm.logLevelLabel')}>
            <Select
              id="sb-log-level"
              value={values.log_level}
              onValueChange={(next) => update('log_level', next)}
              options={[
                { value: 'trace', label: 'trace' },
                { value: 'debug', label: 'debug' },
                { value: 'info', label: 'info' },
                { value: 'warn', label: 'warn' },
                { value: 'error', label: 'error' },
                { value: 'fatal', label: 'fatal' },
                { value: 'panic', label: 'panic' },
              ]}
            />
          </FormField>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-2.5">
            <Switch
              id="sb-sniff"
              aria-label={t('cores.singboxForm.sniffLabel')}
              checked={values.sniff}
              onCheckedChange={(checked) => update('sniff', checked)}
            />
            <label htmlFor="sb-sniff" className="cursor-pointer text-[0.8125rem] text-fg">
              {t('cores.singboxForm.sniffLabel')}
            </label>
          </div>
        </div>
      </div>
    </section>
  );
}
