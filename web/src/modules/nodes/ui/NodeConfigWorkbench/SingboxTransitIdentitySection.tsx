import { useMemo } from 'react';
import { useCopyFeedback } from '@/common/hooks/useCopyFeedback';
import { parseOptionalUnsignedInt } from '@/common/numericInput';
import { Button, Check, Copy, FormField, Key, Select, TextInput, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { updateTopConfigField } from '../../model/nodeCoreModel';
import { formatNodePortError } from '../../model/nodeNumericValidation';
import { resolveSingboxGlobalValues } from '../../model/singboxModel';
import { UnsignedIntInput } from './NumericFieldInput';

function truncateKey(value: string, head = 16, tail = 6): string {
  if (value.length <= head + tail + 1) return value;
  return `${value.slice(0, head)}…${value.slice(-tail)}`;
}

export interface SingboxTransitIdentitySectionProps {
  coreConfig: Record<string, unknown>;
  realityPublicKey?: string;
  keygenPending: boolean;
  onGenerateKeypair: () => void;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function SingboxTransitIdentitySection({
  coreConfig,
  realityPublicKey,
  keygenPending,
  onGenerateKeypair,
  onChangeConfig,
}: SingboxTransitIdentitySectionProps) {
  const { t } = useI18n();
  const { toast } = useToast();
  const { copiedKey, copy } = useCopyFeedback({
    onSuccess: () =>
      toast({
        severity: 'success',
        title: t('common.copied', { label: t('cores.xrayForm.generatedPublicKey') }),
      }),
    onError: () => toast({ severity: 'error', title: t('common.copyFailed') }),
  });
  const values = useMemo(() => resolveSingboxGlobalValues(coreConfig), [coreConfig]);
  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));

  const transitPortErr =
    coreConfig.transit_port !== undefined
      ? formatNodePortError(values.transit_port, t, { forbidApiPort: true })
      : undefined;

  return (
    <section
      id="sec-singbox-transit"
      data-testid="singbox-transit-section"
      className="flex flex-col gap-4 px-6 py-5"
    >
      <div className="flex flex-col gap-0.5">
        <h3 className="type-heading text-fg">{t('cores.xrayForm.transitIdentityTitle')}</h3>
        <p className="type-meta text-fg-secondary">{t('cores.singboxForm.transitIdentitySubtitle')}</p>
      </div>

      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
        <FormField id="sb-transit-transport" label={t('cores.xrayForm.transitTransport')}>
          <Select
            id="sb-transit-transport"
            value={values.transit_transport}
            onValueChange={(next) => update('transit_transport', next)}
            options={[
              { value: 'vision', label: 'VLESS Vision (TCP)' },
              { value: 'ws', label: 'WebSocket' },
              { value: 'grpc', label: 'gRPC' },
            ]}
          />
        </FormField>

        <FormField id="sb-transit-port" label={t('cores.xrayForm.transitPort')} error={transitPortErr}>
          <UnsignedIntInput
            id="sb-transit-port"
            allowClearToDefault
            maxLength={5}
            placeholder="8444"
            hasError={Boolean(transitPortErr)}
            value={String(values.transit_port)}
            onValueChange={(digits) => update('transit_port', parseOptionalUnsignedInt(digits))}
          />
        </FormField>

        {values.transit_transport === 'ws' ? (
          <FormField id="sb-transit-ws-path" label={t('cores.singboxForm.transitWsPathLabel')}>
            <TextInput
              id="sb-transit-ws-path"
              monospace
              value={values.transit_ws_path}
              onChange={(e) => update('transit_ws_path', e.target.value)}
            />
          </FormField>
        ) : null}

        {values.transit_transport === 'grpc' ? (
          <FormField id="sb-transit-grpc-svc" label={t('cores.singboxForm.transitGrpcServiceLabel')}>
            <TextInput
              id="sb-transit-grpc-svc"
              monospace
              value={values.transit_grpc_service_name}
              onChange={(e) => update('transit_grpc_service_name', e.target.value)}
            />
          </FormField>
        ) : null}
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-line-hairline bg-input/40 p-4">
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="text-[0.8125rem] font-medium text-fg">
            {t('cores.xrayForm.nodeRealityKeypairTitle')}
          </span>
          <div className="flex min-h-7 items-center gap-1.5">
            {realityPublicKey ? (
              <>
                <code
                  data-testid="singbox-reality-public-key"
                  translate="no"
                  title={realityPublicKey}
                  className="type-mono-sm text-fg-secondary"
                >
                  {truncateKey(realityPublicKey)}
                </code>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="size-7 shrink-0 p-0 text-fg-muted hover:text-fg"
                  data-testid="singbox-reality-public-key-copy"
                  aria-label={t('cores.xrayForm.copyRealityPublicKey')}
                  title={t('cores.xrayForm.copyRealityPublicKey')}
                  onClick={() => void copy('singbox-pub', realityPublicKey)}
                >
                  {copiedKey === 'singbox-pub' ? (
                    <Check size={13} className="text-ok" aria-hidden="true" />
                  ) : (
                    <Copy size={13} aria-hidden="true" />
                  )}
                </Button>
              </>
            ) : (
              <span className="type-meta text-fg-muted">{t('cores.xrayForm.nodeRealityKeypairUnset')}</span>
            )}
          </div>
        </div>

        <Button
          type="button"
          variant="secondary"
          size="sm"
          leftIcon={<Key size={14} />}
          loading={keygenPending}
          data-testid="singbox-generate-keypair-btn"
          onClick={onGenerateKeypair}
        >
          {keygenPending ? t('cores.xrayForm.generatingKeypair') : t('cores.xrayForm.generateKeypair')}
        </Button>
      </div>
    </section>
  );
}
