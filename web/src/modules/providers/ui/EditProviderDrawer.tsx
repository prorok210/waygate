import type { NodeDTO, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, Probe, StatusBadge, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useEditProviderForm } from '../hooks/useEditProviderForm';
import { ProviderConnectionTestStatus } from './ProviderConnectionTestStatus';
import { ProviderDescriptorSummary } from './ProviderDescriptorSummary';
import { ProviderFieldsSection } from './ProviderFieldsSection';

export interface EditProviderDrawerProps {
  provider: ProviderDTO | null;
  descriptor?: ProviderDescriptorDTO;
  boundNodes?: readonly NodeDTO[];
  onUpdated?: (updated: ProviderDTO) => void;
  onClose: () => void;
}

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

function EditProviderDrawerBody({
  provider,
  descriptor,
  boundNodes = [],
  onUpdated,
  onClose,
}: Omit<EditProviderDrawerProps, 'provider'> & { provider: ProviderDTO }) {
  const { t } = useI18n();
  const {
    form,
    effectiveConfigValues,
    configErrors,
    formError,
    testState,
    isTesting,
    isPending,
    isDirty,
    clearApiError,
    setConfigFieldValue,
    handleTestConnection,
    handleSubmit,
  } = useEditProviderForm({ provider, descriptor, onUpdated, onClose });

  const categoryLabel = provider.category === 'vm' ? t('providers.categoryVm') : t('providers.categoryDns');

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="md"
      title={t('providers.editDrawerTitle', { name: provider.name })}
      description={t('providers.editDrawerSubtitle')}
      dirty={isDirty}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('common.close')}
      footer={({ requestClose }) => (
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
          <Button
            type="button"
            variant="secondary"
            size="md"
            leftIcon={<Probe size={14} />}
            loading={isTesting}
            disabled={isPending}
            onClick={handleTestConnection}
          >
            {isTesting ? t('providers.testingConnection') : t('providers.testConnection')}
          </Button>
          <div className="flex flex-wrap items-center justify-end gap-2">
            <Button variant="secondary" size="md" onClick={requestClose}>
              {t('common.cancel')}
            </Button>
            <Button
              variant="primary"
              size="md"
              loading={isPending}
              disabled={isTesting}
              onClick={handleSubmit}
            >
              {t('providers.editSave')}
            </Button>
          </div>
        </div>
      )}
    >
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          handleSubmit();
        }}
      >
        {formError ? <InlineAlertBanner severity="error" message={formError} /> : null}

        <div className="flex flex-col gap-2.5 rounded-md border border-line-hairline bg-elevated/40 px-3.5 py-2.5">
          <div className="flex flex-wrap items-center gap-2">
            <span className="type-meta text-fg-secondary">{t('providers.lockedKindPrefix')}</span>
            <StatusBadge
              tone={provider.category === 'vm' ? 'teal' : 'violet'}
              label={descriptor?.display_name ?? provider.kind}
              size="sm"
            />
            <span className="type-mono-sm text-fg-muted">
              {t('providers.lockedKindBoundSummary', {
                category: categoryLabel,
                count: boundNodes.length,
              })}
            </span>
          </div>
          {boundNodes.length > 0 ? (
            <span translate="no" className="type-mono-sm text-fg-muted">
              {boundNodes.map((n) => n.name).join(', ')}
            </span>
          ) : null}
        </div>

        <form.Field name="name">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField id="edit-prov-name" label={t('providers.fieldInstanceName')} required error={error}>
                <TextInput
                  id="edit-prov-name"
                  monospace
                  hasError={Boolean(error)}
                  value={field.state.value}
                  onChange={(e) => {
                    field.handleChange(e.target.value);
                    if (field.state.meta.errorMap.onSubmit) {
                      field.setMeta((prev) => ({
                        ...prev,
                        errorMap: { ...prev.errorMap, onSubmit: undefined },
                      }));
                    }
                    clearApiError();
                  }}
                />
              </FormField>
            );
          }}
        </form.Field>

        {descriptor ? <ProviderDescriptorSummary descriptor={descriptor} /> : null}

        {descriptor && descriptor.fields.length > 0 ? (
          <div className="flex flex-col gap-3">
            <span className="type-header text-fg-muted">{t('providers.credentialsSectionTitle')}</span>
            <ProviderFieldsSection
              fields={descriptor.fields}
              idPrefix="edit-provider-field"
              values={effectiveConfigValues}
              errors={configErrors}
              configuredKeys={provider.configured_keys}
              preserveConfiguredSecrets
              onChange={setConfigFieldValue}
            />
          </div>
        ) : (
          <p className="type-meta text-fg-muted">{t('providers.noCredentialsRequired')}</p>
        )}

        <ProviderConnectionTestStatus state={testState} />
      </form>
    </Dialog>
  );
}

export function EditProviderDrawer({
  provider,
  descriptor,
  boundNodes,
  onUpdated,
  onClose,
}: EditProviderDrawerProps) {
  if (!provider) return null;
  return (
    <EditProviderDrawerBody
      key={`${provider.id}-${provider.updated_at}`}
      provider={provider}
      descriptor={descriptor}
      boundNodes={boundNodes}
      onUpdated={onUpdated}
      onClose={onClose}
    />
  );
}
