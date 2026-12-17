import { expect } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { CoreHaproxy, CoreSingbox, CoreXray, StatusBadge, type StatusVariant } from './index';

const meta = preview.meta({
  title: 'UI/StatusBadge',
  component: StatusBadge,
  args: {
    variant: 'up',
  },
});

const SHOWCASE_VARIANTS: readonly StatusVariant[] = [
  'up',
  'degraded',
  'unreachable',
  'disabled',
  'in_sync',
  'drifted',
  'active',
  'limited',
  'critical',
  'warning',
  'verifying',
  'xray',
  'haproxy',
  'singbox',
];

export const AllStates = meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      {SHOWCASE_VARIANTS.map((variant) => (
        <StatusBadge key={variant} variant={variant} />
      ))}
    </div>
  ),
});

export const CompactAndLowercaseCores = meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      <StatusBadge variant="xray" size="sm" />
      <StatusBadge variant="haproxy" size="sm" />
      <StatusBadge variant="singbox" size="sm" />
      <StatusBadge variant="info" label="gateway" size="sm" />
      <StatusBadge variant="up" label="template" size="sm" />
      <StatusBadge variant="up" size="sm" />
      <StatusBadge variant="degraded" size="sm" />
      <StatusBadge variant="disabled" size="sm" />
    </div>
  ),
  play: async ({ canvasElement }) => {
    const badges = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(badges.length).toBe(8);
    for (const badge of badges) {
      await expect(getComputedStyle(badge).lineHeight).toBe('12px');
    }
  },
});

export const EdgeCasesAndLongLabels = meta.story({
  render: () => (
    <div className="flex max-w-[260px] flex-wrap items-center gap-2">
      <StatusBadge variant="up" label="Включена" />
      <StatusBadge variant="disabled" label="Отключена" />
      <StatusBadge variant="degraded" label="xhttp · vision" />
      <StatusBadge variant="critical" label="Very Long Diagnostic Badge Status Text Without Wrapping" />
    </div>
  ),
});

export const CoreIconSizes = meta.story({
  render: () => (
    <div className="flex items-center gap-4 text-fg">
      <CoreSingbox size={12} title="sing-box 12px" />
      <CoreSingbox size={16} title="sing-box 16px" />
      <CoreSingbox size={20} title="sing-box 20px" />
      <CoreXray size={16} title="xray 16px" />
      <CoreHaproxy size={16} title="haproxy 16px" />
    </div>
  ),
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      {SHOWCASE_VARIANTS.map((variant) => (
        <StatusBadge key={variant} variant={variant} />
      ))}
    </div>
  ),
});
