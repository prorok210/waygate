import type { NodeBoundProviderDTO, NodeRotateIPResponse } from '@/api/types';
import { FormField, InlineAlertBanner, Select, StatusBadge, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { useChangeNodeIPForm } from '../hooks/useChangeNodeIPForm';

type DrawerFormState = ReturnType<typeof useChangeNodeIPForm>;

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

export function ChangeNodeIPDnsSection({ state }: { state: DrawerFormState }) {
  const { t } = useI18n();
  return (
    <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface p-3.5">
      <div className="flex flex-col gap-0.5">
        <span className="type-header text-fg-secondary">{t('ip.changeDrawer.dnsSectionHeading')}</span>
        <span className="type-meta text-fg-muted">{t('ip.changeDrawer.dnsSectionHint')}</span>
      </div>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <state.form.Field name="dnsProviderId">
          {(field) => (
            <FormField
              id="change-ip-dns-provider"
              label={t('ip.changeDrawer.dnsProviderLabel')}
              optional
              optionalLabel={t('common.optional')}
            >
              <Select
                id="change-ip-dns-provider"
                name="dns_provider_id"
                value={field.state.value}
                onChange={(e) => field.handleChange(e.target.value)}
              >
                <option value="">{t('ip.changeDrawer.dnsProviderNone')}</option>
                {state.dnsProviderOptions.map((prov) => (
                  <option key={prov.id} value={String(prov.id)}>
                    {prov.name} ({prov.kind})
                  </option>
                ))}
              </Select>
            </FormField>
          )}
        </state.form.Field>

        <state.form.Field name="domain">
          {(field) => (
            <FormField
              id="change-ip-domain"
              label={t('ip.changeDrawer.domainLabel')}
              optional
              optionalLabel={t('common.optional')}
              helperText={t('ip.changeDrawer.domainHelper')}
            >
              <TextInput
                id="change-ip-domain"
                name="domain"
                type="text"
                monospace
                spellCheck={false}
                autoComplete="off"
                value={field.state.value}
                onChange={(e) => field.handleChange(e.target.value)}
                placeholder="edge-eu.example.com"
              />
            </FormField>
          )}
        </state.form.Field>
      </div>
    </div>
  );
}

export function ChangeNodeIPQuickSection({
  state,
  flowSteps,
  dnsProvider,
}: {
  state: DrawerFormState;
  flowSteps: readonly string[];
  dnsProvider: NodeBoundProviderDTO | null;
}) {
  const { t } = useI18n();
  const result: NodeRotateIPResponse | null = state.quickRotateResult;

  return (
    <>
      {!result ? (
        <InlineAlertBanner severity="warning" message={t('ip.changeDrawer.quickWarningBanner')} />
      ) : null}

      {flowSteps.length > 0 ? (
        <div className="flex flex-col gap-2 rounded-md border border-line-hairline bg-surface p-3.5">
          <span className="type-header text-fg-secondary">{t('ip.changeDrawer.providerFlowHeading')}</span>
          <ol className="flex flex-wrap gap-1.5">
            {flowSteps.map((step, index) => (
              <li
                key={`${step}-${index}`}
                className="type-mono-sm inline-flex items-center gap-1 rounded-sm border border-line-divider bg-input px-2 py-1 text-fg-secondary"
              >
                <span className="text-fg-muted">{index + 1}.</span>
                <span>{step}</span>
              </li>
            ))}
          </ol>
        </div>
      ) : null}

      <state.form.Field name="family">
        {(field) => (
          <FormField id="change-ip-family" label={t('ip.changeDrawer.familyLabel')} required>
            <Select
              id="change-ip-family"
              name="family"
              value={field.state.value}
              disabled={Boolean(result)}
              onChange={(e) => field.handleChange(e.target.value as 'ipv4' | 'ipv6')}
            >
              <option value="ipv4">IPv4</option>
              <option value="ipv6">IPv6</option>
            </Select>
          </FormField>
        )}
      </state.form.Field>

      {dnsProvider ? (
        <p className="type-meta text-fg-secondary">
          {t('ip.changeDrawer.quickDnsAutoNote', {
            provider: dnsProvider.name,
            domain: state.domain || t('ip.changeDrawer.noDomainFallback'),
          })}
        </p>
      ) : null}

      {result ? (
        <div className="flex flex-col gap-3 rounded-md border border-ok/35 bg-input p-4">
          <div className="flex items-center justify-between gap-2">
            <span className="type-heading text-fg">{t('ip.changeDrawer.summaryHeading')}</span>
            <StatusBadge
              variant="completed"
              label={result.ok ? t('ip.changeDrawer.badgeRotated') : t('ip.changeDrawer.badgePartial')}
              size="sm"
            />
          </div>

          <div className="flex items-center justify-between gap-2 rounded-sm border border-line-divider bg-surface px-3 py-2">
            <span className="type-meta text-fg-secondary">{result.family.toUpperCase()}</span>
            <span translate="no" className="type-mono-sm num text-fg">
              {result.old_ip} → <span className="text-ok">{result.new_ip}</span>
            </span>
          </div>

          <div className="flex flex-wrap gap-1.5">
            {result.steps_completed.map((step) => (
              <StatusBadge key={step} variant="in_sync" label={step} size="sm" />
            ))}
          </div>

          <div className="flex flex-col gap-1 text-[0.75rem] text-fg-secondary">
            <span>
              {t('ip.changeDrawer.dnsUpdated')}{' '}
              <strong className="text-fg">
                {result.dns_updated ? t('ip.changeDrawer.yes') : t('ip.changeDrawer.no')}
              </strong>
              {result.dns_domain ? ` (${result.dns_domain})` : ''}
            </span>
            <span>
              {t('ip.changeDrawer.reconciled')}{' '}
              <strong className="text-fg">
                {result.reconciled ? t('ip.changeDrawer.yes') : t('ip.changeDrawer.no')}
              </strong>
            </span>
          </div>

          {result.dns_error ? (
            <InlineAlertBanner severity="warning" code="dns_error" message={result.dns_error} />
          ) : null}
          {result.reconcile_error ? (
            <InlineAlertBanner severity="warning" code="reconcile_error" message={result.reconcile_error} />
          ) : null}
        </div>
      ) : null}
    </>
  );
}

export function ChangeNodeIPManualSection({ state }: { state: DrawerFormState }) {
  const { t } = useI18n();
  return (
    <>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <state.form.Field name="newIpv4">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField
                id="change-ip-new-ipv4"
                label={t('ip.changeDrawer.manualIpv4Label')}
                optional
                optionalLabel={t('common.optional')}
                helperText={t('ip.changeDrawer.manualIpv4Helper')}
                error={error}
              >
                <TextInput
                  id="change-ip-new-ipv4"
                  name="new_ipv4"
                  type="text"
                  monospace
                  spellCheck={false}
                  autoComplete="off"
                  value={field.state.value}
                  hasError={Boolean(error)}
                  onChange={(e) => {
                    field.handleChange(e.target.value);
                    if (field.state.meta.errorMap.onSubmit) {
                      field.setMeta((prev) => ({
                        ...prev,
                        errorMap: { ...prev.errorMap, onSubmit: undefined },
                      }));
                    }
                  }}
                  placeholder="203.0.113.105"
                />
              </FormField>
            );
          }}
        </state.form.Field>

        <state.form.Field name="newIpv6">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField
                id="change-ip-new-ipv6"
                label={t('ip.changeDrawer.manualIpv6Label')}
                optional
                optionalLabel={t('common.optional')}
                helperText={t('ip.changeDrawer.manualIpv6Helper')}
                error={error}
              >
                <TextInput
                  id="change-ip-new-ipv6"
                  name="new_ipv6"
                  type="text"
                  monospace
                  spellCheck={false}
                  autoComplete="off"
                  value={field.state.value}
                  hasError={Boolean(error)}
                  onChange={(e) => {
                    field.handleChange(e.target.value);
                    if (field.state.meta.errorMap.onSubmit) {
                      field.setMeta((prev) => ({
                        ...prev,
                        errorMap: { ...prev.errorMap, onSubmit: undefined },
                      }));
                    }
                  }}
                  placeholder="2001:db8:20::105"
                />
              </FormField>
            );
          }}
        </state.form.Field>
      </div>

      <ChangeNodeIPDnsSection state={state} />
    </>
  );
}
