import { useState } from 'react';
import { formatRoutingCoreName } from '../model/routingProfileModel';
import { Button, InlineAlertBanner, Switch, TextInput, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import {
  useNodeRoutingProfilesQuery,
  useReplaceNodeRoutingProfilesMutation,
  useRoutingProfilesQuery,
} from '../hooks/useRoutingProfiles';

export interface NodeRoutingProfilesCardProps {
  nodeId: number;
  coreType: string;
}

export function NodeRoutingProfilesCard({ nodeId, coreType }: NodeRoutingProfilesCardProps) {
  const { t } = useI18n();
  const { toast } = useToast();
  const { canMutate } = useOptionalAuth();
  const supported = coreType === 'xray' || coreType === 'haproxy' || coreType === 'singbox';

  const profilesQuery = useRoutingProfilesQuery(supported);
  const bindingsQuery = useNodeRoutingProfilesQuery(nodeId, supported);
  const saveMut = useReplaceNodeRoutingProfilesMutation(nodeId);

  const [draftOverrides, setDraftOverrides] = useState<
    Record<number, { enabled: boolean; priority: string }>
  >({});
  const [priorityError, setPriorityError] = useState<string | null>(null);

  if (!supported) {
    return (
      <div className="rounded-md border border-line-divider bg-surface p-4">
        <h3 className="type-meta font-semibold text-fg">{t('routingProfiles.nodeCardTitle')}</h3>
        <p className="type-meta mt-1 text-fg-secondary">{t('routingProfiles.nodeCardUnsupported')}</p>
      </div>
    );
  }

  const compatible = (profilesQuery.data?.items ?? []).filter((p) => p.core_type === coreType);
  const savedById = new Map((bindingsQuery.data?.items ?? []).map((b) => [b.profile_id, b.priority]));

  const isSelected = (profileId: number) => draftOverrides[profileId]?.enabled ?? savedById.has(profileId);
  const getPriority = (profileId: number) =>
    draftOverrides[profileId]?.priority ?? String(savedById.get(profileId) ?? 100);

  const handleSave = async () => {
    const bindings: { profile_id: number; priority: number }[] = [];
    for (const p of compatible) {
      if (!isSelected(p.id)) continue;
      const trimmed = getPriority(p.id).trim();
      if (!/^\d+$/.test(trimmed)) {
        setPriorityError(t('routingProfiles.errorInvalidPriority'));
        return;
      }
      const parsed = Number.parseInt(trimmed, 10);
      if (parsed < 0 || parsed > 10000) {
        setPriorityError(t('routingProfiles.errorInvalidPriority'));
        return;
      }
      bindings.push({ profile_id: p.id, priority: parsed });
    }
    setPriorityError(null);
    try {
      await saveMut.mutateAsync(bindings);
      setDraftOverrides({});
      toast({ title: t('routingProfiles.toastBindingsSaved'), severity: 'success' });
    } catch {
      toast({ title: t('routingProfiles.errorSaveFailed'), severity: 'error' });
    }
  };

  return (
    <div className="flex flex-col gap-3 rounded-md border border-line-divider bg-surface p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="type-meta font-semibold text-fg">{t('routingProfiles.nodeCardTitle')}</h3>
          <p className="type-meta mt-0.5 text-fg-secondary">
            {t('routingProfiles.nodeCardSubtitle', { coreType: formatRoutingCoreName(coreType) })}
          </p>
        </div>
        {canMutate && compatible.length > 0 ? (
          <Button
            variant="primary"
            size="sm"
            className="min-h-9"
            disabled={saveMut.isPending}
            onClick={() => void handleSave()}
          >
            {t('routingProfiles.nodeCardSave')}
          </Button>
        ) : null}
      </div>

      {priorityError ? <InlineAlertBanner severity="error" message={priorityError} /> : null}
      {profilesQuery.isError || bindingsQuery.isError ? (
        <InlineAlertBanner severity="error" message={t('routingProfiles.loadError')} />
      ) : null}

      {compatible.length === 0 ? (
        <p className="type-meta text-fg-muted">{t('routingProfiles.nodeCardEmpty')}</p>
      ) : (
        <div className="flex flex-col gap-2">
          {compatible.map((p) => {
            const checked = isSelected(p.id);
            return (
              <div
                key={p.id}
                className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-line-hairline bg-input/30 px-3 py-2"
              >
                <div className="flex items-center gap-3">
                  <Switch
                    aria-label={p.name}
                    disabled={!canMutate}
                    checked={checked}
                    onCheckedChange={(enabled) =>
                      setDraftOverrides((prev) => ({
                        ...prev,
                        [p.id]: { enabled, priority: getPriority(p.id) },
                      }))
                    }
                  />
                  <span className="type-mono-sm text-fg">{p.name}</span>
                </div>
                {checked ? (
                  <div className="flex items-center gap-2">
                    <label htmlFor={`rp-priority-${p.id}`} className="type-meta text-fg-secondary">
                      {t('routingProfiles.nodeCardPriorityLabel')}
                    </label>
                    <TextInput
                      id={`rp-priority-${p.id}`}
                      monospace
                      disabled={!canMutate}
                      className="w-20"
                      value={getPriority(p.id)}
                      onChange={(e) =>
                        setDraftOverrides((prev) => ({
                          ...prev,
                          [p.id]: { enabled: true, priority: e.target.value },
                        }))
                      }
                    />
                  </div>
                ) : null}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
