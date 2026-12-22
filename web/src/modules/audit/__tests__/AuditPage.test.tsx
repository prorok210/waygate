import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { auditApi } from '@/modules/audit';
import { AuditPage } from '@/pages/AuditPage';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { getRadixSelectOptions, selectRadixOption } from '@/test/testUtils';

function makeAuditEntries(count: number, startId = 1): Schemas['AuditDTO'][] {
  return Array.from({ length: count }, (_, idx) => ({
    id: startId + idx,
    actor: idx % 2 === 0 ? 'ops-admin' : 'sec-admin',
    action: idx % 2 === 0 ? 'node.update' : 'alert_mute.create',
    target_kind: idx % 2 === 0 ? 'node' : 'alert_mute',
    target_id: String(10 + idx),
    meta: {
      old_ipv4: '203.0.113.77',
      new_ipv4: '203.0.113.105',
      seq: idx + 1,
    },
    created_at: '2026-12-01T00:15:00Z',
  }));
}

function renderAuditPage(initialEntry = '/audit') {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <I18nProvider initialLang="en">
        <ToastProvider>
          <TestMemoryRouter
            initialEntries={[initialEntry]}
            routes={[{ path: '/audit', element: <AuditPage /> }]}
          />
        </ToastProvider>
      </I18nProvider>
    </QueryClientProvider>,
  );
}

