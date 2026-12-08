import type { NodeDTO, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import {
  Button,
  Dialog,
  FormField,
  InlineAlertBanner,
  Probe,
  Skeleton,
  StatusBadge,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useCreateProviderConfigForm } from '../hooks/useCreateProviderConfigForm';
import { useEditProviderForm } from '../hooks/useEditProviderForm';
import type { ProviderConnectionTestState } from '../model/providerHelpers';
import { ProviderConnectionTestStatus } from './ProviderConnectionTestStatus';
import { ProviderDescriptorSummary } from './ProviderDescriptorSummary';
import { ProviderFieldsSection } from './ProviderFieldsSection';
import { ProviderLogo } from './ProviderLogo';

export interface ProviderConfigCreateProps {
  mode: 'create';
  open: boolean;
  descriptor: ProviderDescriptorDTO | null;
  onOpenChange: (open: boolean) => void;
  onCreated?: (created: ProviderDTO) => void;
}

export interface ProviderConfigEditProps {
  mode: 'edit';
  open: boolean;
  provider: ProviderDTO | null;
  descriptor?: ProviderDescriptorDTO;
  catalogLoading?: boolean;
  catalogError?: string | null;
  onRetryCatalog?: () => void;
  boundNodes?: readonly NodeDTO[];
  onOpenChange: (open: boolean) => void;
  onUpdated?: (updated: ProviderDTO) => void;
  onConnectionTested?: (providerId: number, state: ProviderConnectionTestState) => void;
}

export type ProviderConfigDialogProps = ProviderConfigCreateProps | ProviderConfigEditProps;

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

function CreateProviderConfigBody({
  descriptor,
  onCreated,
  onClose,
}: {
  descriptor: ProviderDescriptorDTO;
  onCreated?: (created: ProviderDTO) => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const {
    form,
    effectiveConfigValues,
    cloudflareZones,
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
  } = useCreateProviderConfigForm({ descriptor, onCreated, onClose });

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="md"
      title={t('providers.configDialogCreateTitle', { provider: descriptor.display_name })}
      description={t('providers.configDialogCreateSubtitle')}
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

        <ProviderDescriptorSummary descriptor={descriptor} />

        <form.Field name="name">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            const autoExample = `${descriptor.kind}-1`;
            return (
              <FormField
                id="add-prov-name"
                label={t('providers.fieldInstanceName')}
                optional
                optionalLabel={t('providers.fieldInstanceNameOptional')}
                helperText={t('providers.fieldInstanceNameAutoHint', { example: autoExample })}
                error={error}
              >
                <TextInput
                  id="add-prov-name"
                  monospace
                  autoComplete="off"
                  hasError={Boolean(error)}
                  placeholder={autoExample}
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

        {descriptor.fields.length > 0 ? (
          <div className="flex flex-col gap-3">
            <span className="type-header text-fg-muted">{t('providers.credentialsSectionTitle')}</span>
            <ProviderFieldsSection
              key={descriptor.kind}
              fields={descriptor.fields}
              providerKind={descriptor.kind}
              idPrefix="provider-field"
              values={effectiveConfigValues}
              errors={configErrors}
              cloudflareZones={cloudflareZones}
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

function EditProviderConfigBody({
  provider,
  descriptor,
  catalogLoading = false,
  catalogError = null,
  onRetryCatalog,
  boundNodes = [],
  onUpdated,
  onConnectionTested,
  onClose,
}: {
  provider: ProviderDTO;
  descriptor?: ProviderDescriptorDTO;
  catalogLoading?: boolean;
  catalogError?: string | null;
  onRetryCatalog?: () => void;
  boundNodes?: readonly NodeDTO[];
  onUpdated?: (updated: ProviderDTO) => void;
  onConnectionTested?: (providerId: number, state: ProviderConnectionTestState) => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const {
    form,
    effectiveConfigValues,
    cloudflareZones,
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
  } = useEditProviderForm({ provider, descriptor, onUpdated, onConnectionTested, onClose });

  const categoryLabel = provider.category === 'vm' ? t('providers.categoryVm') : t('providers.categoryDns');
  const waitingForSchema = catalogLoading && !descriptor;
  const schemaLoadFailed = Boolean(catalogError) && !catalogLoading && !descriptor;
  const schemaMissing = !catalogLoading && !catalogError && !descriptor;
  const canTestConnection = Boolean(descriptor) && !catalogLoading;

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
            disabled={isPending || !canTestConnection}
            title={schemaMissing ? t('providers.testUnsupportedTooltip') : undefined}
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
              disabled={isTesting || !isDirty || waitingForSchema}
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

        <div className="flex items-start gap-3 rounded-md border border-line-hairline bg-elevated/40 px-3.5 py-2.5">
          <ProviderLogo
            kind={provider.kind}
            category={provider.category}
            source={descriptor?.source}
            size="md"
          />
          <div className="flex min-w-0 flex-1 flex-col gap-1.5">
            <div className="flex flex-wrap items-center gap-2">
              <span className="type-meta text-fg-secondary">{t('providers.lockedKindPrefix')}</span>
              <StatusBadge
                tone={provider.category === 'vm' ? 'teal' : 'violet'}
                label={descriptor?.display_name ?? provider.kind}
                size="sm"
              />
              {descriptor?.source === 'plugin' ? (
                <StatusBadge tone="info" label={t('providers.sourcePlugin')} size="sm" />
              ) : null}
            </div>
            <span className="type-mono-sm text-fg-muted">
              {t('providers.lockedKindBoundSummary', {
                category: categoryLabel,
                count: boundNodes.length,
              })}
            </span>
            {boundNodes.length > 0 ? (
              <span translate="no" className="type-mono-sm text-fg-muted">
                {boundNodes.map((n) => n.name).join(', ')}
              </span>
            ) : null}
          </div>
        </div>

        <form.Field name="name">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField id="edit-prov-name" label={t('providers.fieldInstanceName')} required error={error}>
                <TextInput
                  id="edit-prov-name"
                  monospace
                  autoComplete="off"
                  disabled={waitingForSchema}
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

        {waitingForSchema ? (
          <div
            role="status"
            aria-busy="true"
            aria-label={t('providers.loadingSchema')}
            className="flex flex-col gap-2.5"
          >
            <Skeleton variant="text" className="w-40" />
            <Skeleton variant="card" className="h-24" />
          </div>
        ) : schemaLoadFailed ? (
          <InlineAlertBanner
            severity="error"
            title={t('providers.catalogLoadErrorTitle')}
            message={catalogError ?? t('providers.catalogLoadErrorTitle')}
            action={
              onRetryCatalog
                ? {
                    label: t('common.retry'),
                    onClick: onRetryCatalog,
                  }
                : undefined
            }
          />
        ) : schemaMissing ? (
          <InlineAlertBanner
            severity="warning"
            title={t('providers.descriptorUnavailableTitle')}
            message={t('providers.descriptorUnavailableDesc', { kind: provider.kind })}
          />
        ) : (
          <>
            {descriptor ? <ProviderDescriptorSummary descriptor={descriptor} showLogo={false} /> : null}

            {descriptor && descriptor.fields.length > 0 ? (
              <div className="flex flex-col gap-3">
                <span className="type-header text-fg-muted">{t('providers.credentialsSectionTitle')}</span>
                <ProviderFieldsSection
                  fields={descriptor.fields}
                  providerKind={provider.kind}
                  idPrefix="edit-provider-field"
                  values={effectiveConfigValues}
                  errors={configErrors}
                  configuredKeys={provider.configured_keys}
                  preserveConfiguredSecrets
                  cloudflareZones={cloudflareZones}
                  onChange={setConfigFieldValue}
                />
              </div>
            ) : (
              <p className="type-meta text-fg-muted">{t('providers.noCredentialsRequired')}</p>
            )}
          </>
        )}

        <ProviderConnectionTestStatus state={testState} />
      </form>
    </Dialog>
  );
}

export function ProviderConfigDialog(props: ProviderConfigDialogProps) {
  if (!props.open) return null;

  if (props.mode === 'create') {
    if (!props.descriptor) return null;
    return (
      <CreateProviderConfigBody
        key={props.descriptor.kind}
        descriptor={props.descriptor}
        onCreated={props.onCreated}
        onClose={() => props.onOpenChange(false)}
      />
    );
  }

  if (!props.provider) return null;
  return (
    <EditProviderConfigBody
      key={`${props.provider.id}-${props.descriptor?.kind ?? 'none'}`}
      provider={props.provider}
      descriptor={props.descriptor}
      catalogLoading={props.catalogLoading}
      catalogError={props.catalogError}
      onRetryCatalog={props.onRetryCatalog}
      boundNodes={props.boundNodes}
      onUpdated={props.onUpdated}
      onConnectionTested={props.onConnectionTested}
      onClose={() => props.onOpenChange(false)}
    />
  );
}
