import { FormField, InlineAlertBanner, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  parseOptionalInt,
  updateTopConfigField,
  type HAProxyResolvedConfig,
} from '../../model/nodeCoreModel';

export interface HAProxyFrontendsSectionProps {
  values: HAProxyResolvedConfig;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function HAProxyFrontendsSection({
  values,
  coreConfig,
  onChangeConfig,
}: HAProxyFrontendsSectionProps) {
  const { t } = useI18n();
  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));

  return (
    <section className="flex flex-col gap-3 rounded-md border border-line-divider bg-input/60 p-4">
      <div className="flex flex-col gap-0.5">
        <h4 className="type-header text-series-orchid">{t('cores.haproxyForm.frontendsTitle')}</h4>
        <span className="type-meta text-fg-muted">{t('cores.haproxyForm.frontendsSubtitle')}</span>
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div className="flex flex-wrap items-center gap-4 pt-1">
          <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
            <input
              id="core-ha-bind-v4"
              type="checkbox"
              checked={values.bind_ipv4}
              onChange={(e) => update('bind_ipv4', e.target.checked)}
              className="size-4 accent-accent"
            />
            <span>{t('cores.haproxyForm.bindIpv4')}</span>
          </label>
          <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
            <input
              id="core-ha-bind-v6"
              type="checkbox"
              checked={values.bind_ipv6}
              onChange={(e) => update('bind_ipv6', e.target.checked)}
              className="size-4 accent-accent"
            />
            <span>{t('cores.haproxyForm.bindIpv6')}</span>
          </label>
        </div>

        <FormField id="core-ha-default-port" label={t('cores.haproxyForm.defaultListenPort')}>
          <TextInput
            id="core-ha-default-port"
            type="text"
            inputMode="numeric"
            monospace
            value={String(values.default_listen_port)}
            onChange={(e) => update('default_listen_port', parseOptionalInt(e.target.value))}
          />
        </FormField>
      </div>

      {!values.bind_ipv4 && !values.bind_ipv6 ? (
        <InlineAlertBanner severity="warning" message={t('cores.haproxyForm.bindAtLeastOneWarn')} />
      ) : null}
    </section>
  );
}
