import { useId, useMemo, useState } from 'react';
import type { ChainDTO, NodeDTO, ProviderDTO, ProviderZoneDTO, SingboxInboundConfig } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, Drawer, FormField, InlineAlertBanner, Pill, Select, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { stableJson } from '../../model/configSyntax';
import {
  type SingboxInboundDraft,
  switchSingboxDraftProtocol,
  validateSingboxInboundDraft,
} from '../../model/singboxInboundDraft';
import type { SingboxProtocol } from '../../model/singboxModel';
import { getProtocolToneClass } from '../../model/transportTone';
import { UnsignedIntInput } from './NumericFieldInput';
import { SingboxInboundProtocolFields } from './SingboxInboundProtocolFields';
import { SingboxInboundSecurityFields } from './SingboxInboundSecurityFields';

export interface SingboxClientInboundDrawerProps {
  open: boolean;
  mode: 'create' | 'edit';
  tagLocked: boolean;
  initialDraft: SingboxInboundDraft;
  editingIndex?: number;
  existingInbounds: readonly SingboxInboundConfig[];
  transitPort: number;
  boundChains: readonly ChainDTO[];
  node?: NodeDTO;
  dnsProvider?: Pick<ProviderDTO, 'id' | 'name' | 'kind'>;
  dnsZones?: readonly ProviderZoneDTO[];
  dnsZonesError?: string | null;
  onOpenChange: (open: boolean) => void;
  onApplyDraft: (draft: SingboxInboundDraft) => void;
}

