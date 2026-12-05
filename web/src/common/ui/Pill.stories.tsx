import { expect } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { CoreHaproxy, CoreXray, GatewayHex, StatusOk } from './icons';
import { Pill, PillLabel } from './Pill';

const meta = preview.meta({
  title: 'UI/Pill',
  component: Pill,
  args: {
    size: 'sm',
    children: 'xray',
  },
});

export const SizesAndTypography = meta.story({
  render: () => (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <Pill size="xs" className="border-line-hairline bg-input text-fg-secondary">
          12
        </Pill>
        <Pill
          size="sm"
          icon={<CoreXray size={14} />}
          className="border-series-teal/35 bg-surface text-series-teal"
        >
          xray
        </Pill>
        <Pill
          size="sm"
          icon={<CoreHaproxy size={14} />}
          className="border-series-orchid/35 bg-surface text-series-orchid"
        >
          haproxy
        </Pill>
        <Pill
          size="sm"
          icon={<GatewayHex size={14} />}
          className="border-accent-signal/35 bg-violet-tint text-accent-signal"
        >
          gateway
        </Pill>
        <Pill size="md" icon={<StatusOk size={14} />} className="border-ok/35 bg-ok-tint text-ok">
          VLESS REALITY
        </Pill>
      </div>
      <div className="flex max-w-44 items-center gap-2 rounded-md border border-line-hairline bg-surface p-2">
        <Pill size="sm" truncate className="border-line-rim bg-input text-fg">
          very-long-node-hostname-that-truncates.example.com
        </Pill>
      </div>
      <div className="flex items-center gap-2">
        <span className="waygate-pill inline-flex h-6 items-center rounded-full border border-line-hairline bg-input px-2.5 text-[0.75rem] leading-none text-fg">
          <PillLabel>http</PillLabel>
        </span>
        <span className="waygate-pill inline-flex h-6 items-center rounded-full border border-line-hairline bg-input px-2.5 text-[0.75rem] leading-none text-fg">
          <PillLabel>Mixed Case 443</PillLabel>
        </span>
      </div>
    </div>
  ),
  play: async ({ canvasElement }) => {
    const pills = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(pills.length).toBeGreaterThanOrEqual(6);
    await expect(canvasElement.querySelector('.waygate-pill-label-lower')).not.toBeNull();
    await expect(canvasElement.querySelector('.waygate-pill-label')).not.toBeNull();
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      <Pill size="sm" icon={<StatusOk size={14} />} className="border-ok/35 bg-ok-tint text-ok">
        В сети
      </Pill>
      <Pill size="xs" className="border-line-hairline bg-input text-fg-secondary">
        по умолч.
      </Pill>
      <Pill size="md" className="border-accent-signal/35 bg-violet-tint text-accent-signal">
        {4}
      </Pill>
    </div>
  ),
});
