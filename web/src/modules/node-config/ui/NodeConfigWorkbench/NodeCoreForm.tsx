import { useMemo } from 'react';
import type { Schemas } from '@/api/types';
import { InlineAlertBanner } from '@/common/ui';
import { useI18n } from '@/i18n';
import { resolveHAProxyFormValues, resolveXrayFormValues } from '../../model/nodeCoreModel';
import { GenericCoreFieldsSection } from './GenericCoreFieldsSection';
import { HAProxyFrontendsSection } from './HAProxyFrontendsSection';
import { HAProxyLimitsSection } from './HAProxyLimitsSection';
import { HAProxyRoutingSection } from './HAProxyRoutingSection';
import { SingboxInboundsSection } from './SingboxInboundsSection';
import { SingboxRoutingSection } from './SingboxRoutingSection';
import { SingboxTransitIdentitySection } from './SingboxTransitIdentitySection';
import { TransitInboundsSection } from './TransitInboundsSection';
import { XrayClientInboundsSection } from './XrayClientInboundsSection';
import { XrayKeepaliveSection } from './XrayKeepaliveSection';
import { XrayRoutingSniffingSection } from './XrayRoutingSniffingSection';
import { XrayTransitIdentitySection } from './XrayTransitIdentitySection';

export interface NodeCoreFormProps {
  node?: Schemas['NodeDTO'];
  dnsProvider?: Pick<Schemas['ProviderDTO'], 'id' | 'name' | 'kind'>;
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
  dnsZonesError?: string | null;
  nodes?: readonly Schemas['NodeDTO'][];
  chains?: readonly Schemas['ChainDTO'][];
  coreType: string;
  coreConfig: Record<string, unknown>;
  savedCoreConfig?: Record<string, unknown>;
  coreSpec?: Schemas['CoreSpecDTO'];
  hasJsonError: boolean;
  realityPublicKey?: string;
  keygenPending: boolean;
  onGenerateKeypair: () => void;
  onChangeConfig: (next: Record<string, unknown>) => void;
  activeRawObjects: Record<string, string>;
  activeRawArrays: Record<string, string>;
  activeRawIntegers: Record<string, string>;
  objectFieldErrors: Record<string, string>;
  integerFieldErrors: Record<string, string>;
  onDriverFieldChange: (field: Schemas['CoreFieldMetadataDTO'], rawVal: unknown) => void;
  onObjectFieldChange: (field: Schemas['CoreFieldMetadataDTO'], text: string) => void;
  onStringArrayFieldChange: (field: Schemas['CoreFieldMetadataDTO'], text: string) => void;
  onIntegerFieldChange: (field: Schemas['CoreFieldMetadataDTO'], text: string) => void;
}

export function NodeCoreForm({
  node,
  dnsProvider,
  dnsZones,
  dnsZonesError,
  nodes,
  chains,
  coreType,
  coreConfig,
  savedCoreConfig,
  coreSpec,
  hasJsonError,
  realityPublicKey,
  keygenPending,
  onGenerateKeypair,
  onChangeConfig,
  activeRawObjects,
  activeRawArrays,
  activeRawIntegers,
  objectFieldErrors,
  integerFieldErrors,
  onDriverFieldChange,
  onObjectFieldChange,
  onStringArrayFieldChange,
  onIntegerFieldChange,
}: NodeCoreFormProps) {
  const { t } = useI18n();
  const isXray = coreType === 'xray';
  const isHaproxy = coreType === 'haproxy';
  const isSingbox = coreType === 'singbox';

  const xrayValues = useMemo(() => resolveXrayFormValues(node, coreConfig), [node, coreConfig]);
  const haproxyValues = useMemo(() => resolveHAProxyFormValues(coreConfig), [coreConfig]);

  return (
    <div className="flex min-w-0 flex-col divide-y divide-line-divider">
      {hasJsonError ? (
        <div className="px-6 py-3">
          <InlineAlertBanner severity="warning" message={t('nodes.workbench.jsonFormFallbackWarn')} />
        </div>
      ) : null}

      {isXray ? (
        <>
          <XrayClientInboundsSection
            node={node}
            dnsProvider={dnsProvider}
            dnsZones={dnsZones}
            dnsZonesError={dnsZonesError}
            nodes={nodes}
            chains={chains}
            coreConfig={coreConfig}
            savedCoreConfig={savedCoreConfig}
            onChangeConfig={onChangeConfig}
          />
          <XrayTransitIdentitySection
            node={node}
            dnsProvider={dnsProvider}
            dnsZones={dnsZones}
            dnsZonesError={dnsZonesError}
            values={xrayValues}
            realityPublicKey={realityPublicKey ?? node?.reality_public_key}
            coreConfig={coreConfig}
            onChangeConfig={onChangeConfig}
            keygenPending={keygenPending}
            onGenerateKeypair={onGenerateKeypair}
          />
          <TransitInboundsSection
            coreKind="xray"
            node={node}
            dnsZones={dnsZones}
            chains={chains}
            coreConfig={coreConfig}
            savedCoreConfig={savedCoreConfig}
            onChangeConfig={onChangeConfig}
          />
          <XrayKeepaliveSection values={xrayValues} coreConfig={coreConfig} onChangeConfig={onChangeConfig} />
          <XrayRoutingSniffingSection
            values={xrayValues}
            coreConfig={coreConfig}
            onChangeConfig={onChangeConfig}
          />
        </>
      ) : isHaproxy ? (
        <>
          <HAProxyFrontendsSection
            values={haproxyValues}
            coreConfig={coreConfig}
            onChangeConfig={onChangeConfig}
          />
          <HAProxyLimitsSection
            values={haproxyValues}
            coreConfig={coreConfig}
            onChangeConfig={onChangeConfig}
          />
          <HAProxyRoutingSection
            values={haproxyValues}
            coreConfig={coreConfig}
            onChangeConfig={onChangeConfig}
          />
        </>
      ) : isSingbox ? (
        <>
          <SingboxInboundsSection
            node={node}
            dnsProvider={dnsProvider}
            dnsZones={dnsZones}
            dnsZonesError={dnsZonesError}
            nodes={nodes}
            chains={chains}
            coreConfig={coreConfig}
            savedCoreConfig={savedCoreConfig}
            onChangeConfig={onChangeConfig}
          />
          <SingboxTransitIdentitySection
            node={node}
            coreConfig={coreConfig}
            realityPublicKey={realityPublicKey ?? node?.reality_public_key}
            keygenPending={keygenPending}
            onGenerateKeypair={onGenerateKeypair}
            onChangeConfig={onChangeConfig}
          />
          <TransitInboundsSection
            coreKind="singbox"
            node={node}
            dnsZones={dnsZones}
            chains={chains}
            coreConfig={coreConfig}
            savedCoreConfig={savedCoreConfig}
            onChangeConfig={onChangeConfig}
          />
          <SingboxRoutingSection coreConfig={coreConfig} onChangeConfig={onChangeConfig} />
        </>
      ) : (
        <div className="p-6">
          <GenericCoreFieldsSection
            coreSpec={coreSpec}
            coreConfig={coreConfig}
            activeRawObjects={activeRawObjects}
            activeRawArrays={activeRawArrays}
            activeRawIntegers={activeRawIntegers}
            objectFieldErrors={objectFieldErrors}
            integerFieldErrors={integerFieldErrors}
            onDriverFieldChange={onDriverFieldChange}
            onObjectFieldChange={onObjectFieldChange}
            onStringArrayFieldChange={onStringArrayFieldChange}
            onIntegerFieldChange={onIntegerFieldChange}
          />
        </div>
      )}
    </div>
  );
}
