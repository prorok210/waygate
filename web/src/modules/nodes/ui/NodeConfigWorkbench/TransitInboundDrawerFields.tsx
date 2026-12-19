import type { Dispatch, SetStateAction } from 'react';
import type { NodeDTO, XrayTLSACMEChallenge, XrayTLSCertSource } from '@/api/types';
import { FormField, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type {
  TransitInboundCoreKind,
  TransitInboundDraft,
  TransitInboundFieldErrors,
} from '../../model/transitInboundsModel';
import { UnsignedIntInput } from './NumericFieldInput';

export interface TransitInboundDrawerFieldsProps {
  idPrefix: string;
  coreKind: TransitInboundCoreKind;
  draft: TransitInboundDraft;
  visibleErrors: TransitInboundFieldErrors;
  node?: NodeDTO;
  setDraft: Dispatch<SetStateAction<TransitInboundDraft>>;
}

export function TransitInboundDrawerFields({
  idPrefix,
  coreKind,
  draft,
  visibleErrors,
  node,
  setDraft,
}: TransitInboundDrawerFieldsProps) {
  const { t } = useI18n();

  return (
    <>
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

      {draft.security_mode === 'tls' ? (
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
          {draft.tls_cert_source === 'managed_acme' ? (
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
          <FormField id={`${idPrefix}-tls-cdn-host`} label={t('cores.xrayForm.transitCdnHost')}>
            <TextInput
              id={`${idPrefix}-tls-cdn-host`}
              monospace
              placeholder="edge.example.com"
              value={draft.cdn_host}
              onChange={(e) => setDraft((p) => ({ ...p, cdn_host: e.target.value }))}
            />
          </FormField>
          <FormField
            id={`${idPrefix}-tls-cdn-port`}
            label={t('cores.xrayForm.transitCdnPort')}
            error={visibleErrors.cdn_port}
          >
            <UnsignedIntInput
              id={`${idPrefix}-tls-cdn-port`}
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
          <FormField
            id={`${idPrefix}-none-cdn-port`}
            label={t('cores.xrayForm.transitCdnPort')}
            error={visibleErrors.cdn_port}
          >
            <UnsignedIntInput
              id={`${idPrefix}-none-cdn-port`}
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

      {draft.transport === 'ws' ? (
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

      {draft.transport === 'grpc' ? (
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
