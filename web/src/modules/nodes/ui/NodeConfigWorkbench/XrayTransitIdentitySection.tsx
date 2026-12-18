import { useState } from 'react';
import type { NodeDTO, ProviderDTO, ProviderZoneDTO, XraySecurityMode } from '@/api/types';
import { useCopyFeedback } from '@/common/hooks/useCopyFeedback';
import { parseOptionalUnsignedInt } from '@/common/numericInput';
import {
  Button,
  Check,
  Copy,
  FormField,
  Key,
  SegmentedControl,
  Select,
  TextInput,
  useToast,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  parseShortIdsInput,
  setXrayTransitSecurityModeConfig,
  updateTopConfigField,
  type XrayResolvedConfig,
} from '../../model/nodeCoreModel';
import { formatNodePortError } from '../../model/nodeNumericValidation';
import { UnsignedIntInput } from './NumericFieldInput';
import { XrayTransitTlsFields } from './XrayTransitTlsFields';
import { XrayTransitTransportFields } from './XrayTransitTransportFields';

function truncateKey(value: string, head = 16, tail = 6): string {
  if (value.length <= head + tail + 1) return value;
  return `${value.slice(0, head)}…${value.slice(-tail)}`;
}

export interface XrayTransitIdentitySectionProps {
  node?: NodeDTO;
  dnsProvider?: Pick<ProviderDTO, 'id' | 'name' | 'kind'>;
  dnsZones?: readonly ProviderZoneDTO[];
  dnsZonesError?: string | null;
  values: XrayResolvedConfig;
  realityPublicKey?: string;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
  keygenPending: boolean;
  onGenerateKeypair: () => void;
}

