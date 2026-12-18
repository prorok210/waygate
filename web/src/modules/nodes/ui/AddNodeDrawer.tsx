import type { InstalledCoreInfoDTO, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  CoreHaproxy,
  CoreSingbox,
  CoreXray,
  Dialog,
  FormField,
  InlineAlertBanner,
  Pill,
  PillLabel,
  SegmentedControl,
  StatusBadge,
  Switch,
  Terminal,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { type ProbeAutoFilledField, useAddNodeForm } from '../hooks/useAddNodeForm';
import { useReverseJoinToken } from '../hooks/useReverseJoinToken';
import { AddNodeProvidersSection } from './AddNodeProvidersSection';
import { NodeJoinCommandDialog } from './NodeJoinCommandDialog';
import { NodeOptionalSettingsSection } from './NodeOptionalSettingsSection';
import { ReverseTunnelJoinSection } from './ReverseTunnelJoinSection';

export interface AddNodeDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated?: (node: NodeDTO) => void;
}

function formatCoreChipName(coreType: string): string {
  if (coreType === 'xray') return 'Xray';
  if (coreType === 'haproxy') return 'HAProxy';
  if (coreType === 'singbox') return 'sing-box';
  return coreType;
}

function InstalledCoreChip({ core }: { core: InstalledCoreInfoDTO }) {
  const { t } = useI18n();
  const displayName = formatCoreChipName(core.type);
  const label = core.available
    ? core.version
      ? t('nodes.installedCores.installedWithVersion', { core: displayName, version: core.version })
      : t('nodes.installedCores.installed', { core: displayName })
    : t('nodes.installedCores.notInstalled', { core: displayName });

  return (
    <Pill
      size="md"
      data-testid={`probe-core-chip-${core.type}`}
      icon={
        core.type === 'haproxy' ? (
          <CoreHaproxy size={12} />
        ) : core.type === 'singbox' ? (
          <CoreSingbox size={12} />
        ) : (
          <CoreXray size={12} />
        )
      }
      className={cn(
        'mono',
        core.available
          ? core.type === 'haproxy'
            ? 'border-series-orchid/35 bg-orchid-tint text-series-orchid'
            : core.type === 'singbox'
              ? 'border-series-violet/35 bg-violet-tint text-series-violet'
              : 'border-series-teal/35 bg-teal-tint text-series-teal'
          : 'border-line-hairline bg-input text-fg-muted',
      )}
    >
      <PillLabel>{label}</PillLabel>
      {core.managed ? (
        <span className="rounded-sm bg-elevated px-1 text-[0.6875rem] text-fg-secondary">
          {t('nodes.installedCores.managedTag')}
        </span>
      ) : null}
    </Pill>
  );
}

