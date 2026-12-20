import type { Dispatch, SetStateAction } from 'react';
import type { NodeDTO, XrayTLSACMEChallenge, XrayTLSCertSource } from '@/api/types';
import { FormField, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  type TransitInboundCoreKind,
  type TransitInboundDraft,
  type TransitInboundFieldErrors,
  resolveTransitInboundEffectiveTlsCertSource,
} from '../../model/transitInboundsModel';
import { UnsignedIntInput } from './NumericFieldInput';

export interface TransitInboundDrawerFieldsProps {
  idPrefix: string;
  coreKind: TransitInboundCoreKind;
  coreConfig: Record<string, unknown>;
  draft: TransitInboundDraft;
  visibleErrors: TransitInboundFieldErrors;
  node?: NodeDTO;
  setDraft: Dispatch<SetStateAction<TransitInboundDraft>>;
}

export function TransitInboundDrawerFields({
  idPrefix,
  coreKind,
  coreConfig,
  draft,
  visibleErrors,
  node,
  setDraft,
}: TransitInboundDrawerFieldsProps) {
  const { t } = useI18n();
  const isAnytls = coreKind === 'singbox' && draft.protocol === 'anytls';
  const effectiveTlsCertSource = resolveTransitInboundEffectiveTlsCertSource(draft, coreKind, coreConfig);
  const hasAnytlsAdvanced = Boolean(
    draft.idle_session_check_interval.trim() ||
    draft.idle_session_timeout.trim() ||
    draft.min_idle_session.trim() ||
    visibleErrors.idle_session_check_interval ||
    visibleErrors.idle_session_timeout ||
    visibleErrors.min_idle_session,
  );

  return (
    <>
      {!isAnytls && draft.security_mode === 'reality' ? (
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
                { value: 'self_steal', label: t('cores.xrayForm.realitySelfSteal') },
                { value: 'external', label: t('cores.xrayForm.realityExternal') },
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

      {isAnytls || draft.security_mode === 'tls' ? (
        <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-4 sm:grid-cols-2">
          <FormField id={`${idPrefix}-cert-src`} label={t('cores.xrayForm.tlsCertSourceLabel')}>
            <Select
              id={`${idPrefix}-cert-src`}
              value={draft.tls_cert_source}
              onValueChange={(val) =>
                setDraft((p) => ({ ...p, tls_cert_source: val as '' | XrayTLSCertSource }))
              }
              options={[
                { value: '', label: t('nodes.coreTab.defaultValue') },
                { value: 'custom', label: t('cores.xrayForm.tlsCertSourceCustom') },
                { value: 'managed_acme', label: t('cores.xrayForm.tlsCertSourceManagedAcme') },
              ]}
            />
          </FormField>
          {effectiveTlsCertSource === 'managed_acme' ? (
            <FormField id={`${idPrefix}-acme-ch`} label={t('cores.xrayForm.tlsAcmeChallengeLabel')}>
              <Select
                id={`${idPrefix}-acme-ch`}
                value={draft.tls_acme_challenge}
                onValueChange={(val) =>
                  setDraft((p) => ({ ...p, tls_acme_challenge: val as '' | XrayTLSACMEChallenge }))
                }
                options={[
                  { value: '', label: t('nodes.coreTab.defaultValue') },
                  { value: 'dns01', label: t('cores.xrayForm.tlsAcmeChallengeDns01') },
                  { value: 'tls_alpn01', label: t('cores.xrayForm.tlsAcmeChallengeAlpn01') },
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
        </div>
      ) : null}

      {!isAnytls && draft.security_mode === 'none' ? (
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
        </div>
      ) : null}

      {isAnytls || draft.security_mode !== 'reality' ? (
        <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-4 sm:grid-cols-2">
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
          <FormField id={`${idPrefix}-cdn-host`} label={t('cores.xrayForm.transitCdnHost')}>
            <TextInput
              id={`${idPrefix}-cdn-host`}
              monospace
              placeholder="edge.example.com"
              value={draft.cdn_host}
              onChange={(e) => setDraft((p) => ({ ...p, cdn_host: e.target.value }))}
            />
          </FormField>
          <FormField
            id={`${idPrefix}-cdn-port`}
            label={t('cores.xrayForm.transitCdnPort')}
            error={visibleErrors.cdn_port}
          >
            <UnsignedIntInput
              id={`${idPrefix}-cdn-port`}
              allowClearToDefault
              maxLength={5}
              placeholder={t('cores.xrayForm.cdnPortPlaceholder')}
              hasError={Boolean(visibleErrors.cdn_port)}
              value={draft.cdn_port}
              onValueChange={(digits) => setDraft((p) => ({ ...p, cdn_port: digits }))}
            />
          </FormField>
        </div>
      ) : null}

      {isAnytls ? (
        <div
          data-testid="transit-inbound-anytls-fields"
          className="flex flex-col gap-3 border-t border-line-divider pt-4"
        >
          <FormField
            id={`${idPrefix}-padding-scheme`}
            label={t('cores.singboxForm.paddingSchemeLabel')}
            helperText={t('cores.singboxForm.paddingSchemeHelper')}
            error={visibleErrors.padding_scheme}
          >
            <textarea
              id={`${idPrefix}-padding-scheme`}
              data-testid="transit-inbound-padding-scheme-input"
              rows={3}
              spellCheck={false}
              placeholder={'stop=8\n0=30-30\n1=100-400'}
              value={draft.padding_scheme_text}
              onChange={(e) => setDraft((p) => ({ ...p, padding_scheme_text: e.target.value }))}
              className="type-mono-sm w-full rounded-md border border-line-control bg-input px-3 py-2 text-fg placeholder:text-fg-muted focus-visible:outline-2 focus-visible:outline-focus-ring"
            />
          </FormField>

          <details
            data-testid="transit-inbound-anytls-advanced"
            open={hasAnytlsAdvanced || undefined}
            className="rounded-md border border-line-divider bg-input/40 px-3.5 py-2.5"
          >
            <summary className="type-meta cursor-pointer font-medium text-fg-secondary select-none">
              {t('cores.singboxForm.advancedProtocolSummary')}
            </summary>
            <div className="mt-3 grid grid-cols-1 gap-3 border-t border-line-divider pt-3 sm:grid-cols-3">
              <FormField
                id={`${idPrefix}-idle-check`}
                label={t('cores.singboxForm.idleCheckIntervalLabel')}
                error={visibleErrors.idle_session_check_interval}
              >
                <TextInput
                  id={`${idPrefix}-idle-check`}
                  data-testid="transit-inbound-idle-check-input"
                  monospace
                  hasError={Boolean(visibleErrors.idle_session_check_interval)}
                  placeholder="30s"
                  value={draft.idle_session_check_interval}
                  onChange={(e) => setDraft((p) => ({ ...p, idle_session_check_interval: e.target.value }))}
                />
              </FormField>

              <FormField
                id={`${idPrefix}-idle-timeout`}
                label={t('cores.singboxForm.idleTimeoutLabel')}
                error={visibleErrors.idle_session_timeout}
              >
                <TextInput
                  id={`${idPrefix}-idle-timeout`}
                  data-testid="transit-inbound-idle-timeout-input"
                  monospace
                  hasError={Boolean(visibleErrors.idle_session_timeout)}
                  placeholder="30s"
                  value={draft.idle_session_timeout}
                  onChange={(e) => setDraft((p) => ({ ...p, idle_session_timeout: e.target.value }))}
                />
              </FormField>

              <FormField
                id={`${idPrefix}-min-idle`}
                label={t('cores.singboxForm.minIdleSessionLabel')}
                error={visibleErrors.min_idle_session}
              >
                <UnsignedIntInput
                  id={`${idPrefix}-min-idle`}
                  data-testid="transit-inbound-min-idle-input"
                  maxLength={4}
                  placeholder="5"
                  hasError={Boolean(visibleErrors.min_idle_session)}
                  value={draft.min_idle_session}
                  onValueChange={(min_idle_session) => setDraft((p) => ({ ...p, min_idle_session }))}
                />
              </FormField>
            </div>
          </details>
        </div>
      ) : null}

      {!isAnytls && draft.transport === 'ws' ? (
        <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-4 sm:grid-cols-2">
          <FormField id={`${idPrefix}-ws-path`} label={t('cores.xrayForm.transitWsPath')}>
            <TextInput
              id={`${idPrefix}-ws-path`}
              monospace
              placeholder={coreKind === 'singbox' ? '/transit-ws' : '/ws'}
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

      {!isAnytls && draft.transport === 'grpc' ? (
        <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-4 sm:grid-cols-2">
          <FormField id={`${idPrefix}-grpc-svc`} label={t('cores.xrayForm.transitGrpcServiceName')}>
            <TextInput
              id={`${idPrefix}-grpc-svc`}
              monospace
              placeholder={coreKind === 'singbox' ? 'transit-grpc' : 'grpc'}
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

      {coreKind === 'xray' && draft.transport === 'httpupgrade' ? (
        <div className="grid grid-cols-1 gap-3 border-t border-line-divider pt-4 sm:grid-cols-2">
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
              placeholder="transit.example.com"
              value={draft.httpupgrade_host}
              onChange={(e) => setDraft((p) => ({ ...p, httpupgrade_host: e.target.value }))}
            />
          </FormField>
        </div>
      ) : null}
    </>
  );
}
