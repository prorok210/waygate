import type { ProviderCategory } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, Probe, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useAddProviderForm } from '../hooks/useAddProviderForm';
import { ProviderConnectionTestStatus } from './ProviderConnectionTestStatus';
import { ProviderDescriptorSummary } from './ProviderDescriptorSummary';
import { ProviderFieldsSection } from './ProviderFieldsSection';

export interface AddProviderDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

function AddProviderDrawerBody({ onOpenChange }: { onOpenChange: (open: boolean) => void }) {
  const { t } = useI18n();
  const {
    form,
    categoryFilter,
    descriptors,
    activeDescriptor,
    effectiveConfigValues,
    configErrors,
    formError,
    testState,
    isTesting,
    clearApiError,
    isDirty,
    isPending,
    setCategoryFilter,
    setSelectedKind,
    setConfigFieldValue,
    handleTestConnection,
    handleSubmit,
  } = useAddProviderForm(onOpenChange);

  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      size="md"
      title={t('providers.addDrawerTitle')}
      description={t('providers.addDrawerSubtitle')}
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
            disabled={isPending || !activeDescriptor}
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
              {t('providers.createSubmit')}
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

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField id="add-prov-category" label={t('providers.fieldCategory')}>
            <Select
              id="add-prov-category"
              value={categoryFilter}
              onChange={(e) => setCategoryFilter(e.target.value as 'all' | ProviderCategory)}
            >
              <option value="all">{t('providers.categoryAllOption')}</option>
              <option value="vm">{t('providers.categoryVmOption')}</option>
              <option value="dns">{t('providers.categoryDnsOption')}</option>
            </Select>
          </FormField>

          <FormField id="add-prov-kind" label={t('providers.fieldProviderType')} required>
            <Select
              id="add-prov-kind"
              value={activeDescriptor?.kind ?? ''}
              onChange={(e) => setSelectedKind(e.target.value)}
            >
              {descriptors.map((d) => (
                <option key={d.kind} value={d.kind}>
                  {d.display_name} ({d.kind})
                </option>
              ))}
            </Select>
          </FormField>
        </div>

        <form.Field name="name">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField id="add-prov-name" label={t('providers.fieldInstanceName')} required error={error}>
                <TextInput
                  id="add-prov-name"
                  monospace
                  hasError={Boolean(error)}
                  placeholder={activeDescriptor ? `${activeDescriptor.kind}-main` : 'hetzner-main'}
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

        {activeDescriptor ? <ProviderDescriptorSummary descriptor={activeDescriptor} /> : null}

        {activeDescriptor && activeDescriptor.fields.length > 0 ? (
          <div className="flex flex-col gap-3">
            <span className="type-header text-fg-muted">{t('providers.credentialsSectionTitle')}</span>
            <ProviderFieldsSection
              key={activeDescriptor.kind}
              fields={activeDescriptor.fields}
              idPrefix="provider-field"
              values={effectiveConfigValues}
              errors={configErrors}
              onChange={setConfigFieldValue}
            />
          </div>
        ) : activeDescriptor ? (
          <p className="type-meta text-fg-muted">{t('providers.noCredentialsRequired')}</p>
        ) : null}

        <ProviderConnectionTestStatus state={testState} />
      </form>
    </Dialog>
  );
}

export function AddProviderDrawer({ open, onOpenChange }: AddProviderDrawerProps) {
  if (!open) return null;
  return <AddProviderDrawerBody onOpenChange={onOpenChange} />;
}
