import type { ProviderCategory } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, Select, StatusBadge, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useAddProviderForm } from '../hooks/useAddProviderForm';
import { ProviderFieldInput } from './ProviderFieldInput';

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
    formError,
    clearApiError,
    isDirty,
    isPending,
    setCategoryFilter,
    setSelectedKind,
    setConfigFieldValue,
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
        <>
          <Button variant="secondary" size="md" onClick={requestClose}>
            {t('common.cancel')}
          </Button>
          <Button variant="primary" size="md" loading={isPending} onClick={handleSubmit}>
            {t('providers.createSubmit')}
          </Button>
        </>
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

        {activeDescriptor ? (
          <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface p-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="type-table text-fg">{activeDescriptor.display_name}</span>
              <StatusBadge
                tone={activeDescriptor.source === 'plugin' ? 'violet' : 'info'}
                label={
                  activeDescriptor.source === 'plugin'
                    ? t('providers.sourcePlugin')
                    : t('providers.sourceBuiltin')
                }
                size="sm"
              />
            </div>
            <p className="type-meta text-fg-secondary">{activeDescriptor.description}</p>
            <div className="flex flex-wrap gap-1.5">
              {activeDescriptor.capabilities.can_allocate_ip ? (
                <StatusBadge tone="teal" label={t('providers.capAllocateIp')} size="sm" />
              ) : null}
              {activeDescriptor.capabilities.can_rotate_ip ? (
                <StatusBadge tone="teal" label={t('providers.capRotateIp')} size="sm" />
              ) : null}
              {activeDescriptor.capabilities.can_reboot_server ? (
                <StatusBadge tone="violet" label={t('providers.capRebootVm')} size="sm" />
              ) : null}
              {activeDescriptor.capabilities.can_manage_dns ? (
                <StatusBadge tone="ok" label={t('providers.capManageDns')} size="sm" />
              ) : null}
              {activeDescriptor.capabilities.can_manage_txt ? (
                <StatusBadge tone="info" label={t('providers.capManageTxt')} size="sm" />
              ) : null}
              {activeDescriptor.capabilities.requires_manual_ip ? (
                <StatusBadge tone="muted" label={t('providers.capManualIp')} size="sm" />
              ) : null}
            </div>
          </div>
        ) : null}

        {activeDescriptor && activeDescriptor.fields.length > 0 ? (
          <div className="flex flex-col gap-3">
            <span className="type-header text-fg-muted">{t('providers.credentialsSectionTitle')}</span>
            {activeDescriptor.fields.map((field) => (
              <ProviderFieldInput
                key={field.key}
                field={field}
                idPrefix="provider-field"
                value={effectiveConfigValues[field.key] ?? ''}
                onChange={(val) => setConfigFieldValue(field.key, val)}
              />
            ))}
          </div>
        ) : activeDescriptor ? (
          <p className="type-meta text-fg-muted">{t('providers.noCredentialsRequired')}</p>
        ) : null}
      </form>
    </Dialog>
  );
}

export function AddProviderDrawer({ open, onOpenChange }: AddProviderDrawerProps) {
  if (!open) return null;
  return <AddProviderDrawerBody onOpenChange={onOpenChange} />;
}
