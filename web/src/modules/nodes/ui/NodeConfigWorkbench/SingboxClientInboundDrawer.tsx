import { useId, useMemo, useState } from 'react';
import type { ChainDTO, NodeDTO, SingboxInboundConfig } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, Drawer, FormField, InlineAlertBanner, Pill, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { stableJson } from '../../model/configSyntax';
import {
  type SingboxInboundDraft,
  switchSingboxDraftProtocol,
  validateSingboxInboundDraft,
} from '../../model/singboxInboundDraft';
import { type SingboxProtocol, isSingboxInboundUDP } from '../../model/singboxModel';
import { getProtocolToneClass } from '../../model/transportTone';
import { UnsignedIntInput } from './NumericFieldInput';
import { OptionCardGroup, type OptionCardItem } from './OptionCardGroup';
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
        t,
      }),
    [draft, existingInbounds, transitPort, editingIndex, t],
  );
  const visibleErrors = submitted ? rawErrors : {};
  const hasErrors = Object.values(rawErrors).some(Boolean);

  const handleApply = () => {
    setSubmitted(true);
    if (hasErrors) return;
    onApplyDraft(draft);
  };

  const protocolOptions: readonly OptionCardItem<SingboxProtocol>[] = [
    { value: 'hysteria2', label: 'Hysteria2', description: t('cores.singboxForm.protocolHy2Desc') },
    { value: 'tuic', label: 'TUIC v5', description: t('cores.singboxForm.protocolTuicDesc') },
    { value: 'anytls', label: 'AnyTLS', description: t('cores.singboxForm.protocolAnytlsDesc') },
    { value: 'vless', label: 'VLESS', description: t('cores.singboxForm.protocolVlessDesc') },
  ];

  const title =
    mode === 'create'
      ? t('cores.singboxForm.drawerCreateTitle')
      : t('cores.singboxForm.drawerEditTitle', { tag: draft.tag || initialDraft.tag });

  const boundNames = boundChains.map((c) => c.name).join(', ');
  const showDisableBoundWarn = !draft.enabled && boundChains.length > 0;
  const isTcp = !isSingboxInboundUDP(draft.protocol);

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
        {mode === 'create' ? (
          <div className="flex flex-col gap-1.5">
            <span className="type-table text-fg">{t('cores.singboxForm.protocolLabel')}</span>
            <OptionCardGroup<SingboxProtocol>
              aria-label={t('cores.singboxForm.protocolSelectAria')}
              columns={2}
              value={draft.protocol}
              onValueChange={(nextProtocol) =>
                setDraft((prev) => switchSingboxDraftProtocol(prev, nextProtocol, existingInbounds, touched))
              }
              options={protocolOptions}
            />
          </div>
        ) : (
          <div className="flex items-center justify-between gap-3 rounded-md border border-line-hairline bg-input/40 px-3.5 py-2.5">
            <div className="flex flex-col gap-0.5">
              <span className="type-table text-fg">{t('cores.singboxForm.protocolLabel')}</span>
              <span className="type-meta text-fg-muted">
                {t('cores.singboxForm.drawerProtocolLockedHint')}
              </span>
            </div>
            <Pill
              size="sm"
              translate="no"
              data-testid="singbox-inbound-protocol-locked"
              className={cn('mono border-transparent', getProtocolToneClass(draft.protocol))}
            >
              {draft.protocol}
            </Pill>
          </div>
        )}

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

          <FormField
            id={`${idPrefix}-port`}
            label={t('cores.xrayForm.inboundsFieldPort')}
            required
            error={visibleErrors.port}
          >
            <UnsignedIntInput
              id={`${idPrefix}-port`}
              maxLength={5}
              hasError={Boolean(visibleErrors.port)}
              value={draft.port}
              onValueChange={(port) => {
                setTouched((prev) => ({ ...prev, port: true }));
                setDraft((p) => ({ ...p, port }));
              }}
            />
          </FormField>

          <FormField
            id={`${idPrefix}-listen`}
            label={t('cores.singboxForm.listenLabel')}
            optional
            optionalLabel={t('common.optional')}
            helperText={t('cores.singboxForm.listenHelper')}
            error={visibleErrors.listen}
          >
            <TextInput
              id={`${idPrefix}-listen`}
              monospace
              hasError={Boolean(visibleErrors.listen)}
              placeholder={t('cores.singboxForm.listenPlaceholder')}
              value={draft.listen}
              onChange={(e) => setDraft((p) => ({ ...p, listen: e.target.value }))}
            />
          </FormField>
        </div>

        <div className="flex flex-wrap items-center gap-6">
          <div className="flex items-center gap-2.5">
            <Switch
              id={`${idPrefix}-enabled`}
              aria-label={t('cores.singboxForm.inboundEnabledLabel')}
              checked={draft.enabled}
              onCheckedChange={(enabled) => setDraft((p) => ({ ...p, enabled }))}
            />
            <label htmlFor={`${idPrefix}-enabled`} className="cursor-pointer text-[0.8125rem] text-fg">
              {t('cores.singboxForm.inboundEnabledLabel')}
            </label>
          </div>

          {isTcp ? (
            <div className="flex items-center gap-2.5">
              <Switch
                id={`${idPrefix}-accept-proxy`}
                aria-label={t('cores.singboxForm.acceptProxyProtocolLabel')}
                checked={draft.accept_proxy_protocol}
                onCheckedChange={(accept_proxy_protocol) =>
                  setDraft((p) => ({ ...p, accept_proxy_protocol }))
                }
              />
              <label htmlFor={`${idPrefix}-accept-proxy`} className="cursor-pointer text-[0.8125rem] text-fg">
                {t('cores.singboxForm.acceptProxyProtocolLabel')}
              </label>
            </div>
          ) : null}
        </div>

        {showDisableBoundWarn ? (
          <InlineAlertBanner
            severity="warning"
            message={t('cores.xrayForm.inboundsDisableBoundWarn', { chains: boundNames })}
          />
        ) : null}

        <SingboxInboundProtocolFields
          idPrefix={`${idPrefix}-proto`}
          draft={draft}
          errors={visibleErrors}
          onChange={setDraft}
        />

        <SingboxInboundSecurityFields
          idPrefix={`${idPrefix}-sec`}
          draft={draft}
          errors={visibleErrors}
          node={node}
          onChange={setDraft}
        />
      </div>
    </Drawer>
  );
}
