import { cn } from '@/common/cn';
import { Chevron, FormField, NavSettings, Pill, PillLabel, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface NodeOptionalSettingsSectionProps {
  open: boolean;
  onToggle: () => void;
  disabled?: boolean;
  configuredCount: number;
  showPrivateIp?: boolean;
  hostLabelBase: string;
  publicDomain: string;
  isIpLockedByProvider?: boolean;
  hasSelectedVmServer?: boolean;
  isDnsLockedByProvider?: boolean;
  wgIp?: string;
  publicIpv4?: string;
  publicIpv6?: string;
  onHostLabelBaseChange: (val: string) => void;
  onPublicDomainChange: (val: string) => void;
  onWgIpChange?: (val: string) => void;
  onPublicIpv4Change?: (val: string) => void;
  onPublicIpv6Change?: (val: string) => void;
}

export function NodeOptionalSettingsSection({
  open,
  onToggle,
  disabled = false,
  configuredCount,
  showPrivateIp = false,
  hostLabelBase,
  publicDomain,
  isIpLockedByProvider = false,
  hasSelectedVmServer = false,
  isDnsLockedByProvider = false,
  wgIp = '',
  publicIpv4 = '',
  publicIpv6 = '',
  onHostLabelBaseChange,
  onPublicDomainChange,
  onWgIpChange,
  onPublicIpv4Change,
  onPublicIpv6Change,
}: NodeOptionalSettingsSectionProps) {
  const { t } = useI18n();

  return (
    <div data-testid="node-optional-settings" className="flex flex-col border-t border-line-hairline pt-3">
      <button
        type="button"
        aria-expanded={open}
        data-testid="node-settings-toggle"
        disabled={disabled}
        onClick={onToggle}
        className="-mx-2.5 flex w-[calc(100%+1.25rem)] items-center justify-between gap-3 rounded-md px-2.5 py-2 text-left transition-colors hover:bg-surface/70 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring disabled:cursor-not-allowed disabled:opacity-50"
      >
        <span className="flex min-w-0 items-center gap-2.5">
          <NavSettings size={15} className="shrink-0 text-fg-secondary" />
          <span className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
            <span className="text-[0.8125rem] font-medium text-fg-secondary">
              {t('nodes.addDrawer.reversePresetToggle')}
            </span>
            <span className="type-meta text-fg-muted">{t('nodes.addDrawer.reversePresetSubtitle')}</span>
          </span>
        </span>
        <span className="flex shrink-0 items-center gap-2">
          {configuredCount > 0 ? (
            <Pill size="sm" className="border-accent/40 bg-accent-tint text-accent-signal">
              <PillLabel>
                {t('nodes.addDrawer.reversePresetConfiguredCount', { count: configuredCount })}
              </PillLabel>
            </Pill>
          ) : (
            <span className="type-meta text-fg-muted">{t('nodes.addDrawer.reversePresetOptionalTag')}</span>
          )}
          <Chevron
            size={15}
            className={cn(
              'text-fg-secondary transition-transform duration-150 ease-out',
              open && 'rotate-180',
            )}
          />
        </span>
      </button>

      {open ? (
        <div className="flex flex-col gap-4 pt-3">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField
              id="add-node-label-base"
              label={t('nodes.addDrawer.hostLabelBase')}
              helperText={t('nodes.addDrawer.hostLabelHelper')}
              optional
              optionalLabel={t('common.optional')}
            >
              <TextInput
                id="add-node-label-base"
                placeholder="DE Edge"
                disabled={disabled}
                value={hostLabelBase}
                onChange={(e) => onHostLabelBaseChange(e.target.value)}
              />
            </FormField>

            <FormField
              id="add-node-domain"
              label={t('nodes.addDrawer.publicHostname')}
              helperText={isDnsLockedByProvider ? t('nodes.addDrawer.publicHostnameSyncedHelper') : undefined}
              optional
              optionalLabel={t('common.optional')}
            >
              <TextInput
                id="add-node-domain"
                placeholder={
                  isDnsLockedByProvider
                    ? t('nodes.addDrawer.publicHostnameManagedPlaceholder')
                    : 'edge-eu-01.example.com'
                }
                monospace
                disabled={disabled || isDnsLockedByProvider}
                value={publicDomain}
                onChange={(e) => onPublicDomainChange(e.target.value)}
              />
            </FormField>
          </div>

          <div className={cn('grid grid-cols-1 gap-3', showPrivateIp ? 'sm:grid-cols-3' : 'sm:grid-cols-2')}>
            {showPrivateIp ? (
              <FormField
                id="add-node-wg-ip"
                label={t('nodes.addDrawer.wgIp')}
                helperText={t('nodes.addDrawer.wgIpHelper')}
                optional
                optionalLabel={t('common.optional')}
              >
                <TextInput
                  id="add-node-wg-ip"
                  placeholder="10.250.0.11"
                  monospace
                  disabled={disabled}
                  value={wgIp}
                  onChange={(e) => onWgIpChange?.(e.target.value)}
                />
              </FormField>
            ) : null}
            <FormField
              id="add-node-ipv4"
              label={t('nodes.addDrawer.publicIpv4')}
              helperText={isIpLockedByProvider ? t('nodes.addDrawer.publicIpManagedHelper') : undefined}
              optional
              optionalLabel={t('common.optional')}
            >
              <TextInput
                id="add-node-ipv4"
                placeholder={
                  isIpLockedByProvider
                    ? hasSelectedVmServer
                      ? t('nodes.addDrawer.publicIpNotAssignedPlaceholder')
                      : t('nodes.addDrawer.publicIpManagedPlaceholder')
                    : '198.51.100.11'
                }
                monospace
                disabled={disabled || isIpLockedByProvider}
                value={publicIpv4}
                onChange={(e) => onPublicIpv4Change?.(e.target.value)}
              />
            </FormField>
            <FormField
              id="add-node-ipv6"
              label={t('nodes.addDrawer.publicIpv6')}
              helperText={isIpLockedByProvider ? t('nodes.addDrawer.publicIpManagedHelper') : undefined}
              optional
              optionalLabel={t('common.optional')}
            >
              <TextInput
                id="add-node-ipv6"
                placeholder={
                  isIpLockedByProvider
                    ? hasSelectedVmServer
                      ? t('nodes.addDrawer.publicIpNotAssignedPlaceholder')
                      : t('nodes.addDrawer.publicIpManagedPlaceholder')
                    : '2001:db8::11'
                }
                monospace
                disabled={disabled || isIpLockedByProvider}
                value={publicIpv6}
                onChange={(e) => onPublicIpv6Change?.(e.target.value)}
              />
            </FormField>
          </div>
        </div>
      ) : null}
    </div>
  );
}
