import { useMemo, useState } from 'react';
import type { Schemas } from '@/api/types';
import { formatHostPort } from '@/common/format';
import {
  Button,
  Combobox,
  Drawer,
  FormField,
  InlineAlertBanner,
  Select,
  Switch,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  type RoutingCoreType,
  type RoutingProfileDTO,
  type RoutingProfileDraft,
  type RoutingRuleDraft,
  createEmptyRuleDraft,
  draftFromRoutingProfile,
  formatRoutingCoreName,
  getAllowedActions,
  isL7RoutingCoreType,
  toRoutingRuleConfig,
  validateRoutingProfileDraft,
} from '../model/routingProfileModel';

export interface RoutingProfileDrawerProps {
  open: boolean;
  editing: RoutingProfileDTO | null;
  saving: boolean;
  errorMessage: string | null;
  gateways?: readonly Schemas['GatewayDTO'][];
  nodes?: readonly Schemas['NodeDTO'][];
  gatewaysLoading?: boolean;
  gatewaysError?: boolean;
  nodesLoading?: boolean;
  nodesError?: boolean;
  onOpenChange: (open: boolean) => void;
  onSubmit: (payload: {
    name: string;
    core_type: RoutingCoreType;
    description: string;
    enabled: boolean;
    rules: ReturnType<typeof toRoutingRuleConfig>[];
  }) => void;
}

function serializeDraftForDirty(draft: RoutingProfileDraft): string {
  return JSON.stringify({
    name: draft.name,
    coreType: draft.coreType,
    description: draft.description,
    enabled: draft.enabled,
    rules: draft.rules.map(({ clientKey: _clientKey, ...rest }) => rest),
  });
}

function initialDraft(editing: RoutingProfileDTO | null): RoutingProfileDraft {
  if (editing) return draftFromRoutingProfile(editing);
  return {
    name: '',
    coreType: 'xray',
    description: '',
    enabled: true,
    rules: [createEmptyRuleDraft('xray')],
  };
}

