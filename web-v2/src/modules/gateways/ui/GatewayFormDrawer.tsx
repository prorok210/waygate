import type { GatewayDTO } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, TextInput, Textarea } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useGatewayForm } from '../hooks/useGatewayForm';
import { IngressConfigForm } from './IngressConfigForm';
import { IngressProtocolBadge } from './IngressProtocolBadge';

export interface GatewayFormDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  editingGateway: GatewayDTO | null;
}

interface GatewayFormDrawerBodyProps {
  onOpenChange: (open: boolean) => void;
  editingGateway: GatewayDTO | null;
}

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

function GatewayFormDrawerBody({ onOpenChange, editingGateway }: GatewayFormDrawerBodyProps) {
  const { t } = useI18n();
  const {
    form,
    isEdit,
    isDirty,
    showBuilder,
    toggleBuilder,
    formError,
    clearApiError,
    isPending,
    handleGeneratedRaw,
    handleSubmit,
  } = useGatewayForm({ editingGateway, onOpenChange });

  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      size="md"
      title={
        isEdit && editingGateway
          ? t('gateways.formEditTitle', { name: editingGateway.name })
          : t('gateways.formCreateTitle')
      }
      description={isEdit ? t('gateways.formEditSubtitle') : t('gateways.formCreateSubtitle')}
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
            {isEdit ? t('gateways.saveSubmit') : t('gateways.createSubmit')}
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

        {isEdit && editingGateway ? (
          <div className="flex flex-wrap items-center gap-2 rounded-md border border-line-hairline bg-surface px-3.5 py-2.5">
            <IngressProtocolBadge protocol={editingGateway.protocol} />
            <span translate="no" className="type-mono-sm text-fg">
              {editingGateway.summary?.host ?? '—'}:{editingGateway.summary?.port ?? '—'}
            </span>
            {editingGateway.summary?.sni ? (
              <span translate="no" className="type-mono-sm text-fg-muted">
                {t('gateways.sniPrefix', { sni: editingGateway.summary.sni })}
              </span>
            ) : null}
          </div>
        ) : null}

        <form.Field name="name">
          {(field) => (
            <FormField
              id="gw-name"
              label={t('gateways.displayNameLabel')}
              optional
              optionalLabel={t('common.optional')}
              helperText={t('gateways.displayNameHelper')}
            >
              <TextInput
                id="gw-name"
                placeholder={t('gateways.displayNamePlaceholder')}
                value={field.state.value}
                onChange={(e) => {
                  field.handleChange(e.target.value);
                  clearApiError();
                }}
              />
            </FormField>
          )}
        </form.Field>

        <div className="flex items-center justify-between gap-2">
          <span className="type-header text-fg-muted">{t('gateways.ingressSectionTitle')}</span>
          <Button variant="ghost" size="sm" onClick={toggleBuilder}>
            {showBuilder ? t('gateways.hideBuilder') : t('gateways.openBuilder')}
          </Button>
        </div>

        {showBuilder ? (
          <IngressConfigForm
            initialProtocol={editingGateway?.protocol ?? 'vless'}
            onGenerateRawConfig={handleGeneratedRaw}
          />
        ) : null}

        <form.Field name="rawConfig">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField
                id="gw-raw-config"
                label={isEdit ? t('gateways.rawConfigEditLabel') : t('gateways.rawConfigLabel')}
                required={!isEdit}
                optional={isEdit}
                optionalLabel={t('common.optional')}
                helperText={t('gateways.rawConfigHelper')}
                error={error}
              >
                <Textarea
                  id="gw-raw-config"
                  monospace
                  rows={5}
                  spellCheck={false}
                  hasError={Boolean(error)}
                  placeholder={
                    isEdit ? t('gateways.rawConfigEditPlaceholder') : t('gateways.rawConfigPlaceholder')
                  }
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
      </form>
    </Dialog>
  );
}

export function GatewayFormDrawer({ open, onOpenChange, editingGateway }: GatewayFormDrawerProps) {
  if (!open) return null;
  return (
    <GatewayFormDrawerBody
      key={editingGateway ? `edit-${editingGateway.id}` : 'create'}
      onOpenChange={onOpenChange}
      editingGateway={editingGateway}
    />
  );
}
