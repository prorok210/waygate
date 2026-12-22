import type { CreateNodeJoinTokenResponse } from '@/api/types';
import { Button, FormField, InlineAlertBanner, Select, Terminal, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { JoinCommandBox } from './JoinCommandBox';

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
          optionalLabel={t('common.optional')}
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
        <JoinCommandBox
          generated={generated}
          appliedPresetTags={appliedPresetTags}
          remainingSec={remainingSec}
          isExpired={isExpired}
          copied={copied}
          variant="inline"
          onCopy={onCopy}
        />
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
