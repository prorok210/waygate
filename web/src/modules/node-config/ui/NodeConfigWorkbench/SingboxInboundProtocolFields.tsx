import { FormField, InlineAlertBanner, Select, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { SingboxInboundDraft, SingboxInboundFieldErrors } from '../../model/singboxInboundDraft';
import { UnsignedIntInput } from './NumericFieldInput';
import { SingboxMasqueradeFields } from './SingboxMasqueradeFields';

export interface SingboxInboundProtocolFieldsProps {
  idPrefix: string;
  draft: SingboxInboundDraft;
  errors: SingboxInboundFieldErrors;
  onChange: (updater: (prev: SingboxInboundDraft) => SingboxInboundDraft) => void;
}

export function SingboxInboundProtocolFields({
  idPrefix,
  draft,
  errors,
  onChange,
}: SingboxInboundProtocolFieldsProps) {
  const { t } = useI18n();

  if (draft.protocol === 'hysteria2') {
    const hasHy2Advanced = Boolean(
      draft.up_mbps.trim() || draft.down_mbps.trim() || draft.ignore_client_bandwidth,
    );
    return (
      <div className="flex flex-col gap-3">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField
            id={`${idPrefix}-port-hopping`}
            label={t('cores.singboxForm.portHoppingLabel')}
            optional
            optionalLabel={t('common.optional')}
            error={errors.port_hopping}
          >
            <TextInput
              id={`${idPrefix}-port-hopping`}
              monospace
              hasError={Boolean(errors.port_hopping)}
              placeholder="20000-20020"
              value={draft.port_hopping}
              onChange={(e) => onChange((p) => ({ ...p, port_hopping: e.target.value }))}
            />
          </FormField>

          <FormField id={`${idPrefix}-obfs`} label={t('cores.singboxForm.obfsLabel')}>
            <Select
              id={`${idPrefix}-obfs`}
              value={draft.obfs}
              onValueChange={(next) =>
                onChange((p) => ({
                  ...p,
                  obfs: next === 'salamander' ? 'salamander' : '',
                  obfs_password: next === 'salamander' ? p.obfs_password : '',
                }))
              }
              options={[
                { value: '', label: t('cores.singboxForm.obfsNoneOption') },
                { value: 'salamander', label: 'salamander' },
              ]}
            />
          </FormField>

          {draft.obfs === 'salamander' ? (
            <FormField
              id={`${idPrefix}-obfs-password`}
              label={t('cores.singboxForm.obfsPasswordLabel')}
              required
              error={errors.obfs_password}
            >
              <TextInput
                id={`${idPrefix}-obfs-password`}
                monospace
                hasError={Boolean(errors.obfs_password)}
                value={draft.obfs_password}
                onChange={(e) => onChange((p) => ({ ...p, obfs_password: e.target.value }))}
              />
            </FormField>
          ) : null}
        </div>

        <SingboxMasqueradeFields idPrefix={idPrefix} draft={draft} errors={errors} onChange={onChange} />

        <details
          data-testid="singbox-inbound-advanced-protocol"
          open={hasHy2Advanced || undefined}
          className="rounded-md border border-line-divider bg-input/40 px-3.5 py-2.5"
        >
          <summary className="type-meta cursor-pointer font-medium text-fg-secondary select-none">
            {t('cores.singboxForm.advancedProtocolSummary')}
          </summary>
          <div className="mt-3 flex flex-col gap-3 border-t border-line-divider pt-3">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <FormField id={`${idPrefix}-up-mbps`} label={t('cores.singboxForm.upMbpsLabel')}>
                <UnsignedIntInput
                  id={`${idPrefix}-up-mbps`}
                  maxLength={6}
                  placeholder="100"
                  value={draft.up_mbps}
                  onValueChange={(up_mbps) => onChange((p) => ({ ...p, up_mbps }))}
                />
              </FormField>

              <FormField id={`${idPrefix}-down-mbps`} label={t('cores.singboxForm.downMbpsLabel')}>
                <UnsignedIntInput
                  id={`${idPrefix}-down-mbps`}
                  maxLength={6}
                  placeholder="100"
                  value={draft.down_mbps}
                  onValueChange={(down_mbps) => onChange((p) => ({ ...p, down_mbps }))}
                />
              </FormField>
            </div>

            <div className="flex items-center justify-between gap-3">
              <label
                htmlFor={`${idPrefix}-ignore-client-bw`}
                className="cursor-pointer text-[0.8125rem] text-fg"
              >
                {t('cores.singboxForm.ignoreClientBandwidthLabel')}
              </label>
              <Switch
                id={`${idPrefix}-ignore-client-bw`}
                aria-label={t('cores.singboxForm.ignoreClientBandwidthLabel')}
                checked={draft.ignore_client_bandwidth}
                onCheckedChange={(ignore_client_bandwidth) =>
                  onChange((p) => ({ ...p, ignore_client_bandwidth }))
                }
              />
            </div>
          </div>
        </details>
      </div>
    );
  }

  if (draft.protocol === 'tuic') {
    const hasTuicAdvanced = Boolean(
      draft.auth_timeout.trim() || draft.heartbeat.trim() || errors.auth_timeout || errors.heartbeat,
    );
    return (
      <div className="flex flex-col gap-3">
        <div className="grid grid-cols-1 items-end gap-3 sm:grid-cols-2">
          <FormField id={`${idPrefix}-cc`} label={t('cores.singboxForm.congestionControlLabel')}>
            <Select
              id={`${idPrefix}-cc`}
              value={draft.congestion_control}
              onValueChange={(next) =>
                onChange((p) => ({
                  ...p,
                  congestion_control: (next === 'cubic' || next === 'new_reno' ? next : 'bbr') as
                    'bbr' | 'cubic' | 'new_reno',
                }))
              }
              options={[
                { value: 'bbr', label: 'bbr' },
                { value: 'cubic', label: 'cubic' },
                { value: 'new_reno', label: 'new_reno' },
              ]}
            />
          </FormField>

          <div className="flex h-10 items-center justify-between gap-3 rounded-md border border-line-hairline bg-input/50 px-3">
            <label
              htmlFor={`${idPrefix}-zero-rtt`}
              className="cursor-pointer text-[0.8125rem] font-medium text-fg"
            >
              {t('cores.singboxForm.zeroRttLabel')}
            </label>
            <Switch
              id={`${idPrefix}-zero-rtt`}
              aria-label={t('cores.singboxForm.zeroRttLabel')}
              checked={draft.zero_rtt_handshake}
              onCheckedChange={(zero_rtt_handshake) => onChange((p) => ({ ...p, zero_rtt_handshake }))}
            />
          </div>
        </div>

        <details
          data-testid="singbox-inbound-advanced-protocol"
          open={hasTuicAdvanced || undefined}
          className="rounded-md border border-line-divider bg-input/40 px-3.5 py-2.5"
        >
          <summary className="type-meta cursor-pointer font-medium text-fg-secondary select-none">
            {t('cores.singboxForm.advancedProtocolSummary')}
          </summary>
          <div className="mt-3 grid grid-cols-1 gap-3 border-t border-line-divider pt-3 sm:grid-cols-2">
            <FormField
              id={`${idPrefix}-auth-timeout`}
              label={t('cores.singboxForm.authTimeoutLabel')}
              error={errors.auth_timeout}
            >
              <TextInput
                id={`${idPrefix}-auth-timeout`}
                monospace
                hasError={Boolean(errors.auth_timeout)}
                placeholder="3s"
                value={draft.auth_timeout}
                onChange={(e) => onChange((p) => ({ ...p, auth_timeout: e.target.value }))}
              />
            </FormField>

            <FormField
              id={`${idPrefix}-heartbeat`}
              label={t('cores.singboxForm.heartbeatLabel')}
              error={errors.heartbeat}
            >
              <TextInput
                id={`${idPrefix}-heartbeat`}
                monospace
                hasError={Boolean(errors.heartbeat)}
                placeholder="10s"
                value={draft.heartbeat}
                onChange={(e) => onChange((p) => ({ ...p, heartbeat: e.target.value }))}
              />
            </FormField>
          </div>
        </details>
      </div>
    );
  }

  if (draft.protocol === 'anytls') {
    const hasAnytlsAdvanced = Boolean(
      draft.idle_session_check_interval.trim() ||
      draft.idle_session_timeout.trim() ||
      draft.min_idle_session.trim() ||
      draft.fallback_server.trim() ||
      draft.fallback_server_port.trim() ||
      errors.idle_session_check_interval ||
      errors.idle_session_timeout ||
      errors.fallback_server ||
      errors.fallback_server_port,
    );
    return (
      <div className="flex flex-col gap-3">
        <FormField
          id={`${idPrefix}-padding-scheme`}
          label={t('cores.singboxForm.paddingSchemeLabel')}
          helperText={t('cores.singboxForm.paddingSchemeHelper')}
        >
          <textarea
            id={`${idPrefix}-padding-scheme`}
            rows={3}
            spellCheck={false}
            placeholder={'stop=8\n0=30-30\n1=100-400'}
            value={draft.padding_scheme_text}
            onChange={(e) => onChange((p) => ({ ...p, padding_scheme_text: e.target.value }))}
            className="type-mono-sm w-full rounded-md border border-line-control bg-input px-3 py-2 text-fg placeholder:text-fg-muted focus-visible:outline-2 focus-visible:outline-focus-ring"
          />
        </FormField>

        <details
          data-testid="singbox-inbound-advanced-protocol"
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
              error={errors.idle_session_check_interval}
            >
              <TextInput
                id={`${idPrefix}-idle-check`}
                monospace
                hasError={Boolean(errors.idle_session_check_interval)}
                placeholder="30s"
                value={draft.idle_session_check_interval}
                onChange={(e) => onChange((p) => ({ ...p, idle_session_check_interval: e.target.value }))}
              />
            </FormField>

            <FormField
              id={`${idPrefix}-idle-timeout`}
              label={t('cores.singboxForm.idleTimeoutLabel')}
              error={errors.idle_session_timeout}
            >
              <TextInput
                id={`${idPrefix}-idle-timeout`}
                monospace
                hasError={Boolean(errors.idle_session_timeout)}
                placeholder="30s"
                value={draft.idle_session_timeout}
                onChange={(e) => onChange((p) => ({ ...p, idle_session_timeout: e.target.value }))}
              />
            </FormField>

            <FormField id={`${idPrefix}-min-idle`} label={t('cores.singboxForm.minIdleSessionLabel')}>
              <UnsignedIntInput
                id={`${idPrefix}-min-idle`}
                maxLength={4}
                placeholder="5"
                value={draft.min_idle_session}
                onValueChange={(min_idle_session) => onChange((p) => ({ ...p, min_idle_session }))}
              />
            </FormField>
          </div>
          <div className="mt-3 flex flex-col gap-3 border-t border-line-divider pt-3">
            <InlineAlertBanner severity="warning" message={t('cores.singboxForm.anytlsFallbackWarning')} />
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <FormField
                id={`${idPrefix}-anytls-fallback-server`}
                label={t('cores.singboxForm.anytlsFallbackServerLabel')}
                optional
                optionalLabel={t('common.optional')}
                error={errors.fallback_server}
              >
                <TextInput
                  id={`${idPrefix}-anytls-fallback-server`}
                  monospace
                  hasError={Boolean(errors.fallback_server)}
                  placeholder="127.0.0.1"
                  value={draft.fallback_server}
                  onChange={(e) => onChange((p) => ({ ...p, fallback_server: e.target.value }))}
                />
              </FormField>
              <FormField
                id={`${idPrefix}-anytls-fallback-port`}
                label={t('cores.singboxForm.anytlsFallbackPortLabel')}
                optional
                optionalLabel={t('common.optional')}
                error={errors.fallback_server_port}
              >
                <UnsignedIntInput
                  id={`${idPrefix}-anytls-fallback-port`}
                  maxLength={5}
                  placeholder="9480"
                  value={draft.fallback_server_port}
                  onValueChange={(fallback_server_port) => onChange((p) => ({ ...p, fallback_server_port }))}
                />
              </FormField>
            </div>
          </div>
        </details>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-3">
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField id={`${idPrefix}-vless-transport`} label={t('cores.xrayForm.clientTransport')}>
          <Select
            id={`${idPrefix}-vless-transport`}
            value={draft.transport}
            onValueChange={(next) =>
              onChange((p) => ({
                ...p,
                transport: (next === 'ws' || next === 'grpc' ? next : 'vision') as 'vision' | 'ws' | 'grpc',
              }))
            }
            options={[
              { value: 'vision', label: 'VLESS Vision (TCP)' },
              { value: 'ws', label: 'WebSocket' },
              { value: 'grpc', label: 'gRPC' },
            ]}
          />
        </FormField>

        {draft.transport === 'grpc' ? (
          <FormField id={`${idPrefix}-grpc-svc`} label={t('cores.singboxForm.grpcServiceLabel')}>
            <TextInput
              id={`${idPrefix}-grpc-svc`}
              monospace
              placeholder="grpc"
              value={draft.grpc_service_name}
              onChange={(e) => onChange((p) => ({ ...p, grpc_service_name: e.target.value }))}
            />
          </FormField>
        ) : null}

        {draft.transport === 'ws' ? (
          <>
            <FormField id={`${idPrefix}-ws-path`} label={t('cores.singboxForm.wsPathLabel')}>
              <TextInput
                id={`${idPrefix}-ws-path`}
                monospace
                placeholder="/ws"
                value={draft.ws_path}
                onChange={(e) => onChange((p) => ({ ...p, ws_path: e.target.value }))}
              />
            </FormField>
            <FormField id={`${idPrefix}-ws-host`} label={t('cores.singboxForm.wsHostLabel')}>
              <TextInput
                id={`${idPrefix}-ws-host`}
                monospace
                placeholder="cdn.example.com"
                value={draft.ws_host}
                onChange={(e) => onChange((p) => ({ ...p, ws_host: e.target.value }))}
              />
            </FormField>
          </>
        ) : null}
      </div>

      {draft.security_mode === 'none' && draft.transport === 'vision' ? (
        <InlineAlertBanner
          severity="error"
          message={t('cores.singboxForm.validationNoneVisionIncompatible')}
        />
      ) : null}
    </div>
  );
}
