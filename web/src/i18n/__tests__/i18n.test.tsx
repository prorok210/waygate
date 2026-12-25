import { fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ConfirmDialog, DataTable, Dialog, Drawer, FormField, TextInput, useToast } from '@/common/ui';
import { TelemetryChart } from '@/common/ui/TelemetryChart';
import {
  I18nProvider,
  LANG_STORAGE_KEY,
  LangSwitcher,
  applyLang,
  detectInitialLang,
  formatPlural,
  loadLocale,
  translate,
  useDataTableLabels,
  useI18n,
  useSseStateLabel,
  useStatusLabel,
  useTelemetryChartLabels,
  type I18nKey,
} from '@/i18n';
import { en } from '@/i18n/locales/en';
import { ru } from '@/i18n/locales/ru';
import { renderWithProviders } from '@/test/testUtils';

function collectLeafKeys(obj: Record<string, unknown>, prefix = ''): string[] {
  const keys: string[] = [];
  for (const [key, value] of Object.entries(obj)) {
    const full = prefix ? `${prefix}.${key}` : key;
    if (typeof value === 'string') {
      keys.push(full);
    } else if (typeof value === 'object' && value !== null) {
      keys.push(...collectLeafKeys(value as Record<string, unknown>, full));
    }
  }
  return keys;
}

function SampleConsumer() {
  const { lang, t } = useI18n();
  return (
    <div>
      <span data-testid="lang">{lang}</span>
      <span data-testid="title">{t('overview.title')}</span>
      <span data-testid="interpolated">{t('common.secondsAgo', { n: 12 })}</span>
      <LangSwitcher />
    </div>
  );
}

