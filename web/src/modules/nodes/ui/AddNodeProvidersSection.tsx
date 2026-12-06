import type { CloudServerDTO, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { FormField, Select } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ProviderMetaFieldsEditor } from './ProviderMetaFieldsEditor';
import { ProviderServerPicker } from './ProviderServerPicker';

export interface AddNodeProvidersSectionProps {
  vmProviders: ProviderDTO[];
  dnsProviders: ProviderDTO[];
  ipProviderId: string;
  dnsProviderId: string;
  ipProviderMeta: Record<string, string>;
  dnsProviderMeta: Record<string, string>;
  selectedIpProvider?: ProviderDTO;
  selectedDnsProvider?: ProviderDTO;
  selectedIpDescriptor?: ProviderDescriptorDTO;
  selectedDnsDescriptor?: ProviderDescriptorDTO;
  nodePublicIpv4: string;
  nodePublicIpv6: string;
  serverDiscovery: {
    supported: boolean;
    expanded: boolean;
    servers: CloudServerDTO[];
    isLoading: boolean;
    isFetching: boolean;
    error: string | null;
    onExpand: () => void;
    refresh: () => void;
    onSelectServer: (server: CloudServerDTO) => void;
    onFillNodeIps: (ips: { public_ipv4?: string; public_ipv6?: string }) => void;
  };
  onIpProviderChange: (id: string) => void;
  onDnsProviderChange: (id: string) => void;
  onIpMetaChange: (meta: Record<string, string>) => void;
  onDnsMetaChange: (meta: Record<string, string>) => void;
}

export function AddNodeProvidersSection({
  vmProviders,
  dnsProviders,
  ipProviderId,
  dnsProviderId,
  ipProviderMeta,
  dnsProviderMeta,
  selectedIpProvider,
  selectedDnsProvider,
  selectedIpDescriptor,
  selectedDnsDescriptor,
  nodePublicIpv4,
  nodePublicIpv6,
  serverDiscovery,
  onIpProviderChange,
  onDnsProviderChange,
  onIpMetaChange,
  onDnsMetaChange,
}: AddNodeProvidersSectionProps) {
  const { t } = useI18n();

  return (
    <div className="flex flex-col gap-3">
      <span className="type-header text-fg-muted">{t('nodes.addDrawer.sectionProviders')}</span>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField id="add-node-ip-provider" label={t('nodes.addDrawer.vmIpProvider')} optional>
          <Select
            id="add-node-ip-provider"
            value={ipProviderId}
            onChange={(e) => onIpProviderChange(e.target.value)}
          >
            <option value="">{t('nodes.addDrawer.unbound')}</option>
            {vmProviders.map((p) => (
              <option key={p.id} value={String(p.id)}>
                {p.name} ({p.kind})
              </option>
            ))}
          </Select>
        </FormField>
        <FormField id="add-node-dns-provider" label={t('nodes.addDrawer.dnsProvider')} optional>
          <Select
            id="add-node-dns-provider"
            value={dnsProviderId}
            onChange={(e) => onDnsProviderChange(e.target.value)}
          >
            <option value="">{t('nodes.addDrawer.unbound')}</option>
            {dnsProviders.map((p) => (
              <option key={p.id} value={String(p.id)}>
                {p.name} ({p.kind})
              </option>
            ))}
          </Select>
        </FormField>
      </div>

      {ipProviderId && serverDiscovery.supported ? (
        <ProviderServerPicker
          idPrefix="add-node"
          expanded={serverDiscovery.expanded}
          servers={serverDiscovery.servers}
          selectedServerId={ipProviderMeta.server_id ?? ''}
          nodePublicIpv4={nodePublicIpv4}
          nodePublicIpv6={nodePublicIpv6}
          loading={serverDiscovery.isLoading}
          refreshing={serverDiscovery.isFetching}
          error={serverDiscovery.error}
          onExpand={serverDiscovery.onExpand}
          onRefresh={serverDiscovery.refresh}
          onSelectServer={serverDiscovery.onSelectServer}
          onFillNodeIps={serverDiscovery.onFillNodeIps}
        />
      ) : null}

      {ipProviderId ? (
        <ProviderMetaFieldsEditor
          key={`ip-${selectedIpProvider?.kind ?? ipProviderId}`}
          idPrefix="add-ip-meta"
          label={t('nodes.addDrawer.ipProviderMeta')}
          provider={selectedIpProvider}
          descriptor={selectedIpDescriptor}
          entries={ipProviderMeta}
          onChange={onIpMetaChange}
        />
      ) : null}

      {dnsProviderId ? (
        <ProviderMetaFieldsEditor
          key={`dns-${selectedDnsProvider?.kind ?? dnsProviderId}`}
          idPrefix="add-dns-meta"
          label={t('nodes.addDrawer.dnsProviderMeta')}
          provider={selectedDnsProvider}
          descriptor={selectedDnsDescriptor}
          entries={dnsProviderMeta}
          onChange={onDnsMetaChange}
        />
      ) : null}
    </div>
  );
}
