import { useMemo } from 'react';
import type { Schemas } from '@/api/types';
import { resolveXrayFormValues } from '../../model/nodeCoreModel';
import { TransitInboundsSection } from './TransitInboundsSection';
import { XrayClientInboundsSection } from './XrayClientInboundsSection';
import { XrayKeepaliveSection } from './XrayKeepaliveSection';
import { XrayRoutingSniffingSection } from './XrayRoutingSniffingSection';
import { XrayTransitIdentitySection } from './XrayTransitIdentitySection';

export interface XrayCoreFormSectionsProps {
  node?: Schemas['NodeDTO'];
  dnsProvider?: Pick<Schemas['ProviderDTO'], 'id' | 'name' | 'kind'>;
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
  dnsZonesError?: string | null;
  nodes?: readonly Schemas['NodeDTO'][];
  chains?: readonly Schemas['ChainDTO'][];
  coreConfig: Record<string, unknown>;
  savedCoreConfig?: Record<string, unknown>;
  realityPublicKey?: string;
  keygenPending: boolean;
  onGenerateKeypair: () => void;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function XrayCoreFormSections({
  node,
  dnsProvider,
  dnsZones,
  dnsZonesError,
  nodes,
  chains,
  coreConfig,
  savedCoreConfig,
  realityPublicKey,
  keygenPending,
  onGenerateKeypair,
  onChangeConfig,
}: XrayCoreFormSectionsProps) {
  const xrayValues = useMemo(() => resolveXrayFormValues(node, coreConfig), [node, coreConfig]);

  return (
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
  );
}

export default XrayCoreFormSections;
