import { Button } from '@/common/ui';
import { useI18n } from '@/i18n';
import { CHAIN_QUICK_PRESETS, type ChainQuickPresetId } from '../model/chainQuickPresets';

export interface ChainQuickPresetsBarProps {
  onSelectPreset: (preset: ChainQuickPresetId) => void;
  disabled?: boolean;
}

export function ChainQuickPresetsBar({ onSelectPreset, disabled = false }: ChainQuickPresetsBarProps) {
  const { t } = useI18n();

  return (
    <section
      data-testid="chain-quick-presets"
      aria-label={t('chains.presets.title')}
      className="waygate-card flex flex-col gap-2.5 rounded-lg border border-line-hairline bg-surface px-4 py-3 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between"
    >
      <div className="flex min-w-0 flex-col gap-0.5">
        <span className="type-table font-semibold text-fg">{t('chains.presets.title')}</span>
        <span className="type-meta text-fg-secondary">{t('chains.presets.subtitle')}</span>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {CHAIN_QUICK_PRESETS.map((preset) => (
          <Button
            key={preset.id}
            variant="secondary"
            size="sm"
            disabled={disabled}
            title={t(preset.descriptionId)}
            data-testid={`chain-preset-${preset.id}`}
            onClick={() => onSelectPreset(preset.id)}
          >
            {t(preset.labelId)}
          </Button>
        ))}
      </div>
    </section>
  );
}
