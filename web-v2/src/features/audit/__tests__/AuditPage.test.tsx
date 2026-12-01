import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Link, MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { auditApi } from '../../../api/queries';
import type { AuditDTO } from '../../../api/types';
import { ToastProvider } from '../../../components/ui';
import { AuditPage } from '../AuditPage';

function makeAuditEntries(count: number, startId = 1): AuditDTO[] {
  return Array.from({ length: count }, (_, idx) => ({
    id: startId + idx,
    actor: idx % 2 === 0 ? 'ops-admin' : 'sec-admin',
    action: idx % 2 === 0 ? 'ip_rotation.cutover' : 'alert_mute.create',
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
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <MemoryRouter initialEntries={[initialEntry]}>
          <Routes>
            <Route path="/audit" element={<AuditPage />} />
          </Routes>
        </MemoryRouter>
      </ToastProvider>
    </QueryClientProvider>,
  );
}

describe('AuditPage (S14)', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('uses limit+1 pagination (requests 51 for pageSize 50), enables Next on 51 items, and never fabricates total', async () => {
    const user = userEvent.setup();
    const listSpy = vi
      .spyOn(auditApi, 'list')
      .mockResolvedValueOnce({ items: makeAuditEntries(51, 1) })
      .mockResolvedValueOnce({ items: makeAuditEntries(12, 52) });

    renderAuditPage('/audit');

    expect(await screen.findByText(/Showing entries 1–50 \(Page 1\)/)).toBeInTheDocument();
    expect(listSpy).toHaveBeenCalledWith({
      actor: undefined,
      action: undefined,
      target_kind: undefined,
      target_id: undefined,
      limit: 51,
      offset: 0,
    });

    // Does not fabricate any total count like "of 51" or "Total:"
    expect(screen.queryByText(/of \d+/i)).not.toBeInTheDocument();

    const prevBtn = screen.getByRole('button', { name: 'Previous' });
    const nextBtn = screen.getByRole('button', { name: 'Next' });
    expect(prevBtn).toBeDisabled();
    expect(nextBtn).toBeEnabled();

    await user.click(nextBtn);

    await waitFor(() => {
      expect(listSpy).toHaveBeenLastCalledWith({
        actor: undefined,
        action: undefined,
        target_kind: undefined,
        target_id: undefined,
        limit: 51,
        offset: 50,
      });
    });

    expect(await screen.findByText(/Showing entries 51–62 \(Page 2\)/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Previous' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled();
  });

  it('offers only 50/100/250 page sizes (never 500) and resets page to 0 when filters change', async () => {
    const user = userEvent.setup();
    const listSpy = vi.spyOn(auditApi, 'list').mockResolvedValue({ items: makeAuditEntries(51, 1) });

    renderAuditPage('/audit?limit=50&offset=100');
    await screen.findByText(/Showing entries 101–150 \(Page 3\)/);

    const pageSizeSelect = screen.getByLabelText('Page Size') as HTMLSelectElement;
    expect(Array.from(pageSizeSelect.options).map((o) => o.value)).toEqual(['50', '100', '250']);

    await user.type(screen.getByLabelText('Actor'), 'ops-admin');
    await user.type(screen.getByLabelText('Target Kind'), 'alert_mute');
    await user.click(screen.getByRole('button', { name: 'Apply Filters' }));

    await waitFor(() => {
      expect(listSpy).toHaveBeenLastCalledWith({
        actor: 'ops-admin',
        action: undefined,
        target_kind: 'alert_mute',
        target_id: undefined,
        limit: 51,
        offset: 0,
      });
    });
  });

  it('opens 480px SlideOverInspector JSON meta drawer on Inspect click', async () => {
    const user = userEvent.setup();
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
    const user = userEvent.setup();
    const listSpy = vi.spyOn(auditApi, 'list').mockResolvedValue({ items: makeAuditEntries(5, 1) });

    renderAuditPage('/audit?actor=ops-admin&target_kind=node&limit=50&offset=50');
    await screen.findByText(/Showing entries 51–55 \(Page 2\)/);

    await user.click(screen.getByRole('button', { name: 'Clear' }));

    await waitFor(() => {
      expect(listSpy).toHaveBeenLastCalledWith({
        actor: undefined,
        action: undefined,
        target_kind: undefined,
        target_id: undefined,
        limit: 51,
        offset: 0,
      });
    });
  });

  it('resynchronizes pagination when URL ?offset=0 changes externally and avoids double fetch on pageSize change', async () => {
    const user = userEvent.setup();
    const listSpy = vi.spyOn(auditApi, 'list').mockResolvedValue({ items: makeAuditEntries(51, 1) });
    const queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
      },
    });

    render(
      <QueryClientProvider client={queryClient}>
        <ToastProvider>
          <MemoryRouter initialEntries={['/audit?limit=50&offset=100']}>
            <nav>
              <Link to="/audit?offset=0">Audit Root Link</Link>
            </nav>
            <Routes>
              <Route path="/audit" element={<AuditPage />} />
            </Routes>
          </MemoryRouter>
        </ToastProvider>
      </QueryClientProvider>,
    );

    expect(await screen.findByText(/Showing entries 101–150 \(Page 3\)/)).toBeInTheDocument();
    expect(listSpy).toHaveBeenCalledTimes(1);
    expect(listSpy).toHaveBeenLastCalledWith({
      actor: undefined,
      action: undefined,
      target_kind: undefined,
      target_id: undefined,
      limit: 51,
      offset: 100,
    });

    // External navigation to ?offset=0 resets displayed page cleanly while AuditPage stays mounted
    await user.click(screen.getByRole('link', { name: 'Audit Root Link' }));
    expect(await screen.findByText(/Showing entries 1–50 \(Page 1\)/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled();
    expect(listSpy).toHaveBeenCalledTimes(2);
    expect(listSpy).toHaveBeenLastCalledWith({
      actor: undefined,
      action: undefined,
      target_kind: undefined,
      target_id: undefined,
      limit: 51,
      offset: 0,
    });

    // Navigate to page 2 and then change pageSize -> single fetch with limit=101&offset=0 (no intermediate fetch)
    await user.click(screen.getByRole('button', { name: 'Next' }));
    expect(await screen.findByText(/Showing entries 51–100 \(Page 2\)/)).toBeInTheDocument();
    const callsBeforeResize = listSpy.mock.calls.length;

    await user.selectOptions(screen.getByLabelText('Page Size'), '100');
    await waitFor(() => {
      expect(listSpy).toHaveBeenLastCalledWith({
        actor: undefined,
        action: undefined,
        target_kind: undefined,
        target_id: undefined,
        limit: 101,
        offset: 0,
      });
    });
    expect(listSpy).toHaveBeenCalledTimes(callsBeforeResize + 1);
  });
});
