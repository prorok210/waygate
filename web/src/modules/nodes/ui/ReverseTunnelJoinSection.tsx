import type { CreateNodeJoinTokenResponse } from '@/api/types';
import {
  Button,
  Check,
  Copy,
  FormField,
  InlineAlertBanner,
  Pill,
  PillLabel,
  Select,
  StatusBadge,
  Terminal,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatCountdown } from '../hooks/useReverseJoinToken';

export interface ReverseTunnelJoinSectionProps {
  tunnelEnabled: boolean;
  loadingStatus: boolean;
  nodeName: string;
  onNodeNameChange: (val: string) => void;
  ttlMinutes: string;
  onTtlMinutesChange: (val: string) => void;
  appliedPresetTags?: readonly string[];
  hideActions?: boolean;
  generated: CreateNodeJoinTokenResponse | null;
  remainingSec: number;
  isExpired: boolean;
  copied: boolean;
  error: string | null;
  isGenerating: boolean;
  isRevoking: boolean;
  onGenerate: () => void;
  onRevoke: () => void;
  onCopy: () => void;
}

export function ReverseTunnelJoinSection({
  tunnelEnabled,
  loadingStatus,
  nodeName,
  onNodeNameChange,
  ttlMinutes,
  onTtlMinutesChange,
  appliedPresetTags = [],
  hideActions = false,
  generated,
  remainingSec,
  isExpired,
  copied,
  error,
  isGenerating,
  isRevoking,
  onGenerate,
  onRevoke,
  onCopy,
}: ReverseTunnelJoinSectionProps) {
  const { t } = useI18n();

  const ttlOptions = [
    { value: '15', label: t('nodes.addDrawer.reverseTtl15m') },
    { value: '60', label: t('nodes.addDrawer.reverseTtl1h') },
    { value: '360', label: t('nodes.addDrawer.reverseTtl6h') },
    { value: '1440', label: t('nodes.addDrawer.reverseTtl24h') },
  ];

  return (
    <div data-testid="reverse-tunnel-join-section" className="flex flex-col gap-4">
      <p className="text-[0.8125rem] leading-relaxed text-fg-secondary">
        {t('nodes.addDrawer.reverseIntro')}
      </p>

      {!loadingStatus && !tunnelEnabled ? (
        <InlineAlertBanner
          severity="warning"
          title={t('nodes.addDrawer.reverseDisabledTitle')}
          message={t('nodes.addDrawer.reverseDisabledBody')}
        />
      ) : null}

      {error ? <InlineAlertBanner severity="error" message={error} /> : null}

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField
          id="reverse-join-node-name"
          label={t('nodes.addDrawer.reverseNodeNameLabel')}
          optional
          helperText={t('nodes.addDrawer.reverseNodeNameHelper')}
        >
          <TextInput
            id="reverse-join-node-name"
            placeholder="edge-eu-01"
            monospace
            value={nodeName}
            disabled={(!loadingStatus && !tunnelEnabled) || isGenerating}
            onChange={(e) => onNodeNameChange(e.target.value)}
          />
        </FormField>

        <FormField id="reverse-join-ttl" label={t('nodes.addDrawer.reverseTtlLabel')}>
          <Select
            id="reverse-join-ttl"
            value={ttlMinutes}
            options={ttlOptions}
            disabled={(!loadingStatus && !tunnelEnabled) || isGenerating}
            onValueChange={onTtlMinutesChange}
          />
        </FormField>
      </div>

      {generated ? (
        <div
          data-testid="reverse-join-command-box"
          className="flex flex-col gap-3 rounded-lg border border-info/35 bg-surface p-3.5"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="type-meta font-semibold text-fg">
              {t('nodes.addDrawer.reverseCommandLabel')}
            </span>
            <StatusBadge
              tone={isExpired ? 'crit' : 'info'}
              size="sm"
              label={
                isExpired
                  ? t('nodes.addDrawer.reverseExpired')
                  : t('nodes.addDrawer.reverseExpiresIn', { remaining: formatCountdown(remainingSec) })
              }
            />
          </div>

          <pre
            translate="no"
            tabIndex={0}
            aria-label={t('nodes.addDrawer.reverseCommandLabel')}
            data-testid="reverse-join-command-text"
            className="type-mono-sm m-0 overflow-x-auto rounded-md border border-line-hairline bg-input px-3 py-2.5 text-fg select-all"
          >
            <code>{generated.join_command}</code>
          </pre>

          {appliedPresetTags.length > 0 ? (
            <div
              data-testid="reverse-join-preset-summary"
              className="flex flex-col gap-1.5 rounded-md border border-line-hairline bg-elevated/45 px-3 py-2"
            >
              <span className="type-meta text-fg-secondary">
                {t('nodes.addDrawer.reversePresetAppliedNote')}
              </span>
              <div className="flex flex-wrap gap-1.5">
                {appliedPresetTags.map((tag) => (
                  <Pill key={tag} size="sm" className="border-line-rim bg-surface text-fg">
                    <PillLabel>{tag}</PillLabel>
                  </Pill>
                ))}
              </div>
            </div>
          ) : null}

          <div className="flex items-center justify-between gap-3">
            <span className="type-meta min-w-0 flex-1 text-fg-secondary">
              {t('nodes.addDrawer.reverseOneTimeNote')}
            </span>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              className="shrink-0 whitespace-nowrap"
              data-testid="copy-join-command-btn"
              leftIcon={copied ? <Check size={14} /> : <Copy size={14} />}
              onClick={onCopy}
            >
              {copied ? t('nodes.addDrawer.reverseCopiedBtn') : t('nodes.addDrawer.reverseCopyBtn')}
            </Button>
          </div>
        </div>
      ) : null}

      {!hideActions ? (
        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant="primary"
            size="md"
            data-testid="generate-join-command-btn"
            leftIcon={<Terminal size={15} />}
            loading={isGenerating}
            disabled={!tunnelEnabled}
            onClick={onGenerate}
          >
            {isGenerating
              ? t('nodes.addDrawer.reverseGenerating')
              : generated
                ? t('nodes.addDrawer.reverseRegenerateBtn')
                : t('nodes.addDrawer.reverseGenerateBtn')}
          </Button>

          {generated ? (
            <Button
              type="button"
              variant="danger-outline"
              size="md"
              data-testid="revoke-join-token-btn"
              loading={isRevoking}
              onClick={onRevoke}
            >
              {t('nodes.addDrawer.reverseRevokeBtn')}
            </Button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
