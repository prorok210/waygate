import { useId, useMemo, useState } from 'react';
import type {
  ChainDTO,
  NodeDTO,
  ProviderZoneDTO,
  XraySecurityMode,
  XrayTLSACMEChallenge,
  XrayTLSCertSource,
} from '@/api/types';
import { Button, Drawer, FormField, InlineAlertBanner, Select, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { stableJson } from '../../model/configSyntax';
import type {
  TransitInboundCoreKind,
  TransitInboundDraft,
  TransitInboundTransport,
} from '../../model/transitInboundsModel';
import { validateTransitInboundDraft } from '../../model/transitInboundsValidation';
import { UnsignedIntInput } from './NumericFieldInput';

export interface TransitInboundDrawerProps {
  open: boolean;
  mode: 'create' | 'edit';
  coreKind: TransitInboundCoreKind;
  tagLocked: boolean;
  initialDraft: TransitInboundDraft;
  editingIndex?: number;
  boundChains: readonly ChainDTO[];
  coreConfig: Record<string, unknown>;
  node?: NodeDTO;
  dnsZones?: readonly ProviderZoneDTO[];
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

          <FormField
            id={`${idPrefix}-transport`}
            label={t('transitInbounds.transportLabel')}
            error={visibleErrors.transport}
          >
            <Select
              id={`${idPrefix}-transport`}
              data-testid="transit-inbound-transport-select"
              value={draft.transport}
              onValueChange={(val) => setDraft((p) => ({ ...p, transport: val as TransitInboundTransport }))}
              options={transportOptions}
            />
          </FormField>

          <FormField id={`${idPrefix}-security`} label={t('transitInbounds.securityLabel')}>
            <Select
              id={`${idPrefix}-security`}
              data-testid="transit-inbound-security-select"
              value={draft.security_mode}
              onValueChange={(val) => setDraft((p) => ({ ...p, security_mode: val as XraySecurityMode }))}
              options={[
                { value: 'reality', label: 'REALITY' },
                { value: 'tls', label: 'TLS' },
                { value: 'none', label: 'Plaintext (Loopback / Reverse Proxy)' },
              ]}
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

        {draft.security_mode === 'reality' ? (
          <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-4 sm:grid-cols-2">
            <FormField id={`${idPrefix}-rmode`} label={t('cores.xrayForm.realityMode')}>
              <Select
                id={`${idPrefix}-rmode`}
                value={draft.reality_mode}
                onValueChange={(val) =>
                  setDraft((p) => ({ ...p, reality_mode: val as '' | 'self_steal' | 'external' }))
                }
                options={[
                  { value: '', label: t('nodes.coreTab.defaultValue') },
                  { value: 'self_steal', label: 'self_steal' },
                  { value: 'external', label: 'external' },
                ]}
              />
            </FormField>
            <FormField id={`${idPrefix}-rsni`} label={t('cores.xrayForm.realitySni')}>
              <TextInput
                id={`${idPrefix}-rsni`}
                monospace
                placeholder={node?.reality_sni || 'cdn.example.com'}
                value={draft.reality_sni}
                onChange={(e) => setDraft((p) => ({ ...p, reality_sni: e.target.value }))}
              />
            </FormField>
            {draft.reality_mode === 'external' ? (
              <FormField id={`${idPrefix}-rdest`} label={t('cores.xrayForm.realityDest')}>
                <TextInput
                  id={`${idPrefix}-rdest`}
                  monospace
                  placeholder="cdn.example.com:443"
                  value={draft.reality_dest}
                  onChange={(e) => setDraft((p) => ({ ...p, reality_dest: e.target.value }))}
                />
              </FormField>
            ) : (
              <FormField
                id={`${idPrefix}-cover`}
                label={t('cores.xrayForm.coverTlsPort')}
                error={visibleErrors.cover_tls_port}
              >
                <UnsignedIntInput
                  id={`${idPrefix}-cover`}
                  allowClearToDefault
                  maxLength={5}
                  placeholder="9443"
                  hasError={Boolean(visibleErrors.cover_tls_port)}
                  value={draft.cover_tls_port}
                  onValueChange={(digits) => setDraft((p) => ({ ...p, cover_tls_port: digits }))}
                />
              </FormField>
            )}
          </div>
        ) : null}

        {draft.security_mode === 'tls' ? (
          <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-4 sm:grid-cols-2">
            <FormField id={`${idPrefix}-cert-src`} label={t('cores.xrayForm.tlsCertSourceLabel')}>
              <Select
                id={`${idPrefix}-cert-src`}
                data-testid="transit-inbound-tls-cert-source-select"
                value={draft.tls_cert_source}
                onValueChange={(val) =>
                  setDraft((p) => ({ ...p, tls_cert_source: val as '' | XrayTLSCertSource }))
                }
                options={[
                  { value: '', label: t('nodes.coreTab.defaultValue') },
                  { value: 'custom', label: 'custom' },
                  { value: 'managed_acme', label: 'managed_acme' },
                ]}
              />
            </FormField>
            {draft.tls_cert_source === 'managed_acme' ? (
              <FormField id={`${idPrefix}-acme-ch`} label={t('cores.xrayForm.tlsAcmeChallengeLabel')}>
                <Select
                  id={`${idPrefix}-acme-ch`}
                  value={draft.tls_acme_challenge}
                  onValueChange={(val) =>
                    setDraft((p) => ({ ...p, tls_acme_challenge: val as '' | XrayTLSACMEChallenge }))
                  }
                  options={[
                    { value: '', label: 'dns01 (default)' },
                    { value: 'dns01', label: 'dns01' },
                    { value: 'tls_alpn01', label: 'tls_alpn01' },
                  ]}
                />
              </FormField>
            ) : (
              <>
                <FormField
                  id={`${idPrefix}-cert-file`}
                  label={t('cores.xrayForm.tlsCertFile')}
                  error={visibleErrors.tls_cert_file}
                >
                  <TextInput
                    id={`${idPrefix}-cert-file`}
                    monospace
                    hasError={Boolean(visibleErrors.tls_cert_file)}
                    placeholder="/etc/xray/cert.pem"
                    value={draft.tls_cert_file}
                    onChange={(e) => setDraft((p) => ({ ...p, tls_cert_file: e.target.value }))}
                  />
                </FormField>
                <FormField
                  id={`${idPrefix}-key-file`}
                  label={t('cores.xrayForm.tlsKeyFile')}
                  error={visibleErrors.tls_key_file}
                >
                  <TextInput
                    id={`${idPrefix}-key-file`}
                    monospace
                    hasError={Boolean(visibleErrors.tls_key_file)}
                    placeholder="/etc/xray/key.pem"
                    value={draft.tls_key_file}
                    onChange={(e) => setDraft((p) => ({ ...p, tls_key_file: e.target.value }))}
                  />
                </FormField>
              </>
            )}
            <FormField
              id={`${idPrefix}-tls-sni`}
              label={t('cores.xrayForm.transitTlsSni')}
              error={visibleErrors.tls_sni}
            >
              <TextInput
                id={`${idPrefix}-tls-sni`}
                monospace
                hasError={Boolean(visibleErrors.tls_sni)}
                placeholder={node?.public_domain || 'transit.example.com'}
                value={draft.tls_sni}
                onChange={(e) => setDraft((p) => ({ ...p, tls_sni: e.target.value }))}
              />
            </FormField>
          </div>
        ) : null}

        {draft.security_mode === 'none' ? (
          <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-4 sm:grid-cols-2">
            <FormField id={`${idPrefix}-none-listen`} label={t('cores.xrayForm.transitNoneListenAddr')}>
              <Select
                id={`${idPrefix}-none-listen`}
                value={draft.none_listen_addr}
                onValueChange={(val) =>
                  setDraft((p) => ({ ...p, none_listen_addr: val === '::1' ? '::1' : '127.0.0.1' }))
                }
                options={[
                  { value: '127.0.0.1', label: '127.0.0.1' },
                  { value: '::1', label: '::1' },
                ]}
              />
            </FormField>
            <FormField id={`${idPrefix}-cdn-host`} label={t('cores.xrayForm.transitCdnHost')}>
              <TextInput
                id={`${idPrefix}-cdn-host`}
                monospace
                placeholder="edge.example.com"
                value={draft.cdn_host}
                onChange={(e) => setDraft((p) => ({ ...p, cdn_host: e.target.value }))}
              />
            </FormField>
          </div>
        ) : null}

        {draft.transport === 'ws' ? (
          <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-4 sm:grid-cols-2">
            <FormField id={`${idPrefix}-ws-path`} label={t('cores.xrayForm.transitWsPath')}>
              <TextInput
                id={`${idPrefix}-ws-path`}
                monospace
                placeholder="/ws"
                value={draft.ws_path}
                onChange={(e) => setDraft((p) => ({ ...p, ws_path: e.target.value }))}
              />
            </FormField>
            <FormField id={`${idPrefix}-ws-host`} label={t('cores.xrayForm.transitWsHost')}>
              <TextInput
                id={`${idPrefix}-ws-host`}
                monospace
                placeholder="transit.example.com"
                value={draft.ws_host}
                onChange={(e) => setDraft((p) => ({ ...p, ws_host: e.target.value }))}
              />
            </FormField>
          </div>
        ) : null}

        {draft.transport === 'grpc' ? (
          <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-4 sm:grid-cols-2">
            <FormField id={`${idPrefix}-grpc-svc`} label={t('cores.xrayForm.transitGrpcServiceName')}>
              <TextInput
                id={`${idPrefix}-grpc-svc`}
                monospace
                placeholder="grpc"
                value={draft.grpc_service_name}
                onChange={(e) => setDraft((p) => ({ ...p, grpc_service_name: e.target.value }))}
              />
            </FormField>
          </div>
        ) : null}

        {coreKind === 'xray' && draft.transport === 'xhttp' ? (
          <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-4 sm:grid-cols-2">
            <FormField id={`${idPrefix}-xhttp-path`} label={t('cores.xrayForm.transitXhttpPath')}>
              <TextInput
                id={`${idPrefix}-xhttp-path`}
                monospace
                placeholder="/xhttp"
                value={draft.xhttp_path}
                onChange={(e) => setDraft((p) => ({ ...p, xhttp_path: e.target.value }))}
              />
            </FormField>
            <FormField id={`${idPrefix}-xhttp-host`} label={t('cores.xrayForm.transitXhttpHost')}>
              <TextInput
                id={`${idPrefix}-xhttp-host`}
                monospace
                placeholder="transit.example.com"
                value={draft.xhttp_host}
                onChange={(e) => setDraft((p) => ({ ...p, xhttp_host: e.target.value }))}
              />
            </FormField>
          </div>
        ) : null}
      </div>
    </Drawer>
  );
}
