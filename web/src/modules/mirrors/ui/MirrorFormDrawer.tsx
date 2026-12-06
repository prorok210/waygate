import { useQuery } from '@tanstack/react-query';
import type { MirrorDTO, MirrorListenMode, MirrorTLSMode, NodeDTO } from '@/api/types';
import {
  Button,
  Drawer,
  FormField,
  InlineAlertBanner,
  Probe,
  Select,
  type SelectOption,
  StatusBadge,
  TextInput,
  Textarea,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { providersQueries } from '@/modules/providers';
import { useMirrorForm } from '../hooks/useMirrorForm';
import { isACMETLSMode } from '../model/mirrorValidation';
import { type DnsProviderChoice, MirrorFormACMESection } from './MirrorFormACMESection';

export interface MirrorFormDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  editingMirror: MirrorDTO | null;
  defaultNodeId?: number;
  nodes: readonly NodeDTO[];
  onSaved?: (mirror: MirrorDTO) => void;
}

export function MirrorFormDrawer({
  open,
  onOpenChange,
  editingMirror,
  defaultNodeId,
  nodes,
  onSaved,
}: MirrorFormDrawerProps) {
  const { t } = useI18n();
  const reverseNodes = nodes.filter(
    (node) => (node.connection_mode ?? 'direct').trim().toLowerCase() === 'reverse',
  );

  if (!open) {
    return null;
  }

  return (
    <MirrorFormDrawerBody
      key={editingMirror ? `edit-${editingMirror.id}` : `create-${defaultNodeId ?? 'any'}`}
      open={open}
      onOpenChange={onOpenChange}
      editingMirror={editingMirror}
      defaultNodeId={defaultNodeId}
      reverseNodes={reverseNodes}
      onSaved={onSaved}
      title={
        editingMirror
          ? t('mirrors.form.editTitle', { domain: editingMirror.domain })
          : t('mirrors.form.createTitle')
      }
    />
  );
}

