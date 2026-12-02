import { useState } from 'react';
import type { GatewayDTO, UpstreamProtocol } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, TextInput, Textarea, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useSaveGatewayMutation } from '../hooks/useGatewayMutations';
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

function GatewayFormDrawerBody({ onOpenChange, editingGateway }: GatewayFormDrawerBodyProps) {
  const { t } = useI18n();
  const { toast } = useToast();

  const isEdit = editingGateway !== null;
  const [name, setName] = useState(editingGateway?.name ?? '');
  const [rawConfig, setRawConfig] = useState('');
  const [showBuilder, setShowBuilder] = useState(!editingGateway);
  const [formError, setFormError] = useState<string | null>(null);

  const isDirty = isEdit
    ? name.trim() !== (editingGateway?.name ?? '') || rawConfig.trim().length > 0
    : name.trim().length > 0 || rawConfig.trim().length > 0;

  const saveMutation = useSaveGatewayMutation({
    onSuccess: (gw) => {
      toast({
        severity: 'success',
        title: isEdit
          ? t('gateways.toastUpdated', { name: gw.name })
          : t('gateways.toastCreated', { name: gw.name }),
        description: `${gw.protocol.toUpperCase()} · ${gw.summary?.host ?? ''}:${gw.summary?.port ?? ''}`,
      });
      onOpenChange(false);
    },
    onError: (msg) => {
      setFormError(msg);
    },
  });

  const handleSubmit = () => {
    if (!isEdit && !rawConfig.trim()) {
      setFormError(t('gateways.errRawRequired'));
      return;
    }
    if (isEdit && !name.trim() && !rawConfig.trim()) {
      setFormError(t('gateways.errEditRequired'));
      return;
    }
    setFormError(null);
    if (isEdit && editingGateway) {
      saveMutation.mutate({
        id: editingGateway.id,
        patch: {
          name: name.trim() || undefined,
          raw_config: rawConfig.trim() || undefined,
        },
      });
      return;
    }
    saveMutation.mutate({
      create: {
        name: name.trim() || undefined,
        raw_config: rawConfig.trim(),
      },
    });
  };

  const handleGeneratedRaw = (raw: string, protocol: UpstreamProtocol) => {
    setRawConfig(raw);
    setFormError(null);
    toast({
      severity: 'info',
      title: t('gateways.toastBuiltConfig', { protocol: protocol.toUpperCase() }),
      description: t('gateways.toastBuiltConfigDesc'),
    });
  };

  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      size="md"
      title={
        isEdit ? t('gateways.formEditTitle', { name: editingGateway.name }) : t('gateways.formCreateTitle')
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
          <Button variant="primary" size="md" loading={saveMutation.isPending} onClick={handleSubmit}>
            {isEdit ? t('gateways.saveSubmit') : t('gateways.createSubmit')}
          </Button>
        </>
      )}
    >
      <div className="flex flex-col gap-4">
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
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </FormField>

        <div className="flex items-center justify-between gap-2">
          <span className="type-header text-fg-muted">{t('gateways.ingressSectionTitle')}</span>
          <Button variant="ghost" size="sm" onClick={() => setShowBuilder((prev) => !prev)}>
            {showBuilder ? t('gateways.hideBuilder') : t('gateways.openBuilder')}
          </Button>
        </div>

        {showBuilder ? (
          <IngressConfigForm
            initialProtocol={editingGateway?.protocol ?? 'vless'}
            onGenerateRawConfig={handleGeneratedRaw}
          />
        ) : null}

        <FormField
          id="gw-raw-config"
          label={isEdit ? t('gateways.rawConfigEditLabel') : t('gateways.rawConfigLabel')}
          required={!isEdit}
          optional={isEdit}
          optionalLabel={t('common.optional')}
          helperText={t('gateways.rawConfigHelper')}
        >
          <Textarea
            id="gw-raw-config"
            monospace
            rows={5}
            spellCheck={false}
            placeholder={isEdit ? t('gateways.rawConfigEditPlaceholder') : t('gateways.rawConfigPlaceholder')}
            value={rawConfig}
            onChange={(e) => {
              setRawConfig(e.target.value);
              if (formError) setFormError(null);
            }}
          />
        </FormField>
      </div>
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