export function RoutingProfileDrawer({
  open,
  editing,
  saving,
  errorMessage,
  gateways = [],
  nodes = [],
  gatewaysLoading = false,
  gatewaysError = false,
  nodesLoading = false,
  nodesError = false,
  onOpenChange,
  onSubmit,
}: RoutingProfileDrawerProps) {
  const { t } = useI18n();
  const [baselineDraft] = useState<RoutingProfileDraft>(() => initialDraft(editing));
  const [draft, setDraft] = useState<RoutingProfileDraft>(baselineDraft);
  const [localError, setLocalError] = useState<string | null>(null);

  const baselineSnapshot = useMemo(() => serializeDraftForDirty(baselineDraft), [baselineDraft]);
  const isDirty = useMemo(
    () => serializeDraftForDirty(draft) !== baselineSnapshot,
    [draft, baselineSnapshot],
  );

  const gatewayOptions = useMemo(
    () =>
      gateways.map((gw) => ({
        value: String(gw.id),
        label: gw.name,
        description: `${gw.protocol} · ${formatHostPort(gw.summary?.host, gw.summary?.port ?? 443) || '—'}`,
        keywords: `${gw.id} ${gw.protocol} ${gw.summary?.host ?? ''}`,
      })),
    [gateways],
  );

  const nodeOptions = useMemo(
    () =>
      nodes.map((node) => ({
        value: String(node.id),
        label: node.name,
        description: [formatRoutingCoreName(node.core_type), node.public_ipv4 || node.public_domain]
          .filter(Boolean)
          .join(' · '),
        keywords: `${node.id} ${node.core_type} ${node.public_ipv4 ?? ''} ${node.public_domain ?? ''}`,
      })),
    [nodes],
  );

  const updateRule = (idx: number, patch: Partial<RoutingRuleDraft>) => {
    setDraft((prev) => ({
      ...prev,
      rules: prev.rules.map((r, i) => (i === idx ? { ...r, ...patch } : r)),
    }));
  };

  const handleSave = () => {
    const issue = validateRoutingProfileDraft(draft);
    if (issue === 'name') {
      setLocalError(t('routingProfiles.errorNameRequired'));
      return;
    }
    if (issue === 'rules') {
      setLocalError(t('routingProfiles.errorNoRules'));
      return;
    }
    if (issue === 'gateway') {
      setLocalError(t('routingProfiles.errorActionGateway'));
      return;
    }
    if (issue === 'backend') {
      setLocalError(t('routingProfiles.errorActionBackend'));
      return;
    }
    setLocalError(null);
    onSubmit({
      name: draft.name.trim(),
      core_type: draft.coreType,
      description: draft.description.trim(),
      enabled: draft.enabled,
      rules: draft.rules.map((r) => toRoutingRuleConfig(draft.coreType, r)),
    });
  };

  const actions = getAllowedActions(draft.coreType);

  const handleDrawerOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && saving) return;
    onOpenChange(nextOpen);
  };

  return (
    <Drawer
      open={open}
      onOpenChange={handleDrawerOpenChange}
      dirty={isDirty}
      title={editing ? t('routingProfiles.editTitle') : t('routingProfiles.createTitle')}
      subtitle={t('routingProfiles.drawerSubtitle')}
      footer={({ requestClose }) => (
        <div className="flex items-center justify-end gap-2">
          <Button variant="secondary" onClick={requestClose} disabled={saving} className="min-h-10">
            {t('routingProfiles.cancelButton')}
          </Button>
          <Button variant="primary" onClick={handleSave} disabled={saving} className="min-h-10">
            {editing ? t('routingProfiles.saveButton') : t('routingProfiles.createButton')}
          </Button>
        </div>
      )}
    >
      <div className="flex flex-col gap-4">
        {localError || errorMessage ? (
          <InlineAlertBanner severity="error" message={localError ?? errorMessage ?? ''} />
        ) : null}

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField id="rp-name" label={t('routingProfiles.nameLabel')} required>
            <TextInput
              id="rp-name"
              monospace
              placeholder={t('routingProfiles.namePlaceholder')}
              value={draft.name}
              onChange={(e) => setDraft((p) => ({ ...p, name: e.target.value }))}
            />
          </FormField>

          <FormField id="rp-core-type" label={t('routingProfiles.coreTypeLabel')}>
            <Select
              id="rp-core-type"
              disabled={Boolean(editing && editing.bound_nodes > 0)}
              value={draft.coreType}
              onValueChange={(next) => {
                const ct: RoutingCoreType =
                  next === 'haproxy' ? 'haproxy' : next === 'singbox' ? 'singbox' : 'xray';
                setDraft((p) => ({ ...p, coreType: ct, rules: [createEmptyRuleDraft(ct)] }));
              }}
              options={[
                { value: 'xray', label: t('routingProfiles.coreXray') },
                { value: 'singbox', label: t('routingProfiles.coreSingbox') },
                { value: 'haproxy', label: t('routingProfiles.coreHaproxy') },
              ]}
            />
          </FormField>
        </div>

        <FormField id="rp-desc" label={t('routingProfiles.descriptionLabel')}>
          <TextInput
            id="rp-desc"
            placeholder={t('routingProfiles.descriptionPlaceholder')}
            value={draft.description}
            onChange={(e) => setDraft((p) => ({ ...p, description: e.target.value }))}
          />
        </FormField>

        <div className="flex items-center justify-between gap-3 rounded-md border border-line-hairline bg-input/40 px-3 py-2">
          <label htmlFor="rp-enabled" className="text-[0.8125rem] font-medium text-fg">
            {t('routingProfiles.enabledLabel')}
          </label>
          <Switch
            id="rp-enabled"
            aria-label={t('routingProfiles.enabledLabel')}
            checked={draft.enabled}
            onCheckedChange={(enabled) => setDraft((p) => ({ ...p, enabled }))}
          />
        </div>

        <div className="flex flex-col gap-3">
          <div className="flex items-center justify-between gap-2">
            <span className="type-meta font-semibold text-fg">{t('routingProfiles.rulesLabel')}</span>
            <Button
              variant="secondary"
              size="sm"
              className="min-h-9"
              onClick={() =>
                setDraft((p) => ({ ...p, rules: [...p.rules, createEmptyRuleDraft(p.coreType)] }))
              }
            >
              {t('routingProfiles.addRuleButton')}
            </Button>
          </div>

          {draft.rules.map((rule, idx) => (
            <div
              key={rule.clientKey}
              className="flex flex-col gap-2.5 rounded-md border border-line-hairline bg-capsule p-3"
            >
              <div className="flex items-center justify-between gap-2">
                <div className="grid flex-1 grid-cols-1 gap-2 sm:grid-cols-2">
                  <FormField id={`rp-r-${idx}-action`} label={t('routingProfiles.ruleActionLabel')}>
                    <Select
                      id={`rp-r-${idx}-action`}
                      value={rule.action}
                      onValueChange={(next) => {
                        const action = actions.find((a) => a === next);
                        if (action) updateRule(idx, { action });
                      }}
                      options={actions.map((a) => ({ value: a, label: t(`routingProfiles.actions.${a}`) }))}
                    />
                  </FormField>
                  <FormField id={`rp-r-${idx}-name`} label={t('routingProfiles.ruleNameLabel')}>
                    <TextInput
                      id={`rp-r-${idx}-name`}
                      placeholder={t('routingProfiles.ruleNamePlaceholder')}
                      value={rule.name}
                      onChange={(e) => updateRule(idx, { name: e.target.value })}
                    />
                  </FormField>
                </div>
                {draft.rules.length > 1 ? (
                  <Button
                    variant="ghost"
                    size="sm"
                    className="min-h-9"
                    aria-label={t('routingProfiles.removeRuleAria')}
                    onClick={() => setDraft((p) => ({ ...p, rules: p.rules.filter((_, i) => i !== idx) }))}
                  >
                    ×
                  </Button>
                ) : null}
              </div>

              {isL7RoutingCoreType(draft.coreType) ? (
                <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                  <FormField id={`rp-r-${idx}-domains`} label={t('routingProfiles.domainsLabel')}>
                    <TextInput
                      id={`rp-r-${idx}-domains`}
                      monospace
                      placeholder={
                        draft.coreType === 'singbox'
                          ? t('routingProfiles.singboxDomainsPlaceholder')
                          : t('routingProfiles.domainsPlaceholder')
                      }
                      value={rule.domainsText}
                      onChange={(e) => updateRule(idx, { domainsText: e.target.value })}
                    />
                  </FormField>
                  <FormField id={`rp-r-${idx}-ips`} label={t('routingProfiles.ipsLabel')}>
                    <TextInput
                      id={`rp-r-${idx}-ips`}
                      monospace
                      placeholder={
                        draft.coreType === 'singbox'
                          ? t('routingProfiles.singboxIpsPlaceholder')
                          : t('routingProfiles.ipsPlaceholder')
                      }
                      value={rule.ipsText}
                      onChange={(e) => updateRule(idx, { ipsText: e.target.value })}
                    />
                  </FormField>
                  {draft.coreType === 'singbox' ? (
                    <FormField id={`rp-r-${idx}-rulesets`} label={t('routingProfiles.ruleSetsLabel')}>
                      <TextInput
                        id={`rp-r-${idx}-rulesets`}
                        monospace
                        placeholder={t('routingProfiles.ruleSetsPlaceholder')}
                        value={rule.ruleSetsText}
                        onChange={(e) => updateRule(idx, { ruleSetsText: e.target.value })}
                      />
                    </FormField>
                  ) : null}
                  <FormField id={`rp-r-${idx}-ports`} label={t('routingProfiles.portsLabel')}>
                    <TextInput
                      id={`rp-r-${idx}-ports`}
                      monospace
                      placeholder={t('routingProfiles.portsPlaceholder')}
                      value={rule.ports}
                      onChange={(e) => updateRule(idx, { ports: e.target.value })}
                    />
                  </FormField>
                  <FormField id={`rp-r-${idx}-protocols`} label={t('routingProfiles.protocolsLabel')}>
                    <TextInput
                      id={`rp-r-${idx}-protocols`}
                      monospace
                      placeholder={t('routingProfiles.protocolsPlaceholder')}
                      value={rule.protocolsText}
                      onChange={(e) => updateRule(idx, { protocolsText: e.target.value })}
                    />
                  </FormField>
                  {rule.action === 'gateway' ? (
                    <FormField id={`rp-r-${idx}-gw`} label={t('routingProfiles.gatewayIdLabel')} required>
                      <Combobox
                        id={`rp-r-${idx}-gw`}
                        value={rule.gatewayId}
                        selectedLabel={rule.gatewayId ? `#${rule.gatewayId}` : undefined}
                        options={gatewayOptions}
                        placeholder={t('routingProfiles.gatewayPlaceholder')}
                        emptyText={
                          gatewaysLoading
                            ? t('routingProfiles.loadingOptions')
                            : gatewaysError
                              ? t('routingProfiles.loadGatewaysError')
                              : t('routingProfiles.emptyGateways')
                        }
                        clearLabel={t('routingProfiles.clearSelectionAria')}
                        toggleLabel={t('routingProfiles.toggleOptionsAria')}
                        onValueChange={(next) => updateRule(idx, { gatewayId: next })}
                      />
                    </FormField>
                  ) : null}
                </div>
              ) : (
                <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                  <FormField id={`rp-r-${idx}-sni`} label={t('routingProfiles.sniLabel')}>
                    <TextInput
                      id={`rp-r-${idx}-sni`}
                      monospace
                      placeholder={t('routingProfiles.sniPlaceholder')}
                      value={rule.sniText}
                      onChange={(e) => updateRule(idx, { sniText: e.target.value })}
                    />
                  </FormField>
                  <FormField id={`rp-r-${idx}-cidrs`} label={t('routingProfiles.sourceCidrsLabel')}>
                    <TextInput
                      id={`rp-r-${idx}-cidrs`}
                      monospace
                      placeholder={t('routingProfiles.sourceCidrsPlaceholder')}
                      value={rule.sourceCidrsText}
                      onChange={(e) => updateRule(idx, { sourceCidrsText: e.target.value })}
                    />
                  </FormField>
                  <FormField id={`rp-r-${idx}-rl`} label={t('routingProfiles.rateLimitLabel')}>
                    <TextInput
                      id={`rp-r-${idx}-rl`}
                      monospace
                      value={rule.rateLimitPerSec}
                      onChange={(e) => updateRule(idx, { rateLimitPerSec: e.target.value })}
                    />
                  </FormField>
                  <FormField id={`rp-r-${idx}-rw`} label={t('routingProfiles.rateWindowLabel')}>
                    <TextInput
                      id={`rp-r-${idx}-rw`}
                      monospace
                      value={rule.rateLimitWindowSec}
                      onChange={(e) => updateRule(idx, { rateLimitWindowSec: e.target.value })}
                    />
                  </FormField>
                  <FormField id={`rp-r-${idx}-mc`} label={t('routingProfiles.maxConnLabel')}>
                    <TextInput
                      id={`rp-r-${idx}-mc`}
                      monospace
                      value={rule.maxConn}
                      onChange={(e) => updateRule(idx, { maxConn: e.target.value })}
                    />
                  </FormField>
                  {rule.action === 'backend' ? (
                    <FormField id={`rp-r-${idx}-bk`} label={t('routingProfiles.backendNodeIdLabel')} required>
                      <Combobox
                        id={`rp-r-${idx}-bk`}
                        value={rule.backendNodeId}
                        selectedLabel={rule.backendNodeId ? `#${rule.backendNodeId}` : undefined}
                        options={nodeOptions}
                        placeholder={t('routingProfiles.backendNodePlaceholder')}
                        emptyText={
                          nodesLoading
                            ? t('routingProfiles.loadingOptions')
                            : nodesError
                              ? t('routingProfiles.loadNodesError')
                              : t('routingProfiles.emptyNodes')
                        }
                        clearLabel={t('routingProfiles.clearSelectionAria')}
                        toggleLabel={t('routingProfiles.toggleOptionsAria')}
                        onValueChange={(next) => updateRule(idx, { backendNodeId: next })}
                      />
                    </FormField>
                  ) : null}
                </div>
              )}
            </div>
          ))}
        </div>
      </div>
    </Drawer>
  );
}
