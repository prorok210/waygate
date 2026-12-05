import type { CreateNodeJoinTokenResponse } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  Check,
  Copy,
  FormField,
  InlineAlertBanner,
  SegmentedControl,
  Select,
  StatusBadge,
  Terminal,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatCountdown } from '../hooks/useReverseJoinToken';
import { buildCloudInitSnippet, type JoinOutputFormat } from '../model/cloudInitSnippet';

export interface ReverseTunnelJoinSectionProps {
  tunnelEnabled: boolean;
  loadingStatus: boolean;
  nodeName: string;
  onNodeNameChange: (val: string) => void;
  ttlMinutes: string;
  onTtlMinutesChange: (val: string) => void;
  outputFormat?: JoinOutputFormat;
  onOutputFormatChange?: (val: JoinOutputFormat) => void;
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
  outputFormat = 'cli',
  onOutputFormatChange,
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

  const isCloudInit = outputFormat === 'cloud-init';
  const snippetText = generated
    ? isCloudInit
      ? buildCloudInitSnippet({
          serverUrl: generated.server_url,
          token: generated.token,
          caSha256: generated.ca_sha256,
          nodeName: generated.node_name,
        })
      : generated.join_command
    : '';
  const snippetLabel = isCloudInit
    ? t('nodes.addDrawer.reverseCloudInitLabel')
    : t('nodes.addDrawer.reverseCommandLabel');
  const copyButtonLabel = copied
    ? t('nodes.addDrawer.reverseCopiedBtn')
    : isCloudInit
      ? t('nodes.addDrawer.reverseCopyCloudInitBtn')
      : t('nodes.addDrawer.reverseCopyBtn');

  const ttlOptions = [
    { value: '15', label: t('nodes.addDrawer.reverseTtl15m') },
    { value: '60', label: t('nodes.addDrawer.reverseTtl1h') },
    { value: '360', label: t('nodes.addDrawer.reverseTtl6h') },
    { value: '1440', label: t('nodes.addDrawer.reverseTtl24h') },
  ];

  return (
    <div data-testid="reverse-tunnel-join-section" className="flex flex-col gap-4">
      <div className="rounded-md border border-line-hairline bg-elevated px-3.5 py-2.5 text-[0.8125rem] text-fg-secondary">
        {t('nodes.addDrawer.reverseIntro')}
      </div>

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
            disabled={!tunnelEnabled || isGenerating}
            onChange={(e) => onNodeNameChange(e.target.value)}
          />
        </FormField>

        <FormField id="reverse-join-ttl" label={t('nodes.addDrawer.reverseTtlLabel')}>
          <Select
            id="reverse-join-ttl"
            value={ttlMinutes}
            options={ttlOptions}
            disabled={!tunnelEnabled || isGenerating}
            onValueChange={onTtlMinutesChange}
          />
        </FormField>
      </div>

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

      {generated ? (
        <div
          data-testid="reverse-join-command-box"
          className="flex flex-col gap-3 rounded-lg border border-info/35 bg-surface p-3.5"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div data-testid="reverse-join-format-toggle" className="flex flex-wrap items-center gap-2.5">
              <SegmentedControl
                value={outputFormat}
                onValueChange={(next) => onOutputFormatChange?.(next)}
                aria-label={t('nodes.addDrawer.reverseOutputFormatAria')}
                size="sm"
                options={[
                  { value: 'cli', label: t('nodes.addDrawer.reverseFormatCli') },
                  { value: 'cloud-init', label: t('nodes.addDrawer.reverseFormatCloudInit') },
                ]}
              />
              <span className="type-meta font-semibold text-fg">{snippetLabel}</span>
            </div>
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
            aria-label={snippetLabel}
            data-testid="reverse-join-command-text"
            data-format={outputFormat}
            className={cn(
              'type-mono-sm m-0 rounded-md border border-line-hairline bg-input px-3 py-2.5 text-fg select-all',
              isCloudInit ? 'max-h-72 overflow-auto' : 'overflow-x-auto',
            )}
          >
            <code>{snippetText}</code>
          </pre>

          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="type-meta text-fg-secondary">
              {isCloudInit
                ? t('nodes.addDrawer.reverseCloudInitNote')
                : t('nodes.addDrawer.reverseOneTimeNote')}
            </span>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              data-testid="copy-join-command-btn"
              leftIcon={copied ? <Check size={14} /> : <Copy size={14} />}
              onClick={onCopy}
            >
              {copyButtonLabel}
            </Button>
          </div>
        </div>
      ) : null}
    </div>
  );
}
