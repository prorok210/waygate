import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, FormField, InlineAlertBanner, StatusBadge, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  createDefaultIngressState,
  getDefaultPortPlaceholder,
  serializeIngressConfig,
} from '../model/ingressSerializer';
import type { IngressBuilderState } from '../model/ingressSerializer';
import { IngressProtocolBadge } from './IngressProtocolBadge';
import { IngressProtocolFields } from './IngressProtocolFields';

export interface IngressConfigFormProps {
  initialProtocol?: Schemas['UpstreamProtocol'];
  value?: IngressBuilderState;
  onChange?: (next: IngressBuilderState) => void;
  externalError?: string | null;
  onValidationError?: (error: string | null) => void;
  onGenerateRawConfig: (rawConfig: string, protocol: Schemas['UpstreamProtocol']) => void;
  className?: string;
}

const ALL_PROTOCOLS: ReadonlyArray<Schemas['UpstreamProtocol']> = [
  'vless',
  'shadowsocks',
  'vmess',
  'trojan',
  'wireguard',
  'socks',
  'http',
];

export function IngressConfigForm({
  initialProtocol = 'vless',
  value,
  onChange,
  externalError,
  onValidationError,
  onGenerateRawConfig,
  className,
}: IngressConfigFormProps) {
  const { t } = useI18n();
  const [internalState, setInternalState] = useState<IngressBuilderState>(() =>
    createDefaultIngressState(initialProtocol),
  );
  const [localError, setLocalError] = useState<string | null>(null);

  const isControlled = value !== undefined && onChange !== undefined;
  const state = isControlled ? value : internalState;
  const buildError = onValidationError !== undefined ? (externalError ?? null) : localError;

  const commitState = (next: IngressBuilderState) => {
    setLocalError(null);
    onValidationError?.(null);
    if (isControlled) {
      onChange(next);
    } else {
      setInternalState(next);
    }
  };

  const selectProtocol = (protocol: Schemas['UpstreamProtocol']) => {
    commitState({
      ...createDefaultIngressState(protocol),
      host: state.host,
    });
  };

  const update = <K extends keyof IngressBuilderState>(key: K, fieldValue: IngressBuilderState[K]) => {
    commitState({ ...state, [key]: fieldValue });
  };

  const handleBuild = () => {
    const { raw, error } = serializeIngressConfig(state);
    if (error) {
      setLocalError(error);
      onValidationError?.(error);
      return;
    }
    setLocalError(null);
    onValidationError?.(null);
    onGenerateRawConfig(raw, state.protocol);
  };

  const isConfirmedNodeIngress = state.protocol === 'vless';
  const cardTitle =
    state.protocol === 'vless'
      ? t('gateways.cardTitleVless')
      : state.protocol === 'shadowsocks'
        ? t('gateways.cardTitleShadowsocks')
        : state.protocol === 'vmess'
          ? t('gateways.cardTitleVmess')
          : state.protocol === 'trojan'
            ? t('gateways.cardTitleTrojan')
            : state.protocol === 'wireguard'
              ? t('gateways.cardTitleWireguard')
              : state.protocol === 'socks'
                ? t('gateways.cardTitleSocks')
                : t('gateways.cardTitleHttp');

  return (
    <div
      className={cn(
        'waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-4',
        className,
      )}
    >
      <div
        className="flex flex-wrap items-center gap-1.5"
        role="radiogroup"
        aria-label={t('gateways.protocolGroupAria')}
      >
        {ALL_PROTOCOLS.map((proto) => {
          const active = state.protocol === proto;
          return (
            <button
              key={proto}
              type="button"
              role="radio"
              aria-checked={active}
              onClick={() => selectProtocol(proto)}
              className={cn(
                'waygate-touch-target rounded-full p-0.5 transition-[box-shadow] duration-150',
                active ? 'ring-2 ring-focus-ring' : 'hover:ring-1 hover:ring-line-control-hover',
              )}
            >
              <IngressProtocolBadge protocol={proto} />
            </button>
          );
        })}
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-line-divider pb-3">
        <div className="flex items-center gap-2.5">
          <IngressProtocolBadge protocol={state.protocol} />
          <span className="type-table text-fg">{cardTitle}</span>
        </div>

        <StatusBadge
          tone={isConfirmedNodeIngress ? 'teal' : 'muted'}
          label={isConfirmedNodeIngress ? t('gateways.scopeConfirmedNode') : t('gateways.scopeGatewayRaw')}
          size="sm"
        />
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <FormField id="ing-host" label={t('gateways.fieldHost')} required className="sm:col-span-2">
          <TextInput
            id="ing-host"
            monospace
            placeholder={t('gateways.placeholderHost')}
            value={state.host}
            onChange={(e) => update('host', e.target.value)}
          />
        </FormField>
        <FormField id="ing-port" label={t('gateways.fieldPort')} required>
          <TextInput
            id="ing-port"
            type="text"
            inputMode="numeric"
            monospace
            placeholder={getDefaultPortPlaceholder(state.protocol)}
            value={state.port}
            onChange={(e) => update('port', e.target.value)}
          />
        </FormField>
      </div>

      <IngressProtocolFields state={state} onUpdate={update} />

      {buildError ? <InlineAlertBanner severity="error" message={buildError} /> : null}

      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-line-divider pt-3">
        <span className="type-meta text-fg-muted">
          {isConfirmedNodeIngress ? t('gateways.scopeConfirmedHint') : t('gateways.scopeGatewayRawHint')}
        </span>
        <Button variant="secondary" size="sm" onClick={handleBuild}>
          {t('gateways.applyToRaw')}
        </Button>
      </div>
    </div>
  );
}
