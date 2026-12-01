import { useEffect, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { authApi, queryKeys } from '../../api/queries';
import type { TOTPSetupResponse } from '../../api/types';
import { useAuth } from '../../app/AuthContext';
import { Button, FormField, InlineAlertBanner, StatusBadge, TextInput, useToast } from '../../components/ui';
import { Copy, Key, StatusOk } from '../../components/icons';
import { DisableTotpDialog } from './DisableTotpDialog';
import { RecoveryCodesModal } from './RecoveryCodesModal';
import { isValidSixDigitCode, toSafeSvgDataUrl } from './accountUtils';

export function TotpSecurityCard() {
  const { admin, csrfToken, setSession } = useAuth();
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const [setupData, setSetupData] = useState<TOTPSetupResponse | null>(null);
  const [verificationCode, setVerificationCode] = useState('');
  const [setupError, setSetupError] = useState<{ code?: string; message: string } | null>(null);
  const [enableError, setEnableError] = useState<{
    code?: string;
    message: string;
    retryAfterSec?: number | null;
  } | null>(null);
  const [copiedField, setCopiedField] = useState<'secret' | 'uri' | null>(null);
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [disableDialogOpen, setDisableDialogOpen] = useState(false);

  useEffect(() => {
    if (!copiedField) return;
    const timer = window.setTimeout(() => setCopiedField(null), 1800);
    return () => window.clearTimeout(timer);
  }, [copiedField]);

  const setupMutation = useMutation({
    mutationFn: () => authApi.setupTotp(),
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
          message: err instanceof Error ? err.message : 'Unable to start two-factor enrollment.',
        });
      }
    },
  });

  const enableMutation = useMutation({
    mutationFn: (code: string) => authApi.enableTotp({ code }),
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
      void queryClient.invalidateQueries({ queryKey: queryKeys.auth.me() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.auth.sessions() });
      setSetupData(null);
      setVerificationCode('');
      setEnableError(null);
      setRecoveryCodes(res.recovery_codes);
      toast({
        severity: 'success',
        title: 'Two-factor authentication enabled',
        description: 'Save your recovery codes before closing the dialog.',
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
          message: err instanceof Error ? err.message : 'Verification failed. Check your authenticator code.',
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

  const handleEnableSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!isValidSixDigitCode(verificationCode)) {
      setEnableError({ message: 'Enter a valid 6-digit numeric verification code.' });
      return;
    }
    setEnableError(null);
    enableMutation.mutate(verificationCode.trim());
  };

  const qrDataUrl = setupData?.qr_svg ? toSafeSvgDataUrl(setupData.qr_svg) : null;
  const isTotpEnabled = Boolean(admin?.totp_enabled);

  return (
    <section
      aria-labelledby="totp-security-heading"
      className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 id="totp-security-heading" className="type-heading-display text-[#F8FAFC]">
            Two-Factor Authentication (TOTP)
          </h2>
          <p className="type-body text-[#A0A4B8]">
            Protect administrator sign-in and password resets with an RFC 6238 authenticator app.
          </p>
        </div>
        <StatusBadge
          variant={isTotpEnabled ? 'active' : 'muted'}
          label={isTotpEnabled ? '2FA Enabled' : '2FA Disabled'}
        />
      </div>

      {setupError ? (
        <InlineAlertBanner severity="error" code={setupError.code} message={setupError.message} />
      ) : null}

      {isTotpEnabled ? (
        <div className="flex flex-col gap-4 rounded-[12px] border border-white/8 bg-[#0D0D14] p-4">
          <div className="flex items-start gap-2.5">
            <StatusOk size={16} className="mt-0.5 shrink-0 text-[#34D399]" />
            <div className="flex flex-col gap-1">
              <p className="type-table text-[#F8FAFC]">Two-factor authentication is active</p>
              <p className="type-meta text-[#A0A4B8]">
                A 6-digit authenticator code is required for sign-in, password changes, and admin password
                resets.
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-end gap-2">
            <Button variant="danger-outline" size="md" onClick={() => setDisableDialogOpen(true)}>
              Disable 2FA
            </Button>
          </div>
        </div>
      ) : setupData ? (
        <form onSubmit={handleEnableSubmit} className="flex flex-col gap-4" noValidate>
          <div className="flex flex-col items-start gap-4 sm:flex-row">
            {qrDataUrl ? (
              <div className="inline-flex shrink-0 rounded-[12px] bg-white p-2">
                <img
                  src={qrDataUrl}
                  alt="TOTP enrollment QR code"
                  width={168}
                  height={168}
                  className="block size-[168px]"
                />
              </div>
            ) : (
              <div className="flex size-[184px] shrink-0 items-center justify-center rounded-[12px] border border-white/10 bg-[#0D0D14] p-3 text-center">
                <span className="type-meta text-[#A0A4B8]">
                  QR image unavailable. Enter the secret key manually.
                </span>
              </div>
            )}

            <div className="flex min-w-0 flex-1 flex-col gap-3">
              <div className="flex flex-col gap-1.5 rounded-[12px] border border-white/8 bg-[#0D0D14] p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="type-header text-[#A0A4B8]">Manual Secret Key</span>
                  <button
                    type="button"
                    aria-label="Copy TOTP shared secret"
                    onClick={() => void handleCopy('secret', setupData.secret)}
                    className="waygate-touch-target inline-flex items-center gap-1 rounded-[8px] px-2 py-1 text-[0.75rem] font-medium text-[#A0A4B8] hover:bg-white/6 hover:text-[#F8FAFC]"
                  >
                    {copiedField === 'secret' ? (
                      <>
                        <StatusOk size={14} className="text-[#34D399]" />
                        <span className="text-[#34D399]">Copied</span>
                      </>
                    ) : (
                      <>
                        <Copy size={14} />
                        <span>Copy</span>
                      </>
                    )}
                  </button>
                </div>
                <code translate="no" className="type-mono break-all text-[#F8FAFC]">
                  {setupData.secret}
                </code>
              </div>

              <div className="flex flex-col gap-1.5 rounded-[12px] border border-white/8 bg-[#0D0D14] p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="type-header text-[#A0A4B8]">Provisioning URI</span>
                  <button
                    type="button"
                    aria-label="Copy otpauth URI"
                    onClick={() => void handleCopy('uri', setupData.otpauth_uri)}
                    className="waygate-touch-target inline-flex items-center gap-1 rounded-[8px] px-2 py-1 text-[0.75rem] font-medium text-[#A0A4B8] hover:bg-white/6 hover:text-[#F8FAFC]"
                  >
                    {copiedField === 'uri' ? (
                      <>
                        <StatusOk size={14} className="text-[#34D399]" />
                        <span className="text-[#34D399]">Copied</span>
                      </>
                    ) : (
                      <>
                        <Copy size={14} />
                        <span>Copy</span>
                      </>
                    )}
                  </button>
                </div>
                <code translate="no" className="type-mono-sm break-all text-[#A0A4B8]">
                  {setupData.otpauth_uri}
                </code>
              </div>

              <span className="sr-only" aria-live="polite">
                {copiedField === 'secret'
                  ? 'TOTP shared secret copied.'
                  : copiedField === 'uri'
                    ? 'Provisioning URI copied.'
                    : ''}
              </span>
            </div>
          </div>

          {enableError ? (
            <InlineAlertBanner
              severity="error"
              code={enableError.code}
              message={enableError.message}
              retryAfterSec={enableError.retryAfterSec}
            />
          ) : null}

          <FormField
            id="totp-enable-code"
            label="Verification Code"
            required
            helperText="Enter the 6-digit code shown in your authenticator app."
          >
            <TextInput
              id="totp-enable-code"
              name="code"
              value={verificationCode}
              onChange={(event) => setVerificationCode(event.target.value)}
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={6}
              spellCheck={false}
              monospace
              placeholder="123456…"
              hasError={Boolean(enableError)}
            />
          </FormField>

          <div className="flex flex-wrap items-center justify-end gap-2">
            <Button
              variant="secondary"
              size="md"
              disabled={enableMutation.isPending}
              onClick={() => {
                setSetupData(null);
                setVerificationCode('');
                setEnableError(null);
              }}
            >
              Cancel
            </Button>
            <Button type="submit" variant="primary" size="md" loading={enableMutation.isPending}>
              Enable 2FA
            </Button>
          </div>
        </form>
      ) : (
        <div className="flex flex-col gap-3 rounded-[12px] border border-white/8 bg-[#0D0D14] p-4">
          <p className="type-body text-[#A0A4B8]">
            Two-factor authentication is currently disabled on this administrator account.
          </p>
          <div className="flex items-center justify-end">
            <Button
              variant="primary"
              size="md"
              leftIcon={<Key size={15} />}
              loading={setupMutation.isPending}
              onClick={() => setupMutation.mutate()}
            >
              Set Up 2FA
            </Button>
          </div>
        </div>
      )}

      <RecoveryCodesModal
        open={Boolean(recoveryCodes && recoveryCodes.length > 0)}
        codes={recoveryCodes ?? []}
        onClose={() => setRecoveryCodes(null)}
      />

      <DisableTotpDialog open={disableDialogOpen} onOpenChange={setDisableDialogOpen} />
    </section>
  );
}
