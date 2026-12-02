import preview from '../../../.storybook/preview';
import { LiveDot, LiveMeterBar, type LiveDotTone } from './index';

const meta = preview.meta({
  title: 'UI/LiveIndicators',
  component: LiveDot,
});

const DOT_TONES: readonly { tone: LiveDotTone; label: string; live: boolean }[] = [
  { tone: 'ok', label: 'Healthy (live)', live: true },
  { tone: 'info', label: 'CPU / Throughput (live)', live: true },
  { tone: 'purple', label: 'Memory / Subs (live)', live: true },
  { tone: 'warn', label: 'Degraded (live)', live: true },
  { tone: 'crit', label: 'Offline / Critical', live: false },
  { tone: 'accent', label: 'Control Accent', live: false },
  { tone: 'muted', label: 'Disabled', live: false },
];

export const DotsAndLiveBars = meta.story({
  render: () => (
    <div className="flex max-w-lg flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5">
      <div className="flex flex-wrap items-center gap-4">
        {DOT_TONES.map((item) => (
          <div key={item.tone} className="inline-flex items-center gap-2 text-[0.8125rem] text-fg-secondary">
            <LiveDot tone={item.tone} live={item.live} />
            <span>{item.label}</span>
          </div>
        ))}
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <LiveMeterBar
          label="CPU"
          valueText="24.5%"
          secondaryText="L 0.42"
          percent={24.5}
          tone="info"
          autoEscalate
          live
        />
        <LiveMeterBar
          label="RAM"
          valueText="52.0%"
          secondaryText="1.0 / 2.0 GiB"
          percent={52}
          tone="purple"
          autoEscalate
          live
        />
        <LiveMeterBar label="Disk" valueText="81.2%" percent={81.2} tone="ok" autoEscalate live />
      </div>
    </div>
  ),
});
