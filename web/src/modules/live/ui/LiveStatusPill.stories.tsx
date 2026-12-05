import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { LiveStatusPill } from './LiveStatusPill';

const meta = preview.meta({
  title: 'Live/LiveStatusPill',
  component: LiveStatusPill,
  args: {
    state: 'live',
    paused: false,
    onTogglePaused: fn(),
    onReconnect: fn(),
  },
});

export const AllStates = meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-3">
      <LiveStatusPill state="live" paused={false} onTogglePaused={fn()} />
      <LiveStatusPill state="paused" paused onTogglePaused={fn()} />
      <LiveStatusPill state="connecting" onReconnect={fn()} />
      <LiveStatusPill state="reconnecting" onReconnect={fn()} />
      <LiveStatusPill state="polling" onReconnect={fn()} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    const pills = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(pills).toHaveLength(5);
    for (const pill of pills) {
      await expect(pill.querySelector('.waygate-pill-label, .waygate-pill-label-lower')).not.toBeNull();
    }
  },
});

export const InteractivePauseToggle = meta.story({
  args: {
    state: 'live',
    paused: false,
  },
  play: async ({ canvas, userEvent, args }) => {
    const pauseBtn = canvas.getByRole('button', { name: /pause live updates/i });
    await userEvent.click(pauseBtn);
    await expect(args.onTogglePaused).toHaveBeenCalledTimes(1);
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <div className="flex flex-wrap items-center gap-3">
      <LiveStatusPill state="live" paused={false} onTogglePaused={fn()} />
      <LiveStatusPill state="paused" paused onTogglePaused={fn()} />
      <LiveStatusPill state="polling" onReconnect={fn()} />
    </div>
  ),
});