describe('AuditPage (S14)', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('uses limit+1 pagination (requests 51 for pageSize 50), enables Next on 51 items, and never fabricates total', async () => {
    const user = userEvent.setup({ delay: null });
    const listSpy = vi
      .spyOn(auditApi, 'list')
      .mockResolvedValueOnce({ items: makeAuditEntries(51, 1) })
      .mockResolvedValueOnce({ items: makeAuditEntries(12, 52) });

    renderAuditPage('/audit');

    expect(await screen.findByText(/Showing entries 1–50 \(Page 1\)/)).toBeInTheDocument();
    expect(listSpy).toHaveBeenCalledWith(
      {
        actor: undefined,
        action: undefined,
        target_kind: undefined,
        target_id: undefined,
        limit: 51,
        offset: 0,
      },
      expect.anything(),
    );

    expect(screen.queryByText(/of \d+/i)).not.toBeInTheDocument();

    const prevBtn = screen.getByRole('button', { name: 'Previous' });
    const nextBtn = screen.getByRole('button', { name: 'Next' });
    expect(prevBtn).toBeDisabled();
    expect(nextBtn).toBeEnabled();

    await user.click(nextBtn);

    await waitFor(() => {
      expect(listSpy).toHaveBeenLastCalledWith(
        {
          actor: undefined,
          action: undefined,
          target_kind: undefined,
          target_id: undefined,
          limit: 51,
          offset: 50,
        },
        expect.anything(),
      );
    });

    expect(await screen.findByText(/Showing entries 51–62 \(Page 2\)/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Previous' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled();
  });

  it('offers only 50/100/250 page sizes (never 500), demotes Apply Filters to Secondary, and resets page to 0 when filters change', async () => {
    const user = userEvent.setup({ delay: null });
    const listSpy = vi.spyOn(auditApi, 'list').mockResolvedValue({ items: makeAuditEntries(51, 1) });

    renderAuditPage('/audit?limit=50&offset=100');
    await screen.findByText(/Showing entries 101–150 \(Page 3\)/);

    const pageSizeOptions = await getRadixSelectOptions(user, screen.getByLabelText('Page Size'));
    expect(pageSizeOptions.map((o) => o.value)).toEqual(['50', '100', '250']);

    const applyBtn = screen.getByRole('button', { name: 'Apply Filters' });
    expect(applyBtn).toHaveAttribute('data-variant', 'secondary');

    await user.type(screen.getByLabelText('Actor'), 'ops-admin');
    await selectRadixOption(user, screen.getByLabelText('Action'), 'node.update');
    await selectRadixOption(user, screen.getByLabelText('Target Kind'), 'alert_mute');
    await user.click(applyBtn);

    await waitFor(() => {
      expect(listSpy).toHaveBeenLastCalledWith(
        {
          actor: 'ops-admin',
          action: 'node.update',
          target_kind: 'alert_mute',
          target_id: undefined,
          limit: 51,
          offset: 0,
        },
        expect.anything(),
      );
    });
  });

  it('opens 480px AuditDetailDrawer JSON meta drawer on Inspect click', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(auditApi, 'list').mockResolvedValue({ items: makeAuditEntries(1, 77) });

    renderAuditPage('/audit');
    await screen.findByText(/Showing entries 1–1 \(Page 1\)/);

    const inspectButtons = screen.getAllByRole('button', { name: 'Inspect' });
    await user.click(inspectButtons[0]!);

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Audit Entry #77')).toBeInTheDocument();
    expect(within(dialog).getByText('Metadata Payload (JSON)')).toBeInTheDocument();
    expect(within(dialog).getByText(/"203\.0\.113\.105"/)).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Copy Meta JSON' })).toBeInTheDocument();
  });

  it('resets applied filters and offset to 0 when Clear is clicked', async () => {
    const user = userEvent.setup({ delay: null });
    const listSpy = vi.spyOn(auditApi, 'list').mockResolvedValue({ items: makeAuditEntries(5, 1) });

    renderAuditPage('/audit?actor=ops-admin&target_kind=node&limit=50&offset=50');
    await screen.findByText(/Showing entries 51–55 \(Page 2\)/);

    await user.click(screen.getByRole('button', { name: 'Clear' }));

    await waitFor(() => {
      expect(listSpy).toHaveBeenLastCalledWith(
        {
          actor: undefined,
          action: undefined,
          target_kind: undefined,
          target_id: undefined,
          limit: 51,
          offset: 0,
        },
        expect.anything(),
      );
    });
  });

  it('resynchronizes pagination when URL ?offset=0 changes externally and avoids double fetch on pageSize change', async () => {
    const user = userEvent.setup({ delay: null });
    const listSpy = vi.spyOn(auditApi, 'list').mockResolvedValue({ items: makeAuditEntries(51, 1) });
    const queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false, gcTime: 0 },
      },
    });

    render(
      <QueryClientProvider client={queryClient}>
        <I18nProvider initialLang="en">
          <ToastProvider>
            <TestMemoryRouter
              initialEntries={['/audit?limit=50&offset=100']}
              routes={[{ path: '/audit', element: <AuditPage /> }]}
            >
              <nav>
                <Link to="/audit" search={{ offset: '0' }}>
                  Audit Root Link
                </Link>
              </nav>
            </TestMemoryRouter>
          </ToastProvider>
        </I18nProvider>
      </QueryClientProvider>,
    );

    expect(await screen.findByText(/Showing entries 101–150 \(Page 3\)/)).toBeInTheDocument();
    expect(listSpy).toHaveBeenCalledTimes(1);
    expect(listSpy).toHaveBeenLastCalledWith(
      {
        actor: undefined,
        action: undefined,
        target_kind: undefined,
        target_id: undefined,
        limit: 51,
        offset: 100,
      },
      expect.anything(),
    );

    await user.click(screen.getByRole('link', { name: 'Audit Root Link' }));
    expect(await screen.findByText(/Showing entries 1–50 \(Page 1\)/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled();
    expect(listSpy).toHaveBeenCalledTimes(2);
    expect(listSpy).toHaveBeenLastCalledWith(
      {
        actor: undefined,
        action: undefined,
        target_kind: undefined,
        target_id: undefined,
        limit: 51,
        offset: 0,
      },
      expect.anything(),
    );

    await user.click(screen.getByRole('button', { name: 'Next' }));
    expect(await screen.findByText(/Showing entries 51–100 \(Page 2\)/)).toBeInTheDocument();
    const callsBeforeResize = listSpy.mock.calls.length;

    await selectRadixOption(user, screen.getByLabelText('Page Size'), '100');
    await waitFor(() => {
      expect(listSpy).toHaveBeenLastCalledWith(
        {
          actor: undefined,
          action: undefined,
          target_kind: undefined,
          target_id: undefined,
          limit: 101,
          offset: 0,
        },
        expect.anything(),
      );
    });
    expect(listSpy).toHaveBeenCalledTimes(callsBeforeResize + 1);
  });

  it('renders compact always-visible AuditFiltersBar with structured Action & Target Kind Selects, zero raw selects, and conditional ghost Clear', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(auditApi, 'list').mockResolvedValue({ items: makeAuditEntries(3, 1) });

    renderAuditPage('/audit');
    await screen.findByText(/Showing entries 1–3 \(Page 1\)/);

    expect(screen.queryByRole('button', { name: /^Filters/i })).not.toBeInTheDocument();
    expect(document.querySelector('select:not([aria-hidden="true"])')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Clear' })).not.toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Action' })).toHaveTextContent('All actions');
    expect(screen.getByRole('combobox', { name: 'Target Kind' })).toHaveTextContent('All target kinds');
    expect(screen.getByRole('combobox', { name: 'Page Size' })).toBeInTheDocument();

    const targetKindOptions = await getRadixSelectOptions(user, screen.getByLabelText('Target Kind'));
    expect(targetKindOptions[0]).toMatchObject({ value: '', text: 'All target kinds' });
    expect(targetKindOptions.map((o) => o.value)).toContain('node');
    expect(targetKindOptions.map((o) => o.value)).toContain('provider');

    await user.type(screen.getByLabelText('Actor'), 'sec-admin');
    await selectRadixOption(user, screen.getByLabelText('Action'), 'node.create');
    const clearBtn = screen.getByRole('button', { name: 'Clear' });
    expect(clearBtn).toHaveAttribute('data-variant', 'ghost');

    await user.click(clearBtn);
    expect(screen.getByLabelText('Actor')).toHaveValue('');
    expect(screen.getByRole('combobox', { name: 'Action' })).toHaveAttribute('data-value', '');
    expect(screen.getByRole('combobox', { name: 'Target Kind' })).toHaveAttribute('data-value', '');
    expect(screen.queryByRole('button', { name: 'Clear' })).not.toBeInTheDocument();
  });

  it('preserves unknown and whitespace-padded deep-linked action and target_kind values inside dropdown controls', async () => {
    vi.spyOn(auditApi, 'list').mockResolvedValue({ items: makeAuditEntries(1, 1) });

    const { unmount } = renderAuditPage('/audit?action=%20custom.legacy%20&target_kind=%20legacy_entity%20');
    await screen.findByText(/Showing entries 1–1 \(Page 1\)/);

    expect(screen.getByRole('combobox', { name: 'Action' })).toHaveAttribute('data-value', 'custom.legacy');
    expect(screen.getByRole('combobox', { name: 'Action' })).toHaveTextContent('custom.legacy');
    expect(screen.getByRole('combobox', { name: 'Target Kind' })).toHaveAttribute(
      'data-value',
      'legacy_entity',
    );
    expect(screen.getByRole('combobox', { name: 'Target Kind' })).toHaveTextContent('legacy_entity');

    unmount();
    renderAuditPage('/audit?action=%20&target_kind=%20');
    await screen.findByText(/Showing entries 1–1 \(Page 1\)/);

    expect(screen.getByRole('combobox', { name: 'Action' })).toHaveAttribute('data-value', '');
    expect(screen.getByRole('combobox', { name: 'Action' })).toHaveTextContent('All actions');
    expect(screen.getByRole('combobox', { name: 'Target Kind' })).toHaveAttribute('data-value', '');
    expect(screen.getByRole('combobox', { name: 'Target Kind' })).toHaveTextContent('All target kinds');
  });
});
