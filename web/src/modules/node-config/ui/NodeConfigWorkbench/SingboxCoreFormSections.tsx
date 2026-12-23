import type { Schemas } from '@/api/types';
import { SingboxInboundsSection } from './SingboxInboundsSection';
import { SingboxRoutingSection } from './SingboxRoutingSection';
import { SingboxTransitIdentitySection } from './SingboxTransitIdentitySection';
import { TransitInboundsSection } from './TransitInboundsSection';

export interface SingboxCoreFormSectionsProps {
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

export function SingboxCoreFormSections({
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
}: SingboxCoreFormSectionsProps) {
  return (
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
  );
}

export default SingboxCoreFormSections;
