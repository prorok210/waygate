import { useQuery } from '@tanstack/react-query';
import type { NodeDTO } from '@/api/types';
import {
  Button,
  Drawer,
  FormField,
  InlineAlertBanner,
  Select,
  type SelectOption,
  Skeleton,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { providersQueries } from '@/modules/providers';
import { type MirrorRecordDTO, mirrorsQueries } from '../api/mirrors.queries';
import { useMirrorForm } from '../hooks/useMirrorForm';
import { DEFAULT_MIRROR_SETTINGS, type MirrorSettingsDTO } from '../model/mirrorSettings';
import { nodeHasExitSniMux } from '../model/mirrorValidation';
import { MirrorDomainField } from './MirrorDomainField';
import type { DnsProviderChoice } from './MirrorFormACMESection';
import { MirrorFormAdvancedSection } from './MirrorFormAdvancedSection';
import { MirrorFormPreflightPanel } from './MirrorFormPreflightPanel';

export interface MirrorFormDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  editingMirror: MirrorRecordDTO | null;
  defaultNodeId?: number;
  nodes: readonly NodeDTO[];
  existingMirrors?: readonly MirrorRecordDTO[];
  onSaved?: (mirror: MirrorRecordDTO) => void;
  onRenew?: (mirror: MirrorRecordDTO) => void;
  renewBusy?: boolean;
}

export function MirrorFormDrawer({
  open,
  onOpenChange,
  editingMirror,
  defaultNodeId,
  nodes,
  existingMirrors = [],
  onSaved,
  onRenew,
  renewBusy,
}: MirrorFormDrawerProps) {
  const { t } = useI18n();
  const settingsQuery = useQuery({ ...mirrorsQueries.settings(), enabled: open, retry: false });
  const reverseNodes = nodes.filter(
    (node) => (node.connection_mode ?? 'direct').trim().toLowerCase() === 'reverse',
  );

  if (!open) {
    return null;
  }

  const title = editingMirror
    ? t('mirrors.form.editTitle', { domain: editingMirror.domain })
    : t('mirrors.form.createTitle');

  if (settingsQuery.isPending && !settingsQuery.data) {
    return (
      <Drawer
        open={open}
        onOpenChange={onOpenChange}
        width={520}
        title={title}
        subtitle={t('mirrors.form.subtitle')}
        closeLabel={t('common.dialog.closeAria')}
      >
        <div className="flex flex-col gap-3">
          <Skeleton variant="row" />
          <Skeleton variant="row" />
          <Skeleton variant="row" />
        </div>
      </Drawer>
    );
  }

  const resolvedSettings: MirrorSettingsDTO = settingsQuery.data ?? DEFAULT_MIRROR_SETTINGS;

  return (
    <MirrorFormDrawerBody
      key={editingMirror ? `edit-${editingMirror.id}` : `create-${defaultNodeId ?? 'any'}`}
      open={open}
      onOpenChange={onOpenChange}
      editingMirror={editingMirror}
      defaultNodeId={defaultNodeId}
      reverseNodes={reverseNodes}
      mirrorSettings={resolvedSettings}
      existingMirrors={existingMirrors}
      onSaved={onSaved}
      onRenew={onRenew}
      renewBusy={renewBusy}
      title={title}
    />
  );
}