export function XrayTransitIdentitySection({
  node,
  dnsProvider,
  dnsZones,
  dnsZonesError,
  values,
  realityPublicKey,
  coreConfig,
  onChangeConfig,
  keygenPending,
  onGenerateKeypair,
}: XrayTransitIdentitySectionProps) {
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
  const [shortIdsDraft, setShortIdsDraft] = useState<string | null>(null);
  const shortIdsDisplay = shortIdsDraft ?? values.short_ids.join(', ');

  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));
  const transitPortErr =
    coreConfig.transit_port !== undefined
      ? formatNodePortError(values.transit_port, t, { forbidApiPort: true })
      : undefined;
  const coverPortErr =
    coreConfig.cover_tls_port !== undefined
      ? formatNodePortError(values.cover_tls_port, t, { forbidApiPort: true })
      : undefined;

  return (
    <section id="sec-transit-identity" className="flex flex-col gap-4 px-6 py-5">
      <div className="flex flex-col gap-0.5">
        <h3 className="type-heading text-fg">{t('cores.xrayForm.transitIdentityTitle')}</h3>
        <p className="type-meta text-fg-secondary">{t('cores.xrayForm.transitIdentitySubtitle')}</p>
      </div>

      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
        <FormField id="core-xray-transit-transport" label={t('cores.xrayForm.transitTransport')}>
          <Select
            id="core-xray-transit-transport"
            value={values.transit_transport}
            onChange={(e) => update('transit_transport', e.target.value)}
          >
            <option value="xhttp">XHTTP</option>
            <option value="vision">VLESS Vision</option>
            <option value="ws">WebSocket</option>
            <option value="grpc">gRPC</option>
            <option value="httpupgrade">HTTPUpgrade</option>
          </Select>
        </FormField>

        <FormField id="core-xray-transit-security-mode" label={t('cores.xrayForm.transitSecurityModeLabel')}>
          <div className="flex h-11 items-center md:h-9">
            <SegmentedControl<XraySecurityMode>
              aria-label={t('cores.xrayForm.transitSecurityModeLabel')}
              size="sm"
              className="w-fit"
              value={values.transit_security_mode}
              onValueChange={(nextMode) =>
                onChangeConfig(setXrayTransitSecurityModeConfig(coreConfig, nextMode))
              }
              options={[
                { value: 'reality', label: t('cores.xrayForm.transitSecurityReality') },
                { value: 'tls', label: t('cores.xrayForm.transitSecurityTls') },
                { value: 'none', label: t('cores.xrayForm.transitSecurityNone') },
              ]}
            />
          </div>
        </FormField>

        <FormField id="core-xray-transit-port" label={t('cores.xrayForm.transitPort')} error={transitPortErr}>
          <UnsignedIntInput
            id="core-xray-transit-port"
            allowClearToDefault
            maxLength={5}
            placeholder="8444"
            hasError={Boolean(transitPortErr)}
            value={String(values.transit_port)}
            onValueChange={(digits) => update('transit_port', parseOptionalUnsignedInt(digits))}
          />
        </FormField>
      </div>

      <XrayTransitTransportFields values={values} coreConfig={coreConfig} onChangeConfig={onChangeConfig} />

      {values.transit_security_mode !== 'reality' ? (
        <XrayTransitTlsFields
          values={values}
          node={node}
          dnsProvider={dnsProvider}
          dnsZones={dnsZones}
          dnsZonesError={dnsZonesError}
          coreConfig={coreConfig}
          onChangeConfig={onChangeConfig}
        />
      ) : null}

      <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-input/40 p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 flex-col gap-0.5">
            <span className="text-[0.8125rem] font-medium text-fg">
              {t('cores.xrayForm.nodeRealityKeypairTitle')}
            </span>
            <div className="flex min-h-7 items-center gap-1.5">
              {realityPublicKey ? (
                <>
                  <code
                    data-testid="xray-reality-public-key"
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
                    data-testid="xray-reality-public-key-copy"
                    aria-label={t('cores.xrayForm.copyRealityPublicKey')}
                    title={t('cores.xrayForm.copyRealityPublicKey')}
                    onClick={() => void copy('xray-pub', realityPublicKey)}
                  >
                    {copiedKey === 'xray-pub' ? (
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
            onClick={onGenerateKeypair}
          >
            {keygenPending ? t('cores.xrayForm.generatingKeypair') : t('cores.xrayForm.generateKeypair')}
          </Button>
        </div>

        <div className="grid grid-cols-1 gap-3.5 border-t border-line-divider pt-3 sm:grid-cols-4">
          <FormField
            id="core-xray-cover-port"
            label={t('cores.xrayForm.coverTlsPort')}
            helperText={t('cores.xrayForm.transitCoverPortHint')}
            error={coverPortErr}
          >
            <UnsignedIntInput
              id="core-xray-cover-port"
              allowClearToDefault
              maxLength={5}
              placeholder="9443"
              hasError={Boolean(coverPortErr)}
              value={String(values.cover_tls_port)}
              onValueChange={(digits) => update('cover_tls_port', parseOptionalUnsignedInt(digits))}
            />
          </FormField>

          <FormField
            id="core-xray-reality-sni"
            label={t('cores.xrayForm.nodeDefaultRealitySni')}
            helperText={t('cores.xrayForm.nodeDefaultRealitySniHint')}
          >
            <TextInput
              id="core-xray-reality-sni"
              monospace
              placeholder="cdn.example.com"
              value={values.reality_sni}
              onChange={(e) => update('reality_sni', e.target.value)}
            />
          </FormField>

          <FormField
            id="core-xray-short-ids"
            label={t('cores.xrayForm.nodeDefaultShortIds')}
            helperText={t('cores.xrayForm.shortIdsHint')}
          >
            <TextInput
              id="core-xray-short-ids"
              monospace
              placeholder="01020304, a1b2c3d4"
              value={shortIdsDisplay}
              onChange={(e) => {
                setShortIdsDraft(e.target.value);
                const parsed = parseShortIdsInput(e.target.value);
                update('short_ids', parsed.length > 0 ? parsed : undefined);
              }}
              onBlur={() => setShortIdsDraft(null)}
            />
          </FormField>

          <FormField id="core-xray-fingerprint" label={t('cores.xrayForm.nodeDefaultFingerprint')}>
            <Select
              id="core-xray-fingerprint"
              value={values.client_fingerprint}
              onChange={(e) => update('client_fingerprint', e.target.value)}
            >
              <option value="firefox">{t('cores.xrayForm.fingerprintFirefoxDefault')}</option>
              <option value="chrome">Chrome</option>
              <option value="safari">Safari</option>
              <option value="ios">iOS</option>
              <option value="android">Android</option>
              <option value="edge">Edge</option>
              <option value="random">Random</option>
              <option value="randomized">Randomized</option>
            </Select>
          </FormField>
        </div>
      </div>
    </section>
  );
}