function MirrorFormDrawerBody({
  open,
  onOpenChange,
  editingMirror,
  defaultNodeId,
  reverseNodes,
  onSaved,
  title,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  editingMirror: MirrorDTO | null;
  defaultNodeId?: number;
  reverseNodes: readonly NodeDTO[];
  onSaved?: (mirror: MirrorDTO) => void;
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
    txtSupportByProviderId,
    onSaved: (mirror) => {
      onSaved?.(mirror);
      onOpenChange(false);
    },
  });

  const selectedDnsProvider = dnsProviders.find(
    (entry) => String(entry.provider.id) === form.values.dns_provider_id,
  );
  const selectedSupportsTxt = selectedDnsProvider ? selectedDnsProvider.canManageTxt : undefined;
  const isAcmeMode = isACMETLSMode(form.values.tls_mode);

  const nodeOptions: SelectOption[] = reverseNodes.map((n) => ({
    value: String(n.id),
    label: n.name,
    description: n.tunnel?.connected
      ? t('mirrors.form.preflightNodeOnline')
      : t('mirrors.form.preflightNodeOffline'),
  }));

  const listenModeOptions: SelectOption[] = [
    { value: 'dedicated_port', label: t('mirrors.modes.dedicated_port') },
    { value: 'reverse_proxy', label: t('mirrors.modes.reverse_proxy'), disabled: true },
  ];

  const tlsModeOptions: SelectOption[] = [
    { value: 'custom_pem', label: t('mirrors.tlsModes.custom_pem') },
    { value: 'acme_dns01', label: t('mirrors.tlsModes.acme_dns01') },
    { value: 'acme_alpn01', label: t('mirrors.tlsModes.acme_alpn01') },
    { value: 'acme_http01', label: t('mirrors.tlsModes.acme_http01'), disabled: true },
  ];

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
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
          <Button
            type="button"
            variant="secondary"
            leftIcon={<Probe size={14} />}
            loading={form.preflightPending}
            disabled={reverseNodes.length === 0 || form.savePending}
            onClick={form.handlePreflight}
            data-testid="mirror-preflight-button"
          >
            {form.preflightPending ? t('mirrors.form.preflightRunning') : t('mirrors.form.preflightButton')}
          </Button>
          <div className="flex items-center gap-2">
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

        <FormField
          id="mirror-domain"
          label={t('mirrors.form.domainLabel')}
          helperText={t('mirrors.form.domainHelper')}
          error={form.fieldErrors.domain}
          required
        >
          <TextInput
            id="mirror-domain"
            name="domain"
            value={form.values.domain}
            onChange={(e) => form.updateField('domain', e.target.value)}
            placeholder={t('mirrors.form.domainPlaceholder')}
            hasError={Boolean(form.fieldErrors.domain)}
          />
        </FormField>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <FormField id="mirror-listen-mode" label={t('mirrors.form.listenModeLabel')}>
            <Select
              id="mirror-listen-mode"
              value={form.values.listen_mode}
              onValueChange={(next) => form.updateField('listen_mode', next as MirrorListenMode)}
              options={listenModeOptions}
            />
          </FormField>

          <FormField
            id="mirror-listen-port"
            label={t('mirrors.form.listenPortLabel')}
            helperText={t('mirrors.form.listenPortHelper')}
            error={form.fieldErrors.listen_port}
            required
          >
            <TextInput
              id="mirror-listen-port"
              name="listen_port"
              type="number"
              min={1}
              max={65535}
              value={form.values.listen_port}
              onChange={(e) => form.updateField('listen_port', e.target.value)}
              hasError={Boolean(form.fieldErrors.listen_port)}
            />
          </FormField>
        </div>

        <FormField id="mirror-tls-mode" label={t('mirrors.form.tlsModeLabel')}>
          <Select
            id="mirror-tls-mode"
            value={form.values.tls_mode}
            onValueChange={(next) => form.updateField('tls_mode', next as MirrorTLSMode)}
            options={tlsModeOptions}
          />
        </FormField>

        <MirrorFormACMESection
          values={form.values}
          fieldErrors={form.fieldErrors}
          updateField={form.updateField}
          dnsProviders={dnsProviders}
          editingMirror={editingMirror}
        />

        {selectedSupportsTxt === false && form.values.tls_mode === 'acme_dns01' ? (
          <InlineAlertBanner
            severity="warning"
            message={t('mirrors.form.validation.dnsProviderTxtUnsupported')}
          />
        ) : null}

        {isAcmeMode ? null : form.isEdit && !form.values.replaceCert ? (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line-hairline bg-input p-3">
            <span className="type-meta text-fg-secondary">{t('mirrors.form.existingCertHint')}</span>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => form.updateField('replaceCert', true)}
            >
              {t('mirrors.form.replaceCertButton')}
            </Button>
          </div>
        ) : (
          <div className="flex flex-col gap-3">
            <FormField
              id="mirror-cert-pem"
              label={t('mirrors.form.certPemLabel')}
              error={form.fieldErrors.cert_pem}
              required={!form.isEdit || form.values.replaceCert}
            >
              <Textarea
                id="mirror-cert-pem"
                name="cert_pem"
                rows={4}
                className="font-mono"
                value={form.values.cert_pem}
                onChange={(e) => form.updateField('cert_pem', e.target.value)}
                placeholder={t('mirrors.form.certPemPlaceholder')}
                hasError={Boolean(form.fieldErrors.cert_pem)}
              />
            </FormField>

            <FormField
              id="mirror-key-pem"
              label={t('mirrors.form.keyPemLabel')}
              error={form.fieldErrors.key_pem}
              required={!form.isEdit || form.values.replaceCert}
            >
              <Textarea
                id="mirror-key-pem"
                name="key_pem"
                rows={4}
                className="font-mono"
                value={form.values.key_pem}
                onChange={(e) => form.updateField('key_pem', e.target.value)}
                placeholder={t('mirrors.form.keyPemPlaceholder')}
                hasError={Boolean(form.fieldErrors.key_pem)}
              />
            </FormField>
          </div>
        )}

        <label className="flex cursor-pointer items-center gap-2 text-fg">
          <input
            type="checkbox"
            checked={form.values.enabled}
            onChange={(e) => form.updateField('enabled', e.target.checked)}
          />
          <span className="type-table">{t('mirrors.form.enabledLabel')}</span>
        </label>

        {form.preflightError ? <InlineAlertBanner severity="error" message={form.preflightError} /> : null}

        {form.preflightResult ? (
          <div
            data-testid="mirror-preflight-result"
            className="flex flex-col gap-2 rounded-md border border-line-hairline bg-input p-3"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="type-label font-semibold text-fg">
                {form.preflightResult.ok
                  ? t('mirrors.form.preflightPassed')
                  : t('mirrors.form.preflightFailed')}
              </span>
              <StatusBadge
                tone={form.preflightResult.node_online ? 'ok' : 'crit'}
                label={
                  form.preflightResult.node_online
                    ? t('mirrors.form.preflightNodeOnline')
                    : t('mirrors.form.preflightNodeOffline')
                }
                size="sm"
              />
            </div>
            <span className="type-meta text-fg-secondary">
              {form.preflightResult.can_bind_privileged_port
                ? t('mirrors.form.preflightPrivOk')
                : t('mirrors.form.preflightPrivNo')}
            </span>
            <span className="type-mono-sm text-fg-muted">
              {form.preflightResult.resolved_ips.length > 0
                ? t('mirrors.form.preflightResolved', { ips: form.preflightResult.resolved_ips.join(', ') })
                : t('mirrors.form.preflightNoDns')}
            </span>
            {form.preflightResult.errors.map((errMsg, idx) => (
              <span key={`err-${idx}`} className="type-meta text-crit">
                {errMsg}
              </span>
            ))}
            {form.preflightResult.warnings.map((warnMsg, idx) => (
              <span key={`warn-${idx}`} className="type-meta text-warn">
                {warnMsg}
              </span>
            ))}
          </div>
        ) : null}
      </form>
    </Drawer>
  );
}