export function SingboxClientInboundDrawer({
  open,
  mode,
  tagLocked,
  initialDraft,
  editingIndex,
  existingInbounds,
  transitPort,
  boundChains,
  node,
  dnsProvider,
  dnsZones,
  dnsZonesError,
  onOpenChange,
  onApplyDraft,
}: SingboxClientInboundDrawerProps) {
  const { t } = useI18n();
  const idPrefix = useId();
  const [draft, setDraft] = useState<SingboxInboundDraft>(initialDraft);
  const [touched, setTouched] = useState({ tag: false, port: false });
  const [submitted, setSubmitted] = useState(false);

  const isDirty = useMemo(() => stableJson(draft) !== stableJson(initialDraft), [draft, initialDraft]);
  const rawErrors = useMemo(
    () =>
      validateSingboxInboundDraft({
        draft,
        existingInbounds,
        transitPort,
        editingIndex,
        node,
        dnsZones,
        t,
      }),
    [draft, existingInbounds, transitPort, editingIndex, node, dnsZones, t],
  );
  const visibleErrors = submitted ? rawErrors : {};
  const hasErrors = Object.values(rawErrors).some(Boolean);

  const handleApply = () => {
    setSubmitted(true);
    if (hasErrors) return;
    onApplyDraft(draft);
  };

  const title =
    mode === 'create'
      ? t('cores.singboxForm.drawerCreateTitle')
      : t('cores.singboxForm.drawerEditTitle', { tag: draft.tag || initialDraft.tag });

  const boundNames = boundChains.map((c) => c.name).join(', ');
  const showDisableBoundWarn = !draft.enabled && boundChains.length > 0;

  return (
    <Drawer
      open={open}
      onOpenChange={onOpenChange}
      width={560}
      title={title}
      subtitle={t('cores.singboxForm.drawerSubtitle')}
      dirty={isDirty}
      dirtyMessage={t('cores.xrayForm.inboundsDrawerDiscardMessage')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('common.dialog.closeAria')}
      footer={({ requestClose }) => (
        <div className="flex items-center justify-end gap-2">
          <Button variant="ghost" size="sm" onClick={requestClose}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="primary"
            size="sm"
            data-testid="singbox-inbound-drawer-apply-btn"
            onClick={handleApply}
          >
            {mode === 'create'
              ? t('cores.xrayForm.inboundsDrawerAddCta')
              : t('cores.xrayForm.inboundsDrawerApplyCta')}
          </Button>
        </div>
      )}
    >
      <div data-testid="singbox-inbound-drawer-form" className="flex flex-col gap-5">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField
            id={`${idPrefix}-tag`}
            label={t('cores.xrayForm.inboundsFieldTag')}
            required
            helperText={
              tagLocked
                ? t('cores.xrayForm.inboundsFieldTagLockedHelper')
                : t('cores.xrayForm.inboundsFieldTagHelper')
            }
            error={visibleErrors.tag}
          >
            <TextInput
              id={`${idPrefix}-tag`}
              monospace
              disabled={tagLocked}
              hasError={Boolean(visibleErrors.tag)}
              placeholder={t('cores.xrayForm.inboundsFieldTagPlaceholder')}
              value={draft.tag}
              onChange={(e) => {
                setTouched((prev) => ({ ...prev, tag: true }));
                setDraft((p) => ({ ...p, tag: e.target.value.toLowerCase() }));
              }}
            />
          </FormField>

          <FormField
            id={`${idPrefix}-label`}
            label={t('cores.xrayForm.inboundsFieldLabel')}
            optional
            optionalLabel={t('common.optional')}
          >
            <TextInput
              id={`${idPrefix}-label`}
              placeholder={t('cores.xrayForm.inboundsFieldLabelPlaceholder')}
              value={draft.label}
              onChange={(e) => setDraft((p) => ({ ...p, label: e.target.value }))}
            />
          </FormField>

          {mode === 'create' ? (
            <FormField id={`${idPrefix}-protocol`} label={t('cores.singboxForm.protocolLabel')}>
              <Select
                id={`${idPrefix}-protocol`}
                aria-label={t('cores.singboxForm.protocolSelectAria')}
                value={draft.protocol}
                onValueChange={(nextProtocol) =>
                  setDraft((prev) =>
                    switchSingboxDraftProtocol(
                      prev,
                      nextProtocol as SingboxProtocol,
                      existingInbounds,
                      touched,
                    ),
                  )
                }
                options={[
                  { value: 'hysteria2', label: 'Hysteria2' },
                  { value: 'tuic', label: 'TUIC v5' },
                  { value: 'anytls', label: 'AnyTLS' },
                  { value: 'vless', label: 'VLESS' },
                ]}
              />
            </FormField>
          ) : (
            <FormField
              id={`${idPrefix}-protocol-locked`}
              label={t('cores.singboxForm.protocolLabel')}
              helperText={t('cores.singboxForm.drawerProtocolLockedHint')}
            >
              <div
                id={`${idPrefix}-protocol-locked`}
                className="flex h-10 items-center rounded-md border border-line-hairline bg-input/40 px-3"
              >
                <Pill
                  size="sm"
                  translate="no"
                  data-testid="singbox-inbound-protocol-locked"
                  className={cn('mono border-transparent', getProtocolToneClass(draft.protocol))}
                >
                  {draft.protocol}
                </Pill>
              </div>
            </FormField>
          )}

          <FormField
            id={`${idPrefix}-port`}
            label={t('cores.xrayForm.inboundsFieldPort')}
            required
            helperText={t('cores.xrayForm.inboundsFieldPortHelper')}
            error={visibleErrors.port}
          >
            <UnsignedIntInput
              id={`${idPrefix}-port`}
              maxLength={5}
              hasError={Boolean(visibleErrors.port)}
              placeholder="8443"
              value={draft.port}
              onValueChange={(port) => {
                setTouched((prev) => ({ ...prev, port: true }));
                setDraft((p) => ({ ...p, port }));
              }}
            />
          </FormField>
        </div>

        <SingboxInboundProtocolFields
          idPrefix={`${idPrefix}-proto`}
          draft={draft}
          errors={visibleErrors}
          onChange={setDraft}
        />

        <div className="border-t border-line-divider pt-4">
          <SingboxInboundSecurityFields
            idPrefix={`${idPrefix}-sec`}
            draft={draft}
            errors={visibleErrors}
            node={node}
            dnsProvider={dnsProvider}
            dnsZones={dnsZones}
            dnsZonesError={dnsZonesError}
            onChange={setDraft}
          />
        </div>

        <div className="flex flex-col gap-3 border-t border-line-divider pt-4">
          <div className="flex items-center justify-between gap-4 rounded-md border border-line-hairline bg-input/50 px-3.5 py-2.5">
            <div className="flex flex-col gap-0.5">
              <label
                htmlFor={`${idPrefix}-enabled`}
                className="cursor-pointer text-[0.8125rem] font-medium text-fg"
              >
                {t('cores.xrayForm.inboundsFieldEnabled')}
              </label>
              <span className="type-meta text-fg-muted">{t('cores.xrayForm.inboundsFieldEnabledDesc')}</span>
            </div>
            <Switch
              id={`${idPrefix}-enabled`}
              aria-label={t('cores.xrayForm.inboundsFieldEnabled')}
              checked={draft.enabled}
              onCheckedChange={(enabled) => setDraft((p) => ({ ...p, enabled }))}
            />
          </div>

          {showDisableBoundWarn ? (
            <InlineAlertBanner
              severity="warning"
              message={t('cores.xrayForm.inboundsDisableBoundWarn', { chains: boundNames })}
            />
          ) : null}
        </div>
      </div>
    </Drawer>
  );
}
