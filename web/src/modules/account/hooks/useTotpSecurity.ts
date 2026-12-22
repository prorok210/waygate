import { useEffect, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { authKeys, useAuth } from '@/modules/auth';
import { accountMutations } from '../api/account.mutations';
import { accountKeys } from '../api/account.queries';
import { isValidSixDigitCode, toSafeSvgDataUrl } from '../model/accountUtils';
import type { AccountApiErrorState } from './useChangePassword';

export function useTotpSecurity() {
  const { admin, csrfToken, setSession } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [setupData, setSetupData] = useState<Schemas['TOTPSetupResponse'] | null>(null);
  const [verificationCode, setVerificationCode] = useState('');
  const [setupError, setSetupError] = useState<{ code?: string; message: string } | null>(null);
  const [enableError, setEnableError] = useState<AccountApiErrorState | null>(null);
  const [copiedField, setCopiedField] = useState<'secret' | 'uri' | null>(null);
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [disableDialogOpen, setDisableDialogOpen] = useState(false);

  useEffect(() => {
    if (!copiedField) return;
    const timer = window.setTimeout(() => setCopiedField(null), 1800);
    return () => window.clearTimeout(timer);
  }, [copiedField]);

  const setupMutation = useMutation({
    ...accountMutations.setupTotp(),
    onSuccess: (data) => {
      setSetupData(data);
      setSetupError(null);
      setEnableError(null);
      setVerificationCode('');
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setSetupError({ code: err.code, message: err.error });
      } else {
        setSetupError({
          message: err instanceof Error ? err.message : t('account.totp.setupFallbackError'),
        });
      }
    },
  });

  const enableMutation = useMutation({
    ...accountMutations.enableTotp(),
    onSuccess: (res) => {
      if (admin) {
        setSession(
          {
            ...admin,
            totp_enabled: res.totp_enabled,
          },
          res.csrf_token ?? csrfToken ?? '',
        );
      }
      void queryClient.invalidateQueries({ queryKey: authKeys.me() });
      void queryClient.invalidateQueries({ queryKey: accountKeys.sessions() });
      setSetupData(null);
      setVerificationCode('');
      setEnableError(null);
      setRecoveryCodes(res.recovery_codes);
      toast({
        severity: 'success',
        title: t('account.totp.enabledToastTitle'),
        description: t('account.totp.enabledToastDescription'),
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setEnableError({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
      } else {
        setEnableError({
          message: err instanceof Error ? err.message : t('account.totp.enableFallbackError'),
        });
      }
    },
  });

  const handleCopy = async (field: 'secret' | 'uri', value: string) => {
    try {
      await navigator.clipboard.writeText(value);
      setCopiedField(field);
    } catch {
      // Clipboard unavailable
    }
  };

  const submitEnable = () => {
    if (!isValidSixDigitCode(verificationCode)) {
      setEnableError({ message: t('account.totp.invalidCodeError') });
      return;
    }
    setEnableError(null);
    enableMutation.mutate({ code: verificationCode.trim() });
  };

  const cancelSetup = () => {
    setSetupData(null);
    setVerificationCode('');
    setEnableError(null);
  };

  return {
    isTotpEnabled: Boolean(admin?.totp_enabled),
    setupData,
    qrDataUrl: setupData?.qr_svg ? toSafeSvgDataUrl(setupData.qr_svg) : null,
    verificationCode,
    setVerificationCode,
    setupError,
    enableError,
    copiedField,
    recoveryCodes,
    clearRecoveryCodes: () => setRecoveryCodes(null),
    disableDialogOpen,
    setDisableDialogOpen,
    isSettingUp: setupMutation.isPending,
    isEnabling: enableMutation.isPending,
    startSetup: () => setupMutation.mutate(),
    cancelSetup,
    handleCopy,
    submitEnable,
  };
}
