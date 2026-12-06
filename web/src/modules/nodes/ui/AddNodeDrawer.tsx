import type { InstalledCoreInfoDTO, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  CoreHaproxy,
  CoreXray,
  Dialog,
  FormField,
  InlineAlertBanner,
  Pill,
  PillLabel,
  SegmentedControl,
  Select,
  StatusBadge,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { type ProbeAutoFilledField, useAddNodeForm } from '../hooks/useAddNodeForm';
import { useReverseJoinToken } from '../hooks/useReverseJoinToken';
import { ProviderMetaFieldsEditor } from './ProviderMetaFieldsEditor';
import { ReverseTunnelJoinSection } from './ReverseTunnelJoinSection';

export interface AddNodeDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated?: (node: NodeDTO) => void;
}

function formatCoreChipName(coreType: string): string {
  if (coreType === 'xray') return 'Xray';
  if (coreType === 'haproxy') return 'HAProxy';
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
      icon={core.type === 'haproxy' ? <CoreHaproxy size={12} /> : <CoreXray size={12} />}
      className={cn(
        'mono',
        core.available
          ? core.type === 'haproxy'
            ? 'border-series-orchid/35 bg-orchid-tint text-series-orchid'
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
  const join = useReverseJoinToken({ open });
  const { fields, errors, probe } = form;
  const isReverseMode = join.connectionMode === 'reverse';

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

  return (
    <Dialog
      open={open}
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
      dirty={!isReverseMode && form.isDirty}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('common.dialog.closeAria')}
      footer={({ requestClose }) =>
        isReverseMode ? (
          <Button variant="secondary" size="md" onClick={requestClose}>
            {t('nodes.addDrawer.done')}
          </Button>
        ) : (
          <>
            <Button variant="secondary" size="md" onClick={requestClose}>
              {t('nodes.dialogs.cancel')}
            </Button>
            <Button variant="primary" size="md" loading={form.isSubmitting} onClick={form.handleSubmit}>
              {t('nodes.addDrawer.createNode')}
            </Button>
          </>
        )
      }
    >
      <div className="mb-4">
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

      {isReverseMode ? (
        <ReverseTunnelJoinSection
          tunnelEnabled={join.tunnelEnabled}
          loadingStatus={join.loadingStatus}
          nodeName={join.nodeName}
          onNodeNameChange={join.setNodeName}
          ttlMinutes={join.ttlMinutes}
          onTtlMinutesChange={join.setTtlMinutes}
          generated={join.generated}
          remainingSec={join.remainingSec}
          isExpired={join.isExpired}
          copied={join.copied}
          error={join.error}
          isGenerating={join.isGenerating}
          isRevoking={join.isRevoking}
          onGenerate={join.handleGenerate}
          onRevoke={join.handleRevoke}
          onCopy={join.handleCopyCommand}
        />
      ) : (
        <form
          className="flex flex-col gap-5"
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            form.handleSubmit();
          }}
        >
          {errors.submitError ? <InlineAlertBanner severity="error" message={errors.submitError} /> : null}

          <div className="rounded-md border border-line-hairline bg-elevated px-3.5 py-2.5 text-[0.8125rem] text-fg-secondary">
            {t('nodes.addDrawer.agentFirstNotice')}
          </div>

          <div className="flex flex-col gap-3">
            <span className="type-header text-fg-muted">{t('nodes.addDrawer.sectionIdentity')}</span>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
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

              <FormField id="add-node-label-base" label={t('nodes.addDrawer.hostLabelBase')} optional>
                <TextInput
                  id="add-node-label-base"
                  placeholder="DE Edge"
                  value={fields.hostLabelBase}
                  onChange={(e) => fields.setHostLabelBase(e.target.value)}
                />
              </FormField>
            </div>
          </div>

          <div className="flex flex-col gap-3">
            <span className="type-header text-fg-muted">{t('nodes.addDrawer.sectionNetwork')}</span>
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
                    <span className="type-meta text-fg-muted">{t('nodes.installedCores.noneDetected')}</span>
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
                  <p className="type-meta text-fg-secondary">{t('nodes.addDrawer.probeAutoFillPreserved')}</p>
                ) : null}
              </div>
            ) : null}

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <FormField
                id="add-node-wg-ip"
                label={t('nodes.addDrawer.wgIp')}
                helperText={t('nodes.addDrawer.wgIpHelper')}
                optional
              >
                <TextInput
                  id="add-node-wg-ip"
                  placeholder="10.250.0.11"
                  monospace
                  value={fields.wgIp}
                  onChange={(e) => fields.setWgIp(e.target.value)}
                />
              </FormField>
              <FormField id="add-node-domain" label={t('nodes.addDrawer.publicHostname')} optional>
                <TextInput
                  id="add-node-domain"
                  placeholder="edge-eu-01.example.com"
                  monospace
                  value={fields.publicDomain}
                  onChange={(e) => fields.setPublicDomain(e.target.value)}
                />
              </FormField>
              <FormField id="add-node-ipv4" label={t('nodes.addDrawer.publicIpv4')} optional>
                <TextInput
                  id="add-node-ipv4"
                  placeholder="198.51.100.11"
                  monospace
                  value={fields.publicIpv4}
                  onChange={(e) => fields.setPublicIpv4(e.target.value)}
                />
              </FormField>
              <FormField id="add-node-ipv6" label={t('nodes.addDrawer.publicIpv6')} optional>
                <TextInput
                  id="add-node-ipv6"
                  placeholder="2001:db8::11"
                  monospace
                  value={fields.publicIpv6}
                  onChange={(e) => fields.setPublicIpv6(e.target.value)}
                />
              </FormField>
            </div>

            <div className="flex flex-wrap gap-4 pt-1">
              <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
                <input
                  type="checkbox"
                  checked={fields.enabled}
                  onChange={(e) => fields.setEnabled(e.target.checked)}
                  className="size-4 accent-accent"
                />
                <span>{t('nodes.addDrawer.enabledOnCreation')}</span>
              </label>
              <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
                <input
                  type="checkbox"
                  checked={fields.publishIpv6}
                  onChange={(e) => fields.setPublishIpv6(e.target.checked)}
                  className="size-4 accent-accent"
                />
                <span>{t('nodes.addDrawer.publishIpv6')}</span>
              </label>
            </div>
          </div>

          <div className="flex flex-col gap-3">
            <span className="type-header text-fg-muted">{t('nodes.addDrawer.sectionProviders')}</span>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <FormField id="add-node-ip-provider" label={t('nodes.addDrawer.vmIpProvider')} optional>
                <Select
                  id="add-node-ip-provider"
                  value={fields.ipProviderId}
                  onChange={(e) => fields.setIpProviderId(e.target.value)}
                >
                  <option value="">{t('nodes.addDrawer.unbound')}</option>
                  {form.vmProviders.map((p) => (
                    <option key={p.id} value={String(p.id)}>
                      {p.name} ({p.kind})
                    </option>
                  ))}
                </Select>
              </FormField>
              <FormField id="add-node-dns-provider" label={t('nodes.addDrawer.dnsProvider')} optional>
                <Select
                  id="add-node-dns-provider"
                  value={fields.dnsProviderId}
                  onChange={(e) => fields.setDnsProviderId(e.target.value)}
                >
                  <option value="">{t('nodes.addDrawer.unbound')}</option>
                  {form.dnsProviders.map((p) => (
                    <option key={p.id} value={String(p.id)}>
                      {p.name} ({p.kind})
                    </option>
                  ))}
                </Select>
              </FormField>
            </div>

            {fields.ipProviderId ? (
              <ProviderMetaFieldsEditor
                key={`ip-${form.selectedIpProvider?.kind ?? fields.ipProviderId}`}
                idPrefix="add-ip-meta"
                label={t('nodes.addDrawer.ipProviderMeta')}
                provider={form.selectedIpProvider}
                descriptor={form.selectedIpDescriptor}
                entries={fields.ipProviderMeta}
                onChange={fields.setIpProviderMeta}
              />
            ) : null}

            {fields.dnsProviderId ? (
              <ProviderMetaFieldsEditor
                key={`dns-${form.selectedDnsProvider?.kind ?? fields.dnsProviderId}`}
                idPrefix="add-dns-meta"
                label={t('nodes.addDrawer.dnsProviderMeta')}
                provider={form.selectedDnsProvider}
                descriptor={form.selectedDnsDescriptor}
                entries={fields.dnsProviderMeta}
                onChange={fields.setDnsProviderMeta}
              />
            ) : null}
          </div>
        </form>
      )}
    </Dialog>
  );
}
