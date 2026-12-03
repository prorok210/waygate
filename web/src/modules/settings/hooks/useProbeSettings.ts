import { useEffect, useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useProbePreferences } from '@/common/hooks/useProbePreferences';
import { validateProbeUrl } from '@/common/probePreferences';
import type { ProbeUrlValidationError } from '@/common/probePreferences';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesQueries } from '@/modules/nodes';

export interface ProbeFormState {
  nodeId: string;
  probeUrl: string;
}

function mapProbeUrlError(code: ProbeUrlValidationError, t: ReturnType<typeof useI18n>['t']): string {
  switch (code) {
    case 'controlChars':
      return t('settings.probe.validation.controlChars');
    case 'invalidScheme':
      return t('settings.probe.validation.invalidScheme');
    case 'invalidUrl':
      return t('settings.probe.validation.invalidUrl');
  }
}

export function useProbeSettings(onDirtyChange: (dirty: boolean) => void) {
  const { toast } = useToast();
  const { t } = useI18n();
  const { preferences, savePreferences } = useProbePreferences();

  const nodesQuery = useQuery({
    ...nodesQueries.list(true),
    retry: false,
  });

  const nodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data]);
  const baseline = useMemo<ProbeFormState>(
    () => ({
      nodeId: preferences.nodeId ? String(preferences.nodeId) : '0',
      probeUrl: preferences.probeUrl,
    }),
    [preferences.nodeId, preferences.probeUrl],
  );

  const [draft, setDraft] = useState<ProbeFormState | null>(null);
  const [urlError, setUrlError] = useState<string | undefined>(undefined);

  const form = draft ?? baseline;

  const isDirty = Boolean(
    draft && (draft.nodeId !== baseline.nodeId || draft.probeUrl !== baseline.probeUrl),
  );

  useEffect(() => {
    onDirtyChange(isDirty);
  }, [isDirty, onDirtyChange]);

  const updateNodeId = (nextNodeId: string) => {
    setDraft((prev) => ({ ...(prev ?? baseline), nodeId: nextNodeId }));
  };

  const updateProbeUrl = (nextUrl: string) => {
    setDraft((prev) => ({ ...(prev ?? baseline), probeUrl: nextUrl }));
    if (urlError) {
      setUrlError(undefined);
    }
  };

  const submitProbeSettings = () => {
    const errCode = validateProbeUrl(form.probeUrl);
    if (errCode) {
      setUrlError(mapProbeUrlError(errCode, t));
      return;
    }
    setUrlError(undefined);
    const parsedNodeId = Number.parseInt(form.nodeId, 10);
    savePreferences({
      nodeId: Number.isInteger(parsedNodeId) && parsedNodeId > 0 ? parsedNodeId : null,
      probeUrl: form.probeUrl.trim(),
    });
    setDraft(null);
    toast({
      severity: 'success',
      title: t('settings.probe.toastTitle'),
      description: t('settings.probe.toastDescription'),
    });
  };

  const resetChanges = () => {
    setDraft(null);
    setUrlError(undefined);
  };

  return {
    form,
    nodes,
    isDirty,
    urlError,
    updateNodeId,
    updateProbeUrl,
    submitProbeSettings,
    resetChanges,
  };
}
