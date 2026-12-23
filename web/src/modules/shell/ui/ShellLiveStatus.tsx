import type { SSEConnectionState } from '@/api/sseClient';
import { cn } from '@/common/cn';
import { LiveDot, PauseIcon, PlayIcon, Refresh } from '@/common/ui';
import type { LiveDotTone } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface ShellLiveStatusProps {
  state: SSEConnectionState;
  paused?: boolean;
  onTogglePaused?: () => void;
  onReconnect?: () => void;
  className?: string;
}

const LIVE_STATE_TONE: Record<SSEConnectionState, { dot: LiveDotTone; text: string }> = {
  live: { dot: 'ok', text: 'text-fg-secondary' },
  paused: { dot: 'muted', text: 'text-fg-muted' },
  connecting: { dot: 'warn', text: 'text-warn' },
  reconnecting: { dot: 'warn', text: 'text-warn' },
  polling: { dot: 'warn', text: 'text-warn' },
};

function resolveLiveTone(state: SSEConnectionState, paused?: boolean) {
  const effectivePaused = paused ?? state === 'paused';
  const effectiveState: SSEConnectionState = effectivePaused ? 'paused' : state;
  const tone = LIVE_STATE_TONE[effectiveState];
  const animated =
    effectiveState === 'live' || effectiveState === 'connecting' || effectiveState === 'reconnecting';
  return { effectivePaused, effectiveState, tone, animated };
}

export function ShellLiveStatus({
  state,
  paused,
  onTogglePaused,
  onReconnect,
  className,
}: ShellLiveStatusProps) {
  const { t } = useI18n();
  const { effectivePaused, effectiveState, tone, animated } = resolveLiveTone(state, paused);

  const statusLabel =
    effectiveState === 'live'
      ? t('live.statusLive')
      : effectiveState === 'paused'
        ? t('live.statusPaused')
        : effectiveState === 'polling'
          ? t('live.statusPolling')
          : effectiveState === 'connecting'
            ? t('live.statusConnecting')
            : t('live.statusReconnecting');

  const announcement =
    effectiveState === 'live'
      ? t('live.announceLive')
      : effectiveState === 'paused'
        ? t('live.announcePaused')
        : effectiveState === 'polling'
          ? t('live.announcePolling')
          : effectiveState === 'reconnecting'
            ? t('live.announceReconnecting')
            : '';

  const showReconnect =
    (effectiveState === 'polling' || effectiveState === 'reconnecting') && Boolean(onReconnect);

  return (
    <div
      className={cn(
        'inline-flex h-9 items-center gap-2 rounded-md px-2 text-[0.75rem] font-medium md:h-8 md:gap-1.5',
        className,
      )}
    >
      <span className="sr-only" aria-live="polite">
        {announcement}
      </span>
      <LiveDot tone={tone.dot} live={animated} size="sm" />
      <span className={cn('whitespace-nowrap', tone.text)}>{statusLabel}</span>

      {onTogglePaused ? (
        <button
          type="button"
          onClick={onTogglePaused}
          aria-pressed={effectivePaused}
          aria-label={effectivePaused ? t('live.resumeUpdates') : t('live.pauseUpdates')}
          title={effectivePaused ? t('live.resumeUpdates') : t('live.pauseUpdates')}
          className="waygate-touch-target grid size-9 shrink-0 place-items-center rounded-sm text-fg-muted transition-[background-color,color] duration-150 ease-out hover:bg-elevated hover:text-fg md:size-6"
        >
          {effectivePaused ? <PlayIcon size={12} /> : <PauseIcon size={12} />}
        </button>
      ) : null}

      {showReconnect ? (
        <button
          type="button"
          onClick={onReconnect}
          aria-label={t('live.reconnectNow')}
          title={t('live.reconnectNow')}
          className="waygate-touch-target grid size-9 shrink-0 place-items-center rounded-sm text-warn transition-[background-color,color] duration-150 ease-out hover:bg-warn-tint md:size-6"
        >
          <Refresh size={12} />
        </button>
      ) : null}
    </div>
  );
}

export function ShellLiveStatusCompactButton({
  state,
  paused,
  onTogglePaused,
  onReconnect,
  className,
}: ShellLiveStatusProps) {
  const { t } = useI18n();
  const { effectivePaused, tone, animated } = resolveLiveTone(state, paused);

  return (
    <button
      type="button"
      onClick={onTogglePaused ?? onReconnect}
      aria-pressed={onTogglePaused ? effectivePaused : undefined}
      aria-label={effectivePaused ? t('live.resumeUpdates') : t('live.pauseUpdates')}
      className={cn(
        'waygate-touch-target grid size-9 shrink-0 place-items-center rounded-md text-fg-secondary transition-[background-color] duration-150 ease-out hover:bg-elevated',
        className,
      )}
    >
      <LiveDot tone={tone.dot} live={animated} size="sm" />
    </button>
  );
}
