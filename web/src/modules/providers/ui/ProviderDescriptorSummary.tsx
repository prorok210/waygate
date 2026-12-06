import type { ProviderDescriptorDTO } from '@/api/types';
import { StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface ProviderDescriptorSummaryProps {
  descriptor: ProviderDescriptorDTO;
  subtitle?: string;
}

export function ProviderDescriptorSummary({ descriptor, subtitle }: ProviderDescriptorSummaryProps) {
  const { t } = useI18n();

  return (
    <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface p-3.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="type-table text-fg">{descriptor.display_name}</span>
        <StatusBadge
          tone={descriptor.source === 'plugin' ? 'violet' : 'info'}
          label={descriptor.source === 'plugin' ? t('providers.sourcePlugin') : t('providers.sourceBuiltin')}
          size="sm"
        />
      </div>
      <p className="type-meta text-fg-secondary">{subtitle ?? descriptor.description}</p>
      <div className="flex flex-wrap gap-1.5">
        {descriptor.capabilities.can_allocate_ip ? (
          <StatusBadge tone="teal" label={t('providers.capAllocateIp')} size="sm" />
        ) : null}
        {descriptor.capabilities.can_rotate_ip ? (
          <StatusBadge tone="teal" label={t('providers.capRotateIp')} size="sm" />
        ) : null}
        {descriptor.capabilities.can_reboot_server ? (
          <StatusBadge tone="violet" label={t('providers.capRebootVm')} size="sm" />
        ) : null}
        {descriptor.capabilities.can_discover_servers ? (
          <StatusBadge tone="teal" label={t('providers.capDiscoverServers')} size="sm" />
        ) : null}
        {descriptor.capabilities.can_manage_dns ? (
          <StatusBadge tone="ok" label={t('providers.capManageDns')} size="sm" />
        ) : null}
        {descriptor.capabilities.can_manage_txt ? (
          <StatusBadge tone="info" label={t('providers.capManageTxt')} size="sm" />
        ) : null}
        {descriptor.capabilities.requires_manual_ip ? (
          <StatusBadge tone="muted" label={t('providers.capManualIp')} size="sm" />
        ) : null}
      </div>
    </div>
  );
}