function MirrorFormDrawerBody({
  open,
  onOpenChange,
  editingMirror,
  defaultNodeId,
  reverseNodes,
  mirrorSettings,
  existingMirrors,
  onSaved,
  onRenew,
  renewBusy,
  title,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  editingMirror: MirrorRecordDTO | null;
  defaultNodeId?: number;
  reverseNodes: readonly NodeDTO[];
  mirrorSettings: MirrorSettingsDTO;
  existingMirrors: readonly MirrorRecordDTO[];
  onSaved?: (mirror: MirrorRecordDTO) => void;
  onRenew?: (mirror: MirrorRecordDTO) => void;
  renewBusy?: boolean;
  title: string;
}) {
  const { t } = useI18n();
  const dnsProvidersQuery = useQuery(providersQueries.list('dns'));
  const dnsCatalogQuery = useQuery(providersQueries.catalog('dns'));

  const canManageTxtByKind = new Map<string, boolean>(
    (dnsCatalogQuery.data?.items ?? []).map((desc) => [desc.kind, Boolean(desc.capabilities.can_manage_txt)]),
  );

  const dnsProviders: DnsProviderChoice[] = (dnsProvidersQuery.data?.items ?? [])
    .filter((p) => p.category === 'dns')
    .map((provider) => ({
      provider,
      canManageTxt: canManageTxtByKind.get(provider.kind) ?? provider.kind === 'cloudflare',
    }));

  const txtSupportByProviderId = new Map<string, boolean>(
    dnsProviders.map(({ provider, canManageTxt }) => [String(provider.id), canManageTxt]),
  );

  const form = useMirrorForm({
    editingMirror,
    defaultNodeId,
    reverseNodes,
    mirrorSettings,
    existingMirrors,
    txtSupportByProviderId,
    onSaved: (mirror) => {
      onSaved?.(mirror);
      onOpenChange(false);
    },
  });

  const selectedNode = reverseNodes.find((n) => String(n.id) === form.values.node_id);
  const selectedCoreType = (selectedNode?.core_type ?? '').trim().toLowerCase();
  const selectedHasExitMux = nodeHasExitSniMux(selectedNode);

  const selectedDnsProvider = dnsProviders.find(
    (entry) => String(entry.provider.id) === form.values.dns_provider_id,
  );
  const selectedSupportsTxt = selectedDnsProvider ? selectedDnsProvider.canManageTxt : undefined;

  const nodeOptions: SelectOption[] = reverseNodes.map((n) => ({
    value: String(n.id),
    label: n.name,
    description: `${(n.core_type ?? 'none').trim() || 'none'} · ${
      n.tunnel?.connected ? t('mirrors.form.preflightNodeOnline') : t('mirrors.form.preflightNodeOffline')
    }`,
  }));

  return (
    <Drawer
      open={open}
      onOpenChange={onOpenChange}
      width={520}
      title={title}
      subtitle={t('mirrors.form.subtitle')}
      dirty={form.dirty}
      dirtyMessage={t('mirrors.form.dirtyConfirm')}
      keepEditingLabel={t('settings.dirtyTabDialog.cancelLabel')}
      discardLabel={t('settings.discardChanges')}
      closeLabel={t('common.dialog.closeAria')}
      footer={({ requestClose }) => (
        <div className="flex w-full items-center justify-end gap-2">
          <Button type="button" variant="ghost" onClick={requestClose}>
            {t('mirrors.form.cancel')}
          </Button>
          <Button
            type="submit"
            form="mirror-form"
            variant="primary"
            loading={form.savePending}
            disabled={reverseNodes.length === 0 || form.savePending}
            data-testid="mirror-submit-button"
          >
            {form.isEdit ? t('mirrors.form.saveEdit') : t('mirrors.form.saveCreate')}
          </Button>
        </div>
      )}
    >
      <form
        id="mirror-form"
        className="flex flex-col gap-4"
        onSubmit={(event) => {
          event.preventDefault();
          form.handleSubmit();
        }}
      >
        {reverseNodes.length === 0 ? (
          <InlineAlertBanner severity="warning" message={t('mirrors.form.noReverseNodesHint')} />
        ) : null}

        {form.submitError ? <InlineAlertBanner severity="error" message={form.submitError} /> : null}

        <FormField
          id="mirror-node-id"
          label={t('mirrors.form.nodeLabel')}
          error={form.fieldErrors.node_id}
          required
        >
          <Select
            id="mirror-node-id"
            value={form.values.node_id}
            onValueChange={(next) => form.updateField('node_id', next)}
            options={nodeOptions}
            placeholder={t('mirrors.form.nodePlaceholder')}
            disabled={reverseNodes.length === 0}
          />
        </FormField>

        <MirrorDomainField
          values={form.values}
          fieldErrors={form.fieldErrors}
          activeZones={form.activeZones}
          onSubdomainChange={(next) => form.updateField('subdomain', next)}
          onDomainChange={(next) => form.updateField('domain', next)}
          onSelectZone={form.selectBoundZone}
          onRegenerate={form.regenerateSubdomain}
          onSwitchMode={form.switchDomainMode}
        />

        {form.values.listen_mode === 'agent_sni_mux' && selectedCoreType === 'xray' && !selectedHasExitMux ? (
          <InlineAlertBanner severity="warning" message={t('mirrors.form.xrayExitSniMuxOffNotice')} />
        ) : null}

        {form.preflightError ? <InlineAlertBanner severity="error" message={form.preflightError} /> : null}

        {form.preflightResult ? (
          <MirrorFormPreflightPanel
            result={form.preflightResult}
            listenMode={form.values.listen_mode}
            autoDns={form.values.auto_dns}
            zoneName={form.values.dns_zone_name || undefined}
            pending={form.preflightPending}
            onRecheck={form.handlePreflight}
          />
        ) : null}

        <MirrorFormAdvancedSection
          isEdit={form.isEdit}
          values={form.values}
          fieldErrors={form.fieldErrors}
          selectedCoreType={selectedCoreType}
          dnsProviders={dnsProviders}
          selectedSupportsTxt={selectedSupportsTxt}
          editingMirror={editingMirror}
          onRenew={onRenew}
          renewBusy={renewBusy}
          updateField={form.updateField}
        />
      </form>
    </Drawer>
  );
}
