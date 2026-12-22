import { useId, useMemo, useState } from 'react';
import type { Schemas } from '@/api/types';
import { Button, Drawer, FormField, InlineAlertBanner, Select, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { stableJson } from '../../model/configSyntax';
import type {
  TransitInboundCoreKind,
  TransitInboundDraft,
  TransitInboundProtocol,
  TransitInboundTransport,
} from '../../model/transitInboundsModel';
import { validateTransitInboundDraft } from '../../model/transitInboundsValidation';
import { UnsignedIntInput } from './NumericFieldInput';
import { TransitInboundDrawerFields } from './TransitInboundDrawerFields';

export interface TransitInboundDrawerProps {
  open: boolean;
  mode: 'create' | 'edit';
  coreKind: TransitInboundCoreKind;
  tagLocked: boolean;
  initialDraft: TransitInboundDraft;
  editingIndex?: number;
  boundChains: readonly Schemas['ChainDTO'][];
  coreConfig: Record<string, unknown>;
  node?: Schemas['NodeDTO'];
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
  onOpenChange: (open: boolean) => void;
  onApplyDraft: (draft: TransitInboundDraft) => void;
}

export function TransitInboundDrawer({
  open,
  mode,
  coreKind,
  tagLocked,
  initialDraft,
  editingIndex,
  boundChains,
  coreConfig,
  node,
  dnsZones,
  onOpenChange,
  onApplyDraft,
}: TransitInboundDrawerProps) {
  const { t } = useI18n();
  const idPrefix = useId();
  const [draft, setDraft] = useState<TransitInboundDraft>(initialDraft);
  const [submitted, setSubmitted] = useState(false);

  const isDirty = useMemo(() => stableJson(draft) !== stableJson(initialDraft), [draft, initialDraft]);
  const rawErrors = useMemo(
    () => validateTransitInboundDraft({ draft, coreConfig, coreKind, node, dnsZones, editingIndex, t }),
    [draft, coreConfig, coreKind, node, dnsZones, editingIndex, t],
  );
  const visibleErrors = submitted ? rawErrors : {};
  const hasErrors = Object.values(rawErrors).some(Boolean);

  const handleApply = () => {
    setSubmitted(true);
    if (hasErrors) return;
    onApplyDraft(draft);
  };

  const transportOptions =
    coreKind === 'xray'
      ? [
          { value: 'vision', label: 'VLESS Vision (TCP)' },
          { value: 'ws', label: 'WebSocket' },
          { value: 'grpc', label: 'gRPC' },
          { value: 'xhttp', label: 'XHTTP' },
          { value: 'httpupgrade', label: 'HTTPUpgrade' },
        ]
      : [
          { value: 'vision', label: 'VLESS Vision (TCP)' },
          { value: 'ws', label: 'WebSocket' },
          { value: 'grpc', label: 'gRPC' },
        ];

  const isAnytls = coreKind === 'singbox' && draft.protocol === 'anytls';
  const showDisableBoundWarn = !draft.enabled && boundChains.length > 0;

  return (
    <Drawer
      open={open}
      onOpenChange={onOpenChange}
      width={560}
      title={
        mode === 'create'
          ? t('transitInbounds.drawerCreateTitle')
          : t('transitInbounds.drawerEditTitle', { tag: draft.tag || initialDraft.tag })
      }
      subtitle={t('transitInbounds.drawerSubtitle')}
      dirty={isDirty}
      dirtyMessage={t('cores.xrayForm.inboundsDrawerDiscardMessage')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('common.dialog.closeAria')}
      footer={({ requestClose }) => (
        <div className="flex items-center justify-end gap-2">
          <Button variant="ghost" size="sm" onClick={requestClose}>
            {t('transitInbounds.cancelBtn')}
          </Button>
          <Button
            variant="primary"
            size="sm"
            data-testid="transit-inbound-drawer-apply-btn"
            onClick={handleApply}
          >
            {t('transitInbounds.applyBtn')}
          </Button>
        </div>
      )}
    >
      <div data-testid="transit-inbound-drawer-form" className="flex flex-col gap-4">
        {showDisableBoundWarn ? (
          <InlineAlertBanner
            severity="warning"
            message={t('transitInbounds.deleteBlockedTooltip', {
              chains: boundChains.map((c) => c.name).join(', '),
            })}
          />
        ) : null}

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField
            id={`${idPrefix}-tag`}
            label={t('transitInbounds.tagLabel')}
            required
            helperText={tagLocked ? t('transitInbounds.tagLockedHint') : undefined}
            error={visibleErrors.tag}
          >
            <TextInput
              id={`${idPrefix}-tag`}
              data-testid="transit-inbound-tag-input"
              monospace
              disabled={tagLocked}
              hasError={Boolean(visibleErrors.tag)}
              placeholder={t('transitInbounds.tagPlaceholder')}
              value={draft.tag}
              onChange={(e) => setDraft((p) => ({ ...p, tag: e.target.value.toLowerCase() }))}
            />
          </FormField>

          <FormField
            id={`${idPrefix}-label`}
            label={t('transitInbounds.labelLabel')}
            optional
            optionalLabel={t('common.optional')}
          >
            <TextInput
              id={`${idPrefix}-label`}
              placeholder={t('transitInbounds.labelPlaceholder')}
              value={draft.label}
              onChange={(e) => setDraft((p) => ({ ...p, label: e.target.value }))}
            />
          </FormField>

          <FormField
            id={`${idPrefix}-port`}
            label={t('transitInbounds.portLabel')}
            required
            error={visibleErrors.port}
          >
            <UnsignedIntInput
              id={`${idPrefix}-port`}
              data-testid="transit-inbound-port-input"
              maxLength={5}
              hasError={Boolean(visibleErrors.port)}
              value={draft.port}
              onValueChange={(digits) => setDraft((p) => ({ ...p, port: digits }))}
            />
          </FormField>

          {coreKind === 'singbox' ? (
            <FormField id={`${idPrefix}-protocol`} label={t('transitInbounds.protocolLabel')}>
              <Select
                id={`${idPrefix}-protocol`}
                data-testid="transit-inbound-protocol-select"
                value={draft.protocol}
                onValueChange={(val) => {
                  const nextProto: TransitInboundProtocol = val === 'anytls' ? 'anytls' : 'vless';
                  setDraft((p) => ({
                    ...p,
                    protocol: nextProto,
                    security_mode: nextProto === 'anytls' ? 'tls' : p.security_mode,
                  }));
                }}
                options={[
                  { value: 'vless', label: t('transitInbounds.protocolVless') },
                  { value: 'anytls', label: t('transitInbounds.protocolAnytls') },
                ]}
              />
            </FormField>
          ) : null}

          {!isAnytls ? (
            <FormField
              id={`${idPrefix}-transport`}
              label={t('transitInbounds.transportLabel')}
              error={visibleErrors.transport}
            >
              <Select
                id={`${idPrefix}-transport`}
                value={draft.transport}
                onValueChange={(val) =>
                  setDraft((p) => ({ ...p, transport: val as TransitInboundTransport }))
                }
                options={transportOptions}
              />
            </FormField>
          ) : null}

          <FormField id={`${idPrefix}-security`} label={t('transitInbounds.securityLabel')}>
            <Select
              id={`${idPrefix}-security`}
              disabled={isAnytls}
              value={isAnytls ? 'tls' : draft.security_mode}
              onValueChange={(val) =>
                setDraft((p) => ({ ...p, security_mode: val as Schemas['XraySecurityMode'] }))
              }
              options={
                isAnytls
                  ? [{ value: 'tls', label: t('cores.xrayForm.securityModeTls') }]
                  : [
                      { value: 'reality', label: t('cores.xrayForm.securityModeReality') },
                      { value: 'tls', label: t('cores.xrayForm.securityModeTls') },
                      { value: 'none', label: t('cores.xrayForm.securityModeNone') },
                    ]
              }
            />
          </FormField>

          <div className="flex items-end pb-1">
            <label className="inline-flex cursor-pointer items-center gap-2">
              <Switch
                checked={draft.enabled}
                onCheckedChange={(checked) => setDraft((p) => ({ ...p, enabled: checked }))}
                aria-label={t('transitInbounds.enabledLabel')}
                data-testid="transit-inbound-enabled-switch"
              />
              <span className="type-meta text-fg">{t('transitInbounds.enabledLabel')}</span>
            </label>
          </div>
        </div>

        {isAnytls ? (
          <InlineAlertBanner severity="info" message={t('transitInbounds.anytlsTlsOnlyHint')} />
        ) : null}

        <TransitInboundDrawerFields
          idPrefix={idPrefix}
          coreKind={coreKind}
          coreConfig={coreConfig}
          draft={draft}
          visibleErrors={visibleErrors}
          node={node}
          setDraft={setDraft}
        />
      </div>
    </Drawer>
  );
}
