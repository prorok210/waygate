import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { AlertMuteDTO, AlertRuleDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { alertsApi, alertsKeys } from '../api/alerts.queries';
import { extractAlertApiError } from '../model/alertMetadata';

export interface UseAlertsMutationsOptions {
  onDeleteRuleDone: () => void;
  onDeleteRuleConflict: (rule: AlertRuleDTO, message: string) => void;
  onUnmuteDone: () => void;
}

export function useAlertsMutations({
  onDeleteRuleDone,
  onDeleteRuleConflict,
  onUnmuteDone,
}: UseAlertsMutationsOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const toggleRuleMutation = useMutation({
    mutationFn: (rule: AlertRuleDTO) => alertsApi.patchRule(rule.id, { enabled: !rule.enabled }),
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      toast({
        severity: 'success',
        title: updated.enabled ? t('alerts.toasts.ruleEnabled') : t('alerts.toasts.ruleDisabled'),
        description: updated.name,
      });
    },
    onError: (err) => {
      const parsed = extractAlertApiError(err);
      toast({
        severity: 'error',
        title: t('alerts.toasts.ruleUpdateFailed'),
        description: parsed.message,
      });
    },
  });

  const clearRuleMuteMutation = useMutation({
    mutationFn: (rule: AlertRuleDTO) => alertsApi.patchRule(rule.id, { muted_until: null }),
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.mutes() });
      toast({
        severity: 'success',
        title: t('alerts.toasts.ruleMuteCleared'),
        description: t('alerts.toasts.ruleMuteClearedDesc', { name: updated.name }),
      });
    },
    onError: (err) => {
      const parsed = extractAlertApiError(err);
      toast({
        severity: 'error',
        title: t('alerts.toasts.ruleMuteClearFailed'),
        description: parsed.message,
      });
    },
  });

  const deleteRuleMutation = useMutation({
    mutationFn: (rule: AlertRuleDTO) => alertsApi.removeRule(rule.id),
    onSuccess: (_res, rule) => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      onDeleteRuleDone();
      toast({
        severity: 'success',
        title: t('alerts.toasts.ruleDeleted'),
        description: rule.name,
      });
    },
    onError: (err, rule) => {
      onDeleteRuleDone();
      const parsed = extractAlertApiError(err);
      if (parsed.status === 409) {
        onDeleteRuleConflict(rule, parsed.message);
        return;
      }
      toast({
        severity: 'error',
        title: t('alerts.toasts.ruleDeleteFailed'),
        description: parsed.message,
      });
    },
  });

  const unmuteMutation = useMutation({
    mutationFn: (mute: AlertMuteDTO) => alertsApi.removeMute(mute.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.mutes() });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      onUnmuteDone();
      toast({ severity: 'success', title: t('alerts.toasts.muteRemoved') });
    },
    onError: (err) => {
      onUnmuteDone();
      const parsed = extractAlertApiError(err);
      toast({
        severity: 'error',
        title: t('alerts.toasts.muteRemoveFailed'),
        description: parsed.message,
      });
    },
  });

  return {
    toggleRuleMutation,
    clearRuleMuteMutation,
    deleteRuleMutation,
    unmuteMutation,
  };
}