export function AddNodeDrawer({ open, onOpenChange, onCreated }: AddNodeDrawerProps) {
  const { t } = useI18n();
  const form = useAddNodeForm({ open, onOpenChange, onCreated });
  const join = useReverseJoinToken();
  const { fields, errors, probe } = form;
  const isReverseMode = join.connectionMode === 'reverse';
  const reverseControlsDisabled =
    isReverseMode && ((!join.loadingStatus && !join.tunnelEnabled) || join.isGenerating);

  const autoFilledFieldLabels: Record<ProbeAutoFilledField, string> = {
    publicIpv4: t('nodes.addDrawer.publicIpv4'),
    publicIpv6: t('nodes.addDrawer.publicIpv6'),
    wgIp: t('nodes.addDrawer.wgIp'),
  };

  const probeActiveCoreLabel = probe.result
    ? !probe.result.core_configured || probe.result.core_type === 'none'
      ? t('nodes.coreStatus.notConfigured')
      : probe.result.core_type === 'xray'
        ? probe.result.core_running
          ? t('nodes.coreStatus.xrayRunning')
          : t('nodes.coreStatus.xrayDown')
        : probe.result.core_type === 'haproxy'
          ? probe.result.core_running
            ? t('nodes.coreStatus.haproxyRunning')
            : t('nodes.coreStatus.haproxyDown')
          : probe.result.core_type === 'singbox'
            ? probe.result.core_running
              ? t('nodes.coreStatus.singboxRunning')
              : t('nodes.coreStatus.singboxDown')
            : probe.result.core_type
    : '';

  const probeHostSummary = probe.result
    ? [
        probe.result.distro || probe.result.os,
        probe.result.os && probe.result.arch ? `${probe.result.os}/${probe.result.arch}` : probe.result.arch,
      ]
        .filter(Boolean)
        .join(' · ')
    : '';

  const handleGenerateJoin = () => {
    if (!join.tunnelEnabled || join.isGenerating) return;
    join.handleGenerate(form.buildJoinTokenPayload(), form.presetSummaryTags, () => {
      form.resetForm();
      onOpenChange(false);
    });
  };

  return (
    <>
      <Dialog
        open={open && !join.generated}
        onOpenChange={(next) => {
          if (!next) {
            form.resetForm();
            join.reset();
          }
          onOpenChange(next);
        }}
        size="lg"
        title={t('nodes.addDrawer.title')}
        description={t('nodes.addDrawer.subtitle')}
        bodyClassName="flex flex-col overflow-hidden p-0"
        dirty={form.isDirty}
        dirtyMessage={t('common.unsavedChanges')}
        keepEditingLabel={t('common.keepEditing')}
        discardLabel={t('common.discardChanges')}
        closeLabel={t('common.dialog.closeAria')}
        footer={({ requestClose }) => (
          <div className="flex w-full flex-wrap items-center justify-between gap-3">
            <div
              className={cn('flex items-center gap-2 select-none', reverseControlsDisabled && 'opacity-50')}
            >
              <Switch
                id="add-node-enabled"
                checked={fields.enabled}
                disabled={reverseControlsDisabled}
                onCheckedChange={fields.setEnabled}
                aria-label={t('nodes.addDrawer.enabledOnCreation')}
              />
              <label
                htmlFor="add-node-enabled"
                className={cn(
                  'text-[0.8125rem] text-fg',
                  reverseControlsDisabled ? 'cursor-not-allowed' : 'cursor-pointer',
                )}
              >
                {t('nodes.addDrawer.enabledOnCreation')}
              </label>
            </div>

            <div className="flex items-center gap-2">
              {isReverseMode ? (
                <>
                  <Button variant="secondary" size="md" onClick={requestClose}>
                    {t('nodes.dialogs.cancel')}
                  </Button>
                  <Button
                    type="button"
                    variant="primary"
                    size="md"
                    data-testid="generate-join-command-btn"
                    leftIcon={<Terminal size={15} />}
                    loading={join.isGenerating}
                    disabled={!join.tunnelEnabled}
                    onClick={handleGenerateJoin}
                  >
                    {join.isGenerating
                      ? t('nodes.addDrawer.reverseGenerating')
                      : t('nodes.addDrawer.reverseGenerateBtn')}
                  </Button>
                </>
              ) : (
                <>
                  <Button variant="secondary" size="md" onClick={requestClose}>
                    {t('nodes.dialogs.cancel')}
                  </Button>
                  <Button variant="primary" size="md" loading={form.isSubmitting} onClick={form.handleSubmit}>
                    {t('nodes.addDrawer.createNode')}
                  </Button>
                </>
              )}
            </div>
          </div>
        )}
      >
        <div className="shrink-0 border-b border-line-hairline px-6 py-3">
          <SegmentedControl
            value={join.connectionMode}
            onValueChange={join.setConnectionMode}
            aria-label={t('nodes.addDrawer.connectionModeAria')}
            size="md"
            options={[
              { value: 'reverse', label: t('nodes.addDrawer.modeReverseTab') },
              { value: 'direct', label: t('nodes.addDrawer.modeDirectTab') },
            ]}
          />
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
          <form
            className="flex flex-col gap-4"
            noValidate
            onSubmit={(e) => {
              e.preventDefault();
              if (isReverseMode) {
                handleGenerateJoin();
              } else {
                form.handleSubmit();
              }
            }}
          >
            {isReverseMode ? (
              <ReverseTunnelJoinSection
                tunnelEnabled={join.tunnelEnabled}
                loadingStatus={join.loadingStatus}
                nodeName={fields.name}
                onNodeNameChange={fields.setName}
                ttlMinutes={join.ttlMinutes}
                onTtlMinutesChange={join.setTtlMinutes}
                hideActions
                generated={null}
                remainingSec={0}
                isExpired={false}
                copied={false}
                error={join.error}
                isGenerating={join.isGenerating}
                isRevoking={false}
                onGenerate={handleGenerateJoin}
                onRevoke={join.handleRevoke}
                onCopy={join.handleCopyCommand}
              />
            ) : (
              <div className="flex flex-col gap-4">
                {errors.submitError ? (
                  <InlineAlertBanner severity="error" message={errors.submitError} />
                ) : null}

                <p className="text-[0.8125rem] leading-relaxed text-fg-secondary">
                  {t('nodes.addDrawer.agentFirstNotice')}
                </p>

                <FormField
                  id="add-node-name"
                  label={t('nodes.addDrawer.nodeName')}
                  required
                  error={errors.nameError ?? undefined}
                >
                  <TextInput
                    id="add-node-name"
                    placeholder="edge-eu-01"
                    monospace
                    value={fields.name}
                    hasError={Boolean(errors.nameError)}
                    onChange={(e) => fields.setName(e.target.value)}
                  />
                </FormField>

                <FormField
                  id="add-node-agent-addr"
                  label={t('nodes.addDrawer.agentAddr')}
                  required
                  helperText={t('nodes.addDrawer.agentAddrHelper')}
                  error={errors.agentAddrError ?? undefined}
                >
                  <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                    <div className="min-w-0 flex-1">
                      <TextInput
                        id="add-node-agent-addr"
                        placeholder="10.250.0.11:9223"
                        monospace
                        value={fields.agentAddr}
                        hasError={Boolean(errors.agentAddrError)}
                        onChange={(e) => fields.setAgentAddr(e.target.value)}
                      />
                    </div>
                    <Button
                      type="button"
                      variant="secondary"
                      size="md"
                      loading={probe.isPending}
                      onClick={probe.checkAgent}
                      className="shrink-0 whitespace-nowrap"
                    >
                      {probe.isPending ? t('nodes.addDrawer.checkingAgent') : t('nodes.addDrawer.checkAgent')}
                    </Button>
                  </div>
                </FormField>

                {probe.error ? <InlineAlertBanner severity="error" message={probe.error} /> : null}

                {probe.result ? (
                  <div
                    data-testid="agent-probe-result"
                    role="status"
                    className="flex flex-col gap-2.5 rounded-md border border-ok/35 bg-ok-tint/35 px-3.5 py-3"
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <StatusBadge tone="ok" label={t('nodes.addDrawer.probeReachable')} size="sm" />
                      {probe.result.agent_version ? (
                        <span translate="no" className="type-mono-sm text-fg">
                          {t('nodes.addDrawer.probeVersion', { version: probe.result.agent_version })}
                        </span>
                      ) : null}
                      <span className="type-mono-sm text-fg-secondary">
                        {t('nodes.addDrawer.probeActiveCore', { core: probeActiveCoreLabel })}
                      </span>
                    </div>

                    {probe.result.hostname || probeHostSummary ? (
                      <p translate="no" className="type-mono-sm text-fg-secondary">
                        {probe.result.hostname && probeHostSummary
                          ? t('nodes.addDrawer.probeHostLine', {
                              hostname: probe.result.hostname,
                              os: probeHostSummary,
                            })
                          : probe.result.hostname || probeHostSummary}
                      </p>
                    ) : null}

                    <div data-testid="probe-installed-cores" className="flex flex-wrap items-center gap-1.5">
                      {probe.result.installed_cores.length > 0 ? (
                        probe.result.installed_cores.map((core) => (
                          <InstalledCoreChip key={core.type} core={core} />
                        ))
                      ) : (
                        <span className="type-meta text-fg-muted">
                          {t('nodes.installedCores.noneDetected')}
                        </span>
                      )}
                    </div>

                    {probe.autoFilledFields.length > 0 ? (
                      <p className="type-meta text-ok">
                        {t('nodes.addDrawer.probeAutoFilled', {
                          fields: probe.autoFilledFields.map((key) => autoFilledFieldLabels[key]).join(', '),
                        })}
                      </p>
                    ) : null}

                    {probe.preservedUserFields ? (
                      <p className="type-meta text-fg-secondary">
                        {t('nodes.addDrawer.probeAutoFillPreserved')}
                      </p>
                    ) : null}
                  </div>
                ) : null}
              </div>
            )}

            <AddNodeProvidersSection
              idPrefix="add-node"
              disabled={reverseControlsDisabled}
              allProviders={form.allProviders}
              descriptorByKind={form.descriptorByKind}
              ipProviderId={fields.ipProviderId}
              dnsProviderId={fields.dnsProviderId}
              ipProviderMeta={fields.ipProviderMeta}
              dnsProviderMeta={fields.dnsProviderMeta}
              selectedIpProvider={form.selectedIpProvider}
              selectedDnsProvider={form.selectedDnsProvider}
              selectedIpDescriptor={form.selectedIpDescriptor}
              selectedDnsDescriptor={form.selectedDnsDescriptor}
              nodeNameHint={fields.name}
              nodePublicDomain={fields.publicDomain}
              nodePublicIpv4={fields.publicIpv4}
              nodePublicIpv6={fields.publicIpv6}
              serverDiscovery={form.serverDiscovery}
              dnsZones={form.dnsZones}
              onIpProviderChange={fields.setIpProviderId}
              onDnsProviderChange={fields.setDnsProviderId}
              onIpMetaChange={fields.setIpProviderMeta}
              onDnsMetaChange={fields.setDnsProviderMeta}
            />

            <NodeOptionalSettingsSection
              open={form.settingsOpen}
              onToggle={form.toggleSettingsOpen}
              disabled={reverseControlsDisabled}
              configuredCount={isReverseMode ? form.manualReverseCount : form.manualDirectCount}
              showPrivateIp={!isReverseMode}
              hostLabelBase={fields.hostLabelBase}
              publicDomain={fields.publicDomain}
              isIpLockedByProvider={fields.isIpLockedByProvider}
              hasSelectedVmServer={fields.hasSelectedVmServer}
              isDnsLockedByProvider={fields.isDnsLockedByProvider}
              wgIp={fields.wgIp}
              publicIpv4={fields.publicIpv4}
              publicIpv6={fields.publicIpv6}
              onHostLabelBaseChange={fields.setHostLabelBase}
              onPublicDomainChange={fields.setPublicDomain}
              onWgIpChange={fields.setWgIp}
              onPublicIpv4Change={fields.setPublicIpv4}
              onPublicIpv6Change={fields.setPublicIpv6}
            />
          </form>
        </div>
      </Dialog>

      <NodeJoinCommandDialog
        open={Boolean(join.generated)}
        onOpenChange={(next) => {
          if (!next) {
            join.clearGenerated();
          }
        }}
        generated={join.generated}
        appliedPresetTags={join.appliedPresetTags}
        remainingSec={join.remainingSec}
        isExpired={join.isExpired}
        copied={join.copied}
        error={join.error}
        isRevoking={join.isRevoking}
        onCopy={join.handleCopyCommand}
        onRevoke={join.handleRevoke}
      />
    </>
  );
}