describe('i18n', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.documentElement.lang = '';
  });

  it('has complete 1:1 non-empty key parity between EN and RU dictionaries', () => {
    const enKeys = collectLeafKeys(en).sort();
    const ruKeys = collectLeafKeys(ru).sort();
    expect(ruKeys).toEqual(enKeys);
    expect(enKeys.length).toBeGreaterThan(80);

    for (const key of enKeys) {
      expect(translate('en', key as I18nKey).trim().length).toBeGreaterThan(0);
      expect(translate('ru', key as I18nKey).trim().length).toBeGreaterThan(0);
    }
  });

  it('loads locale dictionaries dynamically on demand', async () => {
    const loadedEn = await loadLocale('en');
    const loadedRu = await loadLocale('ru');
    expect(loadedEn.overview.title).toBe('Cluster Overview');
    expect(loadedRu.overview.title).toBe('Обзор кластера');
  });

  it('defaults to en when localStorage is empty or invalid', () => {
    expect(detectInitialLang()).toBe('en');
    window.localStorage.setItem(LANG_STORAGE_KEY, 'de');
    expect(detectInitialLang()).toBe('en');
    window.localStorage.setItem(LANG_STORAGE_KEY, 'ru');
    expect(detectInitialLang()).toBe('ru');
  });

  it('interpolates {{var}} placeholders and preserves unmatched tokens', () => {
    expect(translate('en', 'common.copied', { label: 'Token' })).toBe('Token copied to clipboard.');
    expect(translate('ru', 'common.copied', { label: 'Токен' })).toBe('Скопировано в буфер обмена: Токен.');
    expect(translate('en', 'common.secondsAgo', {})).toBe('{{n}}s ago');
  });

  it('selects grammatically accurate Russian and English plural forms via Intl.PluralRules', () => {
    const ruChains = {
      one: 'Настроена {{count}} цепочка',
      few: 'Настроены {{count}} цепочки',
      many: 'Настроено {{count}} цепочек',
      other: 'Настроено {{count}} цепочек',
    };
    expect(formatPlural('ru', 0, ruChains)).toBe('Настроено 0 цепочек');
    expect(formatPlural('ru', 1, ruChains)).toBe('Настроена 1 цепочка');
    expect(formatPlural('ru', 2, ruChains)).toBe('Настроены 2 цепочки');
    expect(formatPlural('ru', 4, ruChains)).toBe('Настроены 4 цепочки');
    expect(formatPlural('ru', 5, ruChains)).toBe('Настроено 5 цепочек');
    expect(formatPlural('ru', 11, ruChains)).toBe('Настроено 11 цепочек');
    expect(formatPlural('ru', 21, ruChains)).toBe('Настроена 21 цепочка');
    expect(formatPlural('ru', 22, ruChains)).toBe('Настроены 22 цепочки');
    expect(formatPlural('ru', 25, ruChains)).toBe('Настроено 25 цепочек');
    expect(formatPlural('ru', 101, ruChains)).toBe('Настроена 101 цепочка');
    expect(formatPlural('ru', 104, ruChains)).toBe('Настроены 104 цепочки');
    expect(formatPlural('ru', 111, ruChains)).toBe('Настроено 111 цепочек');

    const enChains = { one: '{{count}} chain', other: '{{count}} chains' };
    expect(formatPlural('en', 0, enChains)).toBe('0 chains');
    expect(formatPlural('en', 1, enChains)).toBe('1 chain');
    expect(formatPlural('en', 2, enChains)).toBe('2 chains');
  });

  it('returns the raw key if a lookup path does not exist at runtime', () => {
    expect(translate('ru', 'nonexistent.key' as I18nKey)).toBe('nonexistent.key');
  });

  it('syncs document.documentElement.lang and localStorage via applyLang', () => {
    applyLang('ru');
    expect(document.documentElement.lang).toBe('ru');
    expect(window.localStorage.getItem(LANG_STORAGE_KEY)).toBe('ru');
  });

  it('switches language interactively with LangSwitcher and persists to storage', async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <I18nProvider>
        <SampleConsumer />
      </I18nProvider>,
    );

    expect(screen.getByTestId('lang')).toHaveTextContent('en');
    expect(screen.getByTestId('title')).toHaveTextContent('Cluster Overview');
    expect(screen.getByTestId('interpolated')).toHaveTextContent('12s ago');
    expect(document.documentElement.lang).toBe('en');

    const ruRadio = screen.getByRole('radio', { name: 'Русский' });
    await user.click(ruRadio);

    expect(screen.getByTestId('lang')).toHaveTextContent('ru');
    expect(screen.getByTestId('title')).toHaveTextContent('Обзор кластера');
    expect(screen.getByTestId('interpolated')).toHaveTextContent('12с назад');
    expect(document.documentElement.lang).toBe('ru');
    expect(window.localStorage.getItem(LANG_STORAGE_KEY)).toBe('ru');

    const enRadio = screen.getByRole('radio', { name: 'English' });
    await user.click(enRadio);
    expect(screen.getByTestId('lang')).toHaveTextContent('en');
    expect(document.documentElement.lang).toBe('en');
  });

  it('supports controlled LangSwitcher mode', async () => {
    const user = userEvent.setup({ delay: null });
    const onChange = vi.fn();
    render(<LangSwitcher lang="en" onChange={onChange} aria-label="Interface language" />);

    const group = screen.getByRole('radiogroup', { name: 'Interface language' });
    expect(group).toBeInTheDocument();

    await user.click(screen.getByRole('radio', { name: 'Русский' }));
    expect(onChange).toHaveBeenCalledWith('ru');
  });

  it('works seamlessly via renderWithProviders helper', () => {
    renderWithProviders(<SampleConsumer />, { lang: 'ru' });
    expect(screen.getByTestId('lang')).toHaveTextContent('ru');
    expect(screen.getByTestId('title')).toHaveTextContent('Обзор кластера');
  });

  it('localizes DataTable, TelemetryChart, status badges, and SSE states in RU via shared hooks', () => {
    function LocalizedPrimitivesProbe() {
      const tableLabels = useDataTableLabels();
      const chartLabels = useTelemetryChartLabels();
      const statusLabel = useStatusLabel();
      const sseLabel = useSseStateLabel();
      return (
        <div>
          <span data-testid="status-up">{statusLabel('up')}</span>
          <span data-testid="sse-live">{sseLabel('live')}</span>
          <DataTable
            rows={[{ id: 1, name: 'edge-01' }]}
            columns={[{ key: 'name', header: 'Узел', renderCell: (r) => r.name }]}
            getRowKey={(r) => r.id}
            labels={tableLabels}
            pagination={{ mode: 'client', page: 0, pageSize: 10, totalItems: 1, onPageChange: vi.fn() }}
          />
          <TelemetryChart
            title="Трафик"
            points={[
              { ts: 1733072400, primary: 10 },
              { ts: 1733073300, primary: 25 },
            ]}
            range="1h"
            primaryLabel="RX"
            labels={chartLabels}
          />
        </div>
      );
    }

    renderWithProviders(<LocalizedPrimitivesProbe />, { lang: 'ru' });
    expect(screen.getByTestId('status-up')).toHaveTextContent('Работает');
    expect(screen.getByTestId('sse-live')).toHaveTextContent('онлайн');
    expect(screen.getByText('Показано 1–1 из 1')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Назад' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Далее' })).toBeInTheDocument();
    fireEvent.keyDown(screen.getByRole('img'), { key: 'End' });
    expect(screen.getByTestId('telemetry-chart-tooltip')).toHaveTextContent(/Пик/);
    expect(screen.getByTestId('telemetry-chart-tooltip')).toHaveTextContent(/к сред\./);
  });

  it('localizes ConfirmDialog, Dialog, Drawer, ToastProvider, and FormField optional defaults in RU without explicit label props', async () => {
    const user = userEvent.setup({ delay: null });

    function OverlayProbe() {
      const { toast } = useToast();
      return (
        <div>
          <FormField id="opt-field" label="Комментарий" optional>
            <TextInput id="opt-field" />
          </FormField>
          <button type="button" onClick={() => toast({ severity: 'info', title: 'Событие сохранено' })}>
            Trigger Toast
          </button>
          <ConfirmDialog
            open={true}
            onOpenChange={vi.fn()}
            variant="conflict-409"
            title="Удалить элемент?"
            description="Проверка локализации."
            blockingItems={[{ label: 'chain-01' }]}
            onConfirm={vi.fn()}
          />
        </div>
      );
    }

    const { unmount } = renderWithProviders(<OverlayProbe />, { lang: 'ru' });
    expect(screen.getByText('Необязательно')).toBeInTheDocument();
    expect(screen.getByText('Активные связанные объекты, блокирующие удаление:')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Закрыть' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Закрыть диалог' })).toBeInTheDocument();
    unmount();

    const confirmView = renderWithProviders(
      <ConfirmDialog
        open={true}
        onOpenChange={vi.fn()}
        variant="destructive"
        title="Подтверждение"
        description="Продолжить?"
        onConfirm={vi.fn()}
      />,
      { lang: 'ru' },
    );
    expect(screen.getByRole('button', { name: 'Отмена' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Подтвердить' })).toBeInTheDocument();
    confirmView.unmount();

    const dialogView = renderWithProviders(
      <Dialog open={true} onOpenChange={vi.fn()} title="Настройка">
        <div>Содержимое</div>
      </Dialog>,
      { lang: 'ru' },
    );
    expect(screen.getByRole('button', { name: 'Закрыть диалог' })).toBeInTheDocument();
    dialogView.unmount();

    const drawerView = renderWithProviders(
      <Drawer open={true} onOpenChange={vi.fn()} title="Инспектор">
        <div>Детали</div>
      </Drawer>,
      { lang: 'ru' },
    );
    expect(screen.getByRole('button', { name: 'Закрыть панель' })).toBeInTheDocument();
    drawerView.unmount();

    function ToastTrigger() {
      const { toast } = useToast();
      return (
        <button type="button" onClick={() => toast({ severity: 'success', title: 'Готово' })}>
          Показать уведомление
        </button>
      );
    }
    renderWithProviders(<ToastTrigger />, { lang: 'ru' });
    await user.click(screen.getByRole('button', { name: 'Показать уведомление' }));
    expect(await screen.findByRole('button', { name: 'Закрыть уведомление' })).toBeInTheDocument();
  });

  it('merges each lazy namespace immediately on resolution under staggered overlapping calls and sibling rejection', async () => {
    vi.resetModules();

    let resolveAudit!: (mod: { auditEn: { title: string } }) => void;
    let rejectIp!: (err: Error) => void;
    const auditPromise = new Promise<{ auditEn: { title: string } }>((resolve) => {
      resolveAudit = resolve;
    });
    const ipPromise = new Promise<{ ipEn: { checks: { statusFailed: string } } }>((_, reject) => {
      rejectIp = reject;
    });

    vi.doMock('../locales/en/audit', () => auditPromise);
    vi.doMock('../locales/en/ip', () => ipPromise);

    try {
      const freshTranslate = await import('../translate');
      const onLoaded = vi.fn();
      const unsubscribe = freshTranslate.subscribeLocaleLoaded(onLoaded);

      // Call 1 requests both `audit` and `ip` (sibling `ip` will later reject).
      let call1Settled = false;
      const call1 = freshTranslate.loadLocaleNamespaces('en', ['audit', 'ip']);
      void call1.then(
        () => {
          call1Settled = true;
        },
        () => {
          call1Settled = true;
        },
      );
      // Call 2 overlaps and only needs `audit` (shares the in-flight promise).
      const call2 = freshTranslate.loadLocaleNamespaces('en', ['audit']);

      // Resolve `audit` while `ip` is still pending -> Call 2 must receive merged `audit` immediately.
      resolveAudit({ auditEn: { title: 'Audit Log' } });
      const dict2 = await call2;
      expect(call1Settled).toBe(false);
      expect(dict2.audit).toEqual({ title: 'Audit Log' });
      expect(freshTranslate.getLoadedLocale('en')?.audit).toEqual({ title: 'Audit Log' });
      expect(onLoaded).toHaveBeenCalled();

      // Rejecting sibling `ip` fails Call 1 without losing already-merged `audit`.
      rejectIp(new Error('simulated chunk load failure'));
      await expect(call1).rejects.toThrow();
      expect(call1Settled).toBe(true);
      expect(freshTranslate.getLoadedLocale('en')?.audit).toEqual({ title: 'Audit Log' });

      unsubscribe();
    } finally {
      vi.doUnmock('../locales/en/audit');
      vi.doUnmock('../locales/en/ip');
      vi.resetModules();
    }
  });
});
