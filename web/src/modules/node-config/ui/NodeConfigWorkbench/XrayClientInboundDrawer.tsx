import { useId, useMemo, useState } from 'react';
import type { Schemas } from '@/api/types';
import { Button, Drawer, FormField, InlineAlertBanner, Select, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { InboundAcceptProxyMode, XrayClientInboundDraft } from '../../model/clientInboundsModel';
import { validateInboundDraft } from '../../model/clientInboundsValidation';
import { stableJson } from '../../model/configSyntax';
import { validatePrimaryInboundDraft } from '../../model/primaryInboundModel';
import { RangeTextInput, UnsignedIntInput } from './NumericFieldInput';
import { XrayInboundSecurityFields } from './XrayInboundSecurityFields';

export interface XrayClientInboundDrawerProps {
  open: boolean;
  mode: 'primary' | 'create' | 'edit';
  tagLocked: boolean;
  initialDraft: XrayClientInboundDraft;
  editingIndex?: number;
  boundChains: readonly Schemas['ChainDTO'][];
  coreConfig: Record<string, unknown>;
  node?: Schemas['NodeDTO'];
  dnsProvider?: Pick<Schemas['ProviderDTO'], 'id' | 'name' | 'kind'>;
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
  dnsZonesError?: string | null;
  nodes?: readonly Schemas['NodeDTO'][];
  onOpenChange: (open: boolean) => void;
  onApplyDraft: (draft: XrayClientInboundDraft) => void;
}

export function XrayClientInboundDrawer({
  open,
  mode,
  tagLocked,
  initialDraft,
  editingIndex,
  boundChains,
  coreConfig,
  node,
  dnsProvider,
  dnsZones,
  dnsZonesError,
  nodes,
  onOpenChange,
  onApplyDraft,
}: XrayClientInboundDrawerProps) {
  const { t } = useI18n();
  const idPrefix = useId();
  const [draft, setDraft] = useState<XrayClientInboundDraft>(initialDraft);
  const [submitted, setSubmitted] = useState(false);

  const isPrimary = mode === 'primary';
  const isDirty = useMemo(() => stableJson(draft) !== stableJson(initialDraft), [draft, initialDraft]);

  const rawErrors = useMemo(
    () =>
      isPrimary
        ? validatePrimaryInboundDraft({ draft, coreConfig, node, dnsZones, t })
        : validateInboundDraft({ draft, coreConfig, node, dnsZones, editingIndex, t }),
    [isPrimary, draft, coreConfig, node, dnsZones, editingIndex, t],
  );
  const visibleErrors = submitted ? rawErrors : {};
  const hasErrors = Object.values(rawErrors).some(Boolean);

  const handleApply = () => {
    setSubmitted(true);
    if (hasErrors) return;
    onApplyDraft(draft);
  };

  const title = isPrimary
    ? t('cores.xrayForm.inboundsDrawerPrimaryTitle')
    : mode === 'create'
      ? t('cores.xrayForm.inboundsDrawerCreateTitle')
      : t('cores.xrayForm.inboundsDrawerEditTitle', { tag: draft.tag || initialDraft.tag });

  const subtitle = isPrimary
    ? t('cores.xrayForm.inboundsDrawerPrimarySubtitle')
    : t('cores.xrayForm.inboundsDrawerSubtitle');

  const boundNames = boundChains.map((c) => c.name).join(', ');
  const showDisableBoundWarn = !isPrimary && !draft.enabled && boundChains.length > 0;

  return (
    <Drawer
      open={open}
      onOpenChange={onOpenChange}
      width={560}
      title={title}
      subtitle={subtitle}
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
            data-testid="xray-inbound-drawer-apply-btn"
            onClick={handleApply}
          >
            {mode === 'create'
              ? t('cores.xrayForm.inboundsDrawerAddCta')
              : t('cores.xrayForm.inboundsDrawerApplyCta')}
          </Button>
        </div>
      )}
    >
      <div data-testid="xray-inbound-drawer-form" className="flex flex-col gap-5">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {!isPrimary ? (
            <>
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
                  onChange={(e) => setDraft((p) => ({ ...p, tag: e.target.value.toLowerCase() }))}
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
            </>
          ) : null}

          <FormField
            id={`${idPrefix}-transport`}
            label={t('cores.xrayForm.clientTransport')}
            error={visibleErrors.transport}
          >
            <Select
              id={`${idPrefix}-transport`}
              hasError={Boolean(visibleErrors.transport)}
              value={draft.transport}
              onChange={(e) => {
                const nextTransport = e.target.value as Schemas['ClientTransport'];
                setDraft((p) => ({
                  ...p,
                  transport: nextTransport,
                  xhttp_download:
                    nextTransport !== 'xhttp' && p.xhttp_download.enabled
                      ? { ...p.xhttp_download, enabled: false }
                      : p.xhttp_download,
                }));
              }}
            >
              <option value="xhttp">XHTTP</option>
              <option value="vision">VLESS Vision (TCP)</option>
              <option value="ws">WebSocket</option>
              <option value="grpc">gRPC</option>
              <option value="httpupgrade">HTTPUpgrade</option>
            </Select>
          </FormField>

          <FormField
            id={`${idPrefix}-port`}
            label={isPrimary ? t('cores.xrayForm.directPort') : t('cores.xrayForm.inboundsFieldPort')}
            required
            helperText={
              isPrimary
                ? t('cores.xrayForm.inboundsPrimaryDirectPortHint')
                : t('cores.xrayForm.inboundsFieldPortHelper')
            }
            error={visibleErrors.port}
          >
            <UnsignedIntInput
              id={`${idPrefix}-port`}
              maxLength={5}
              hasError={Boolean(visibleErrors.port)}
              placeholder={isPrimary ? '8443' : '2443'}
              value={draft.port}
              onValueChange={(port) => setDraft((p) => ({ ...p, port }))}
            />
          </FormField>
        </div>

        {draft.security_mode === 'none' && draft.transport === 'vision' ? (
          <InlineAlertBanner severity="error" message={t('cores.xrayForm.noneVisionIncompatibleBanner')} />
        ) : null}

        {draft.transport === 'xhttp' ? (
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField id={`${idPrefix}-xhttp-path`} label={t('cores.xrayForm.xhttpPath')}>
              <TextInput
                id={`${idPrefix}-xhttp-path`}
                monospace
                placeholder="/xhttp"
                value={draft.xhttp_path}
                onChange={(e) => setDraft((p) => ({ ...p, xhttp_path: e.target.value }))}
              />
            </FormField>

            <FormField id={`${idPrefix}-xhttp-mode`} label={t('cores.xrayForm.xhttpMode')}>
              <Select
                id={`${idPrefix}-xhttp-mode`}
                value={draft.xhttp_mode}
                onChange={(e) =>
                  setDraft((p) => ({
                    ...p,
                    xhttp_mode: e.target.value as '' | 'auto' | 'packet-up' | 'stream-up' | 'stream-one',
                  }))
                }
              >
                {!isPrimary ? <option value="">stream-one ({t('nodes.coreTab.defaultValue')})</option> : null}
                <option value="auto">{t('cores.xrayForm.modeAuto')}</option>
                <option value="packet-up">packet-up</option>
                <option value="stream-up">stream-up</option>
                <option value="stream-one">stream-one</option>
              </Select>
            </FormField>

            <FormField id={`${idPrefix}-xhttp-host`} label={t('cores.xrayForm.xhttpHost')}>
              <TextInput
                id={`${idPrefix}-xhttp-host`}
                monospace
                placeholder={t('cores.xrayForm.xhttpHostPlaceholder')}
                value={draft.xhttp_host}
                onChange={(e) => setDraft((p) => ({ ...p, xhttp_host: e.target.value }))}
              />
            </FormField>

            <FormField
              id={`${idPrefix}-x-padding`}
              label={t('cores.xrayForm.xPaddingBytes')}
              error={visibleErrors.x_padding_bytes}
            >
              <RangeTextInput
                id={`${idPrefix}-x-padding`}
                maxLength={15}
                hasError={Boolean(visibleErrors.x_padding_bytes)}
                placeholder="100-1000"
                value={draft.x_padding_bytes}
                onValueChange={(x_padding_bytes) => setDraft((p) => ({ ...p, x_padding_bytes }))}
              />
            </FormField>
          </div>
        ) : null}

        {draft.transport === 'ws' ? (
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField id={`${idPrefix}-ws-path`} label={t('cores.xrayForm.wsPath')}>
              <TextInput
                id={`${idPrefix}-ws-path`}
                monospace
                placeholder="/ws"
                value={draft.ws_path}
                onChange={(e) => setDraft((p) => ({ ...p, ws_path: e.target.value }))}
              />
            </FormField>
            <FormField id={`${idPrefix}-ws-host`} label={t('cores.xrayForm.wsHost')}>
              <TextInput
                id={`${idPrefix}-ws-host`}
                monospace
                placeholder="ws.example.com"
                value={draft.ws_host}
                onChange={(e) => setDraft((p) => ({ ...p, ws_host: e.target.value }))}
              />
            </FormField>
          </div>
        ) : null}

        {draft.transport === 'grpc' ? (
          <FormField id={`${idPrefix}-grpc-service`} label={t('cores.xrayForm.grpcServiceName')}>
            <TextInput
              id={`${idPrefix}-grpc-service`}
              monospace
              placeholder="waygate"
              value={draft.grpc_service_name}
              onChange={(e) => setDraft((p) => ({ ...p, grpc_service_name: e.target.value }))}
            />
          </FormField>
        ) : null}

        {draft.transport === 'httpupgrade' ? (
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField id={`${idPrefix}-hu-path`} label={t('cores.xrayForm.httpupgradePath')}>
              <TextInput
                id={`${idPrefix}-hu-path`}
                monospace
                placeholder="/httpupgrade"
                value={draft.httpupgrade_path}
                onChange={(e) => setDraft((p) => ({ ...p, httpupgrade_path: e.target.value }))}
              />
            </FormField>
            <FormField id={`${idPrefix}-hu-host`} label={t('cores.xrayForm.httpupgradeHost')}>
              <TextInput
                id={`${idPrefix}-hu-host`}
                monospace
                placeholder="hu.example.com"
                value={draft.httpupgrade_host}
                onChange={(e) => setDraft((p) => ({ ...p, httpupgrade_host: e.target.value }))}
              />
            </FormField>
          </div>
        ) : null}

        <div className="border-t border-line-divider pt-4">
          <XrayInboundSecurityFields
            idPrefix={idPrefix}
            isPrimary={isPrimary}
            draft={draft}
            errors={visibleErrors}
            node={node}
            dnsProvider={dnsProvider}
            dnsZones={dnsZones}
            dnsZonesError={dnsZonesError}
            nodes={nodes}
            coreConfig={coreConfig}
            onChange={setDraft}
          />
        </div>

        <div className="flex flex-col gap-3 border-t border-line-divider pt-4">
          {!isPrimary ? (
            <div className="flex items-center justify-between gap-4 rounded-md border border-line-hairline bg-input/50 px-3.5 py-2.5">
              <div className="flex flex-col gap-0.5">
                <label
                  htmlFor={`${idPrefix}-enabled`}
                  className="cursor-pointer text-[0.8125rem] font-medium text-fg"
                >
                  {t('cores.xrayForm.inboundsFieldEnabled')}
                </label>
                <span className="type-meta text-fg-muted">
                  {t('cores.xrayForm.inboundsFieldEnabledDesc')}
                </span>
              </div>
              <Switch
                id={`${idPrefix}-enabled`}
                aria-label={t('cores.xrayForm.inboundsFieldEnabled')}
                checked={draft.enabled}
                onCheckedChange={(checked) => setDraft((p) => ({ ...p, enabled: checked }))}
              />
            </div>
          ) : null}

          {showDisableBoundWarn ? (
            <InlineAlertBanner
              severity="warning"
              message={t('cores.xrayForm.inboundsDisableBoundWarn', { chains: boundNames })}
            />
          ) : null}

          <div className="grid grid-cols-1 items-start gap-3 sm:grid-cols-2">
            {isPrimary ? (
              <div className="flex flex-col gap-1.5">
                <div className="flex min-h-11 items-center justify-between gap-3 rounded-md border border-line-hairline bg-input/50 px-3 py-1.5 md:min-h-9">
                  <label
                    htmlFor={`${idPrefix}-accept-proxy-switch`}
                    className="cursor-pointer text-[0.8125rem] font-medium text-fg"
                  >
                    {t('cores.xrayForm.inboundsFieldAcceptProxy')}
                  </label>
                  <Switch
                    id={`${idPrefix}-accept-proxy-switch`}
                    aria-label={t('cores.xrayForm.sockoptAcceptProxyProtocol')}
                    checked={draft.accept_proxy_mode === 'on'}
                    onCheckedChange={(checked) =>
                      setDraft((p) => ({ ...p, accept_proxy_mode: checked ? 'on' : 'off' }))
                    }
                  />
                </div>
                <p className="type-meta text-fg-muted">{t('cores.xrayForm.inboundsFieldAcceptProxyHint')}</p>
              </div>
            ) : (
              <FormField
                id={`${idPrefix}-accept-proxy`}
                label={t('cores.xrayForm.inboundsFieldAcceptProxy')}
                helperText={t('cores.xrayForm.inboundsFieldAcceptProxyHint')}
              >
                <Select
                  id={`${idPrefix}-accept-proxy`}
                  value={draft.accept_proxy_mode}
                  onChange={(e) =>
                    setDraft((p) => ({
                      ...p,
                      accept_proxy_mode: e.target.value as InboundAcceptProxyMode,
                    }))
                  }
                >
                  <option value="auto">{t('cores.xrayForm.inboundsProxyAuto')}</option>
                  <option value="on">{t('cores.xrayForm.inboundsProxyOn')}</option>
                  <option value="off">{t('cores.xrayForm.inboundsProxyOff')}</option>
                </Select>
              </FormField>
            )}

            <div className="flex flex-col gap-1.5">
              {!isPrimary ? (
                <span aria-hidden="true" className="type-table hidden select-none sm:block sm:invisible">
                  &nbsp;
                </span>
              ) : null}
              <div className="flex min-h-11 items-center justify-between gap-3 rounded-md border border-line-hairline bg-input/50 px-3 py-1.5 md:min-h-9">
                <label
                  htmlFor={`${idPrefix}-sni-mux`}
                  className="cursor-pointer text-[0.8125rem] font-medium text-fg"
                >
                  {t('cores.xrayForm.inboundsFieldBehindSniMux')}
                </label>
                <Switch
                  id={`${idPrefix}-sni-mux`}
                  aria-label={t('cores.xrayForm.inboundsFieldBehindSniMux')}
                  disabled={draft.security_mode === 'none'}
                  checked={draft.behind_sni_mux}
                  onCheckedChange={(checked) => setDraft((p) => ({ ...p, behind_sni_mux: checked }))}
                />
              </div>
              {visibleErrors.behind_sni_mux ? (
                <p className="type-meta text-crit" role="alert">
                  {visibleErrors.behind_sni_mux}
                </p>
              ) : null}
            </div>
          </div>
        </div>
      </div>
    </Drawer>
  );
}
