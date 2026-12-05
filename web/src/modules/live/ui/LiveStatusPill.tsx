import type { SSEConnectionState } from '@/api/sseClient';
import { cn } from '@/common/cn';
import { LiveDot, getPillLabelClass } from '@/common/ui';
import type { LiveDotTone } from '@/common/ui';
import { PauseIcon, PlayIcon, Refresh } from '@/common/ui/icons';
import { useI18n } from '@/i18n';

export interface LiveStatusPillProps {
  state: SSEConnectionState;
  paused?: boolean;
  onTogglePaused?: () => void;
  onReconnect?: () => void;
  className?: string;
}

const STATE_TONE_CLASS: Record<SSEConnectionState, { pill: string; dotTone: LiveDotTone }> = {
  live: {
    pill: 'border-ok/35 bg-ok-tint text-ok',
    dotTone: 'ok',
  },
  paused: {
    pill: 'border-line-rim bg-muted-tint text-fg-secondary',
    dotTone: 'muted',
  },
  connecting: {
    pill: 'border-warn/35 bg-warn-tint text-warn',
    dotTone: 'warn',
  },
  reconnecting: {
    pill: 'border-warn/35 bg-warn-tint text-warn',
    dotTone: 'warn',
  },
  polling: {
    pill: 'border-warn/40 bg-warn-tint text-warn',
    dotTone: 'warn',
  },
};

export function LiveStatusPill({
  state,
  paused,
  onTogglePaused,
  onReconnect,
  className,
}: LiveStatusPillProps) {
  const { t } = useI18n();
  const isPaused = paused ?? state === 'paused';
  const effectiveState: SSEConnectionState = isPaused ? 'paused' : state;
  const tone = STATE_TONE_CLASS[effectiveState];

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
        'waygate-pill inline-flex h-9 items-center gap-1.5 rounded-full border px-2.5 text-[0.75rem] leading-none font-medium md:h-10 md:px-3',
        tone.pill,
        className,
      )}
    >
      <span className="sr-only" aria-live="polite">
        {announcement}
      </span>

      <LiveDot
        tone={tone.dotTone}
        live={
          effectiveState === 'live' || effectiveState === 'connecting' || effectiveState === 'reconnecting'
        }
        size="sm"
      />
      <span className={cn('whitespace-nowrap', getPillLabelClass(statusLabel))}>{statusLabel}</span>

      {onTogglePaused ? (
        <button
          type="button"
          onClick={onTogglePaused}
          aria-pressed={isPaused}
          aria-label={isPaused ? t('live.resumeUpdates') : t('live.pauseUpdates')}
          title={isPaused ? t('live.resumeUpdates') : t('live.pauseUpdates')}
          className="waygate-touch-target inline-flex size-6 shrink-0 items-center justify-center rounded-full border border-line-hairline bg-elevated/80 text-fg transition-[border-color,background-color] duration-150 ease-out hover:border-accent-signal hover:bg-elevated"
        >
          {isPaused ? <PlayIcon size={12} /> : <PauseIcon size={12} />}
        </button>
      ) : null}

      {showReconnect ? (
        <button
          type="button"
          onClick={onReconnect}
          aria-label={t('live.reconnectNow')}
          title={t('live.reconnectNow')}
          className="waygate-touch-target inline-flex size-6 shrink-0 items-center justify-center rounded-full border border-warn/40 bg-elevated/80 text-fg transition-[border-color,background-color] duration-150 ease-out hover:border-accent-signal hover:bg-elevated"
        >
          <Refresh size={12} />
        </button>
      ) : null}
    </div>
  );
}
