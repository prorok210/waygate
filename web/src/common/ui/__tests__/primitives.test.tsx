import { fireEvent, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { IngressProtocolBadge } from '@/modules/gateways';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { mockMatchMedia } from '@/test/testUtils';
import {
  Button,
  Chevron,
  CloseButton,
  ConfirmDialog,
  CoreHaproxy,
  CoreXray,
  DataTable,
  EmptyState,
  InlineAlertBanner,
  KPICard,
  NavOverview,
  Pill,
  PillLabel,
  SegmentedQuotaBar,
  StatusBadge,
  SubHeaderStrip,
  TabsList,
  TabsRoot,
  TabsTrigger,
  ToastProvider,
  useToast,
} from '..';

function ToastDedupProbe() {
  const { toast } = useToast();
  return (
    <div>
      <button
        type="button"
        onClick={() =>
          toast({
            id: 'sync-warning',
            severity: 'warning',
            title: 'Node Sync Warning',
            description: 'First warning payload',
          })
        }
      >
        Trigger Warning 1
      </button>
      <button
        type="button"
        onClick={() =>
          toast({
            id: 'sync-warning',
            severity: 'warning',
            title: 'Node Sync Warning',
            description: 'Updated warning payload',
          })
        }
      >
        Trigger Warning 2
      </button>
    </div>
  );
}

describe('Icons & UI Primitives', () => {
  it('renders CoreHaproxy without any L4 text and CoreXray as official solid-fill C4 pinwheel', () => {
    render(
      <div>
        <CoreHaproxy data-testid="haproxy-icon" />
        <CoreXray data-testid="xray-icon" />
      </div>,
    );

    const haproxy = screen.getByTestId('haproxy-icon');
    expect(haproxy.textContent).toBe('');
    expect(haproxy.querySelectorAll('text')).toHaveLength(0);
    expect(haproxy.getAttribute('class')).toContain('lucide-git-fork');

    const xray = screen.getByTestId('xray-icon');
    expect(xray.textContent).toBe('');
    expect(xray.querySelectorAll('text')).toHaveLength(0);
    expect(xray.getAttribute('fill')).toBe('currentColor');
    expect(xray.getAttribute('stroke')).toBe('none');
    expect(xray.getAttribute('viewBox')).toBe('0 0 1000 1000');
    expect(xray.querySelectorAll('polygon')).toHaveLength(4);
  });

  it('renders Lucide icons with semantic classes, Chevron directions, and aria-hidden defaults', () => {
    render(
      <div>
        <NavOverview data-testid="nav-overview-icon" />
        <Chevron direction="up" data-testid="chev-up" />
        <Chevron direction="down" data-testid="chev-down" />
        <Chevron direction="left" data-testid="chev-left" />
        <Chevron direction="right" data-testid="chev-right" title="Next page" />
      </div>,
    );

    const navIcon = screen.getByTestId('nav-overview-icon');
    expect(navIcon).toHaveAttribute('width', '20');
    expect(navIcon).toHaveAttribute('height', '20');
    expect(navIcon).toHaveAttribute('aria-hidden', 'true');
    expect(navIcon.getAttribute('class')).toContain('lucide-layout-grid');

    expect(screen.getByTestId('chev-up').getAttribute('class')).toContain('lucide-chevron-up');
    expect(screen.getByTestId('chev-down').getAttribute('class')).toContain('lucide-chevron-down');
    expect(screen.getByTestId('chev-left').getAttribute('class')).toContain('lucide-chevron-left');
    const titled = screen.getByTestId('chev-right');
    expect(titled.getAttribute('class')).toContain('lucide-chevron-right');
    expect(titled).toHaveAttribute('role', 'img');
    expect(titled).toHaveAttribute('aria-label', 'Next page');
    expect(titled).not.toHaveAttribute('aria-hidden');
  });

  it('centers 16x16 CloseIcon inside 32x32 CloseButton', () => {
    render(<CloseButton aria-label="Close modal" />);
    const btn = screen.getByRole('button', { name: 'Close modal' });
    expect(btn.className).toContain('size-8');
    expect(btn.className).toContain('grid');
    expect(btn.className).toContain('place-items-center');
    expect(btn.className).toContain('waygate-touch-target');
    const svg = btn.querySelector('svg');
    expect(svg?.getAttribute('width')).toBe('16');
    expect(svg?.getAttribute('height')).toBe('16');
  });

  it('renders 4-tier Button hierarchy with semantic token classes and touch target helper', () => {
    render(
      <div>
        <Button variant="primary">Create</Button>
        <Button variant="secondary">Sync</Button>
        <Button variant="ghost">Cancel</Button>
        <Button variant="danger">Delete</Button>
        <Button variant="danger-ghost">Remove</Button>
      </div>,
    );

    const primary = screen.getByRole('button', { name: 'Create' });
    const secondary = screen.getByRole('button', { name: 'Sync' });
    const ghost = screen.getByRole('button', { name: 'Cancel' });
    const danger = screen.getByRole('button', { name: 'Delete' });
    const dangerGhost = screen.getByRole('button', { name: 'Remove' });

    expect(primary).toHaveAttribute('data-variant', 'primary');
    expect(primary.className).toContain('waygate-cta-primary');
    expect(secondary.className).toContain('bg-btn-secondary-bg');
    expect(secondary.className).toContain('border-btn-secondary-border');
    expect(ghost.className).toContain('text-btn-ghost-text');
    expect(danger.className).toContain('bg-btn-danger-bg');
    expect(dangerGhost).toHaveAttribute('data-variant', 'danger-ghost');
    expect(dangerGhost.className).toContain('hover:bg-crit-tint');
    for (const btn of [primary, secondary, ghost, danger, dangerGhost]) {
      expect(btn.className).toContain('waygate-touch-target');
    }
  });

  it('renders KPICard with IN CHART badge and non-nested BentoDrillButton', async () => {
    const user = userEvent.setup({ delay: null });
    const onSelectChart = vi.fn();

    render(
      <TestMemoryRouter>
        <KPICard
          title="Cluster Throughput"
          valueInteger="148.2"
          valueSuffix="Mbps"
          inChart
          onSelectChart={onSelectChart}
          drillTo="/nodes"
          drillLabel="Open Nodes inventory"
          breakdownRows={[{ label: '15m avg', value: '141.6 Mbps' }]}
        />
      </TestMemoryRouter>,
    );

    expect(screen.getByText('IN CHART')).toBeInTheDocument();
    const selectBtn = screen.getByRole('button', { pressed: true });
    const drillLink = screen.getByRole('link', { name: 'Open Nodes inventory' });

    expect(selectBtn.contains(drillLink)).toBe(false);
    await user.click(selectBtn);
    expect(onSelectChart).toHaveBeenCalledTimes(1);
  });

  it('renders full-card clickable KPICard via `to` link or `onClick` button without a separate drill arrow button', async () => {
    const user = userEvent.setup({ delay: null });
    const onCardClick = vi.fn();

    render(
      <TestMemoryRouter>
        <KPICard
          title="Active Nodes"
          valueInteger={4}
          valueSuffix="/ 5"
          to="/nodes"
          breakdownRows={[{ label: 'Healthy', value: '4', tone: 'ok' }]}
        />
        <KPICard
          title="Total Traffic"
          valueInteger="1.42"
          valueSuffix="TiB"
          onClick={onCardClick}
          ariaLabel="Inspect traffic quota"
        />
      </TestMemoryRouter>,
    );

    const cardLink = screen.getByRole('link', { name: /Active Nodes/i });
    expect(cardLink).toHaveAttribute('href', '/nodes');
    expect(cardLink.className).toContain('hover:bg-elevated');
    expect(cardLink.className).toContain('focus-visible:outline-focus-ring');
    // Whole card is the single link — no separate nested arrow link/button
    expect(cardLink.querySelectorAll('a, button')).toHaveLength(0);

    const cardBtn = screen.getByRole('button', { name: 'Inspect traffic quota' });
    expect(cardBtn.className).toContain('hover:bg-elevated');
    await user.click(cardBtn);
    expect(onCardClick).toHaveBeenCalledTimes(1);
  });

  it('renders SegmentedQuotaBar ARIA progressbar and Unlimited when limitBytes is 0', () => {
    const { rerender } = render(
      <SegmentedQuotaBar usedBytes={43 * 1024 ** 3} limitBytes={100 * 1024 ** 3} />,
    );

    const bar = screen.getByRole('progressbar');
    expect(bar).toHaveAttribute('aria-valuenow', '43');
    expect(bar).toHaveAttribute('aria-valuetext', expect.stringContaining('43%'));

    rerender(<SegmentedQuotaBar usedBytes={5 * 1024 ** 3} limitBytes={0} />);
    expect(screen.getByRole('progressbar')).toHaveAttribute('aria-valuenow', '0');
    expect(screen.getByText(/Unlimited/)).toBeInTheDocument();
  });

  it('renders triple-encoded StatusBadge and IngressProtocolBadge with leading-none optical label alignment', () => {
    render(
      <div>
        <StatusBadge variant="in_sync" />
        <StatusBadge variant="haproxy" />
        <StatusBadge tone="teal" label="xray" size="sm" />
        <StatusBadge tone="orchid" label="haproxy" size="sm" />
        <StatusBadge tone="violet" label="gateway" size="sm" />
        <IngressProtocolBadge protocol="vless" />
      </div>,
    );

    const inSyncLabel = screen.getByText('In Sync');
    const inSyncPill = inSyncLabel.closest('.waygate-pill');
    expect(inSyncPill?.className).toContain('leading-none');
    expect(inSyncLabel.className).toContain('waygate-pill-label');
    expect(inSyncLabel.className).not.toContain('waygate-pill-label-lower');

    for (const lowerLabel of ['xray', 'haproxy', 'gateway']) {
      const el = screen.getByText(lowerLabel);
      expect(el.closest('.waygate-pill')?.className).toContain('leading-none');
      expect(el.className).toContain('waygate-pill-label-lower');
    }

    const vlessLabel = screen.getByText('VLESS');
    expect(vlessLabel.closest('.waygate-pill')?.className).toContain('leading-none');
    expect(vlessLabel.className).toContain('waygate-pill-label');
    expect(screen.getByText('HAProxy')).toBeInTheDocument();
  });

  it('maps tone-only StatusBadge to matching default tone icons instead of info', () => {
    render(
      <div>
        <StatusBadge tone="ok" label="Healthy" />
        <StatusBadge tone="warn" label="WarningState" />
        <StatusBadge tone="crit" label="CriticalState" />
        <StatusBadge tone="muted" label="MutedState" />
        <StatusBadge tone="info" label="InfoState" />
      </div>,
    );

    const iconClassOf = (label: string) =>
      screen.getByText(label).closest('span')?.parentElement?.querySelector('svg')?.getAttribute('class') ??
      '';

    expect(iconClassOf('Healthy')).toContain('lucide-circle-check');
    expect(iconClassOf('WarningState')).toContain('lucide-triangle-alert');
    expect(iconClassOf('CriticalState')).toContain('lucide-circle-x');
    expect(iconClassOf('MutedState')).toContain('lucide-circle-pause');
    expect(iconClassOf('InfoState')).toContain('lucide-info');
  });

  it('does not auto-focus the destructive CTA in ConfirmDialog', () => {
    render(
      <TestMemoryRouter>
        <ConfirmDialog
          open
          onOpenChange={vi.fn()}
          variant="destructive"
          title="Delete Gateway gw-egress-01?"
          description="This permanently removes gateway gw-egress-01 (203.0.113.77)."
          confirmLabel="Delete Gateway"
          cancelLabel="Cancel"
        />
      </TestMemoryRouter>,
    );

    const deleteBtn = screen.getByRole('button', { name: 'Delete Gateway' });
    const cancelBtn = screen.getByRole('button', { name: 'Cancel' });
    expect(document.activeElement).not.toBe(deleteBtn);
    expect(document.activeElement).toBe(cancelBtn);

    // Stacks above Drawer (z-50) and sits below Select/HoverPopover (z-70) and Toast (z-80) via z-60
    const alertDialog = screen.getByRole('alertdialog', { name: 'Delete Gateway gw-egress-01?' });
    expect(alertDialog.className).toContain('z-60');
    expect(
      alertDialog.parentElement?.querySelector('[data-slot="alert-dialog-backdrop"]')?.className,
    ).toContain('z-60');
  });

  it('resets ConfirmDialog requireAckCheckbox across controlled open transitions', async () => {
    const user = userEvent.setup({ delay: null });
    const { rerender } = render(
      <TestMemoryRouter>
        <ConfirmDialog
          open
          onOpenChange={vi.fn()}
          variant="destructive"
          title="Delete Node edge-eu-01?"
          description="This permanently removes edge-eu-01 (192.0.2.10)."
          confirmLabel="Delete Node"
          requireAckCheckbox="I understand this action is permanent"
        />
      </TestMemoryRouter>,
    );

    const ackCheckbox = screen.getByRole('checkbox', { name: 'I understand this action is permanent' });
    const deleteBtn = screen.getByRole('button', { name: 'Delete Node' });
    expect(ackCheckbox).not.toBeChecked();
    expect(deleteBtn).toBeDisabled();

    await user.click(ackCheckbox);
    expect(ackCheckbox).toBeChecked();
    expect(deleteBtn).toBeEnabled();

    rerender(
      <TestMemoryRouter>
        <ConfirmDialog
          open={false}
          onOpenChange={vi.fn()}
          variant="destructive"
          title="Delete Node edge-eu-01?"
          description="This permanently removes edge-eu-01 (192.0.2.10)."
          confirmLabel="Delete Node"
          requireAckCheckbox="I understand this action is permanent"
        />
      </TestMemoryRouter>,
    );

    rerender(
      <TestMemoryRouter>
        <ConfirmDialog
          open
          onOpenChange={vi.fn()}
          variant="destructive"
          title="Delete Node edge-eu-01?"
          description="This permanently removes edge-eu-01 (192.0.2.10)."
          confirmLabel="Delete Node"
          requireAckCheckbox="I understand this action is permanent"
        />
      </TestMemoryRouter>,
    );

    const reopenedCheckbox = screen.getByRole('checkbox', { name: 'I understand this action is permanent' });
    const reopenedDeleteBtn = screen.getByRole('button', { name: 'Delete Node' });
    expect(reopenedCheckbox).not.toBeChecked();
    expect(reopenedDeleteBtn).toBeDisabled();
  });

  it('applies rounded-l-md to expandable pill-list chevron cell and semantic bg tokens to dense sticky cells', () => {
    const rows = [{ id: 1, name: 'edge-eu-01', ip: '192.0.2.10' }];
    const columns = [
      { key: 'name', header: 'Name', stickyFirst: true, renderCell: (r: (typeof rows)[0]) => r.name },
      { key: 'ip', header: 'IP', stickyLast: true, renderCell: (r: (typeof rows)[0]) => r.ip },
    ];

    const { rerender } = render(
      <DataTable
        variant="pill-list"
        rows={rows}
        columns={columns}
        getRowKey={(r) => r.id}
        expandable={{
          expandedKeys: new Set(),
          onToggle: vi.fn(),
          renderExpanded: () => <div>Details</div>,
        }}
      />,
    );

    expect(screen.getByRole('columnheader', { name: 'Expand row' })).toBeInTheDocument();
    const expandTd = screen.getByRole('button', { name: 'Expand details' }).closest('td');
    expect(expandTd?.className).toContain('rounded-l-md');
    const firstDataTd = screen.getByRole('cell', { name: 'edge-eu-01' });
    expect(firstDataTd.className).not.toContain('rounded-l-md');
    expect(firstDataTd.className).toContain('bg-elevated');

    rerender(<DataTable variant="dense" rows={rows} columns={columns} getRowKey={(r) => r.id} />);

    const denseFirstTd = screen.getByRole('cell', { name: 'edge-eu-01' });
    const denseLastTd = screen.getByRole('cell', { name: '192.0.2.10' });
    expect(denseFirstTd.className).toContain('bg-surface');
    expect(denseLastTd.className).toContain('bg-surface');
  });

  it('propagates group hover and selected bg-accent-tint uniformly to sticky DataTable cells', () => {
    const rows = [
      { id: 1, name: 'edge-eu-01', role: 'Entry', ip: '192.0.2.10' },
      { id: 2, name: 'exit-us-02', role: 'Exit', ip: '198.51.100.20' },
    ];
    const columns = [
      { key: 'name', header: 'Name', stickyFirst: true, renderCell: (r: (typeof rows)[0]) => r.name },
      { key: 'role', header: 'Role', renderCell: (r: (typeof rows)[0]) => r.role },
      { key: 'ip', header: 'IP', stickyLast: true, renderCell: (r: (typeof rows)[0]) => r.ip },
    ];

    const { rerender } = render(
      <DataTable
        variant="pill-list"
        rows={rows}
        columns={columns}
        getRowKey={(r) => r.id}
        selectedRowKey={1}
        onRowClick={vi.fn()}
      />,
    );

    const selectedFirstTd = screen.getByRole('cell', { name: 'edge-eu-01' });
    const selectedMiddleTd = screen.getByRole('cell', { name: 'Entry' });
    const selectedLastTd = screen.getByRole('cell', { name: '192.0.2.10' });
    const selectedTr = selectedFirstTd.closest('tr')!;
    expect(selectedTr.className).toContain('group');
    expect(selectedFirstTd.className).toContain('bg-accent-tint');
    expect(selectedFirstTd.className).toContain('group-hover:bg-elevated-hover');
    expect(selectedFirstTd.className).toContain('transition-[background-color]');
    expect(selectedMiddleTd.className).toContain('bg-accent-tint');
    expect(selectedMiddleTd.className).toContain('group-hover:bg-elevated-hover');
    expect(selectedLastTd.className).toContain('bg-accent-tint');
    expect(selectedLastTd.className).toContain('group-hover:bg-elevated-hover');

    const idleFirstTd = screen.getByRole('cell', { name: 'exit-us-02' });
    const idleMiddleTd = screen.getByRole('cell', { name: 'Exit' });
    expect(idleFirstTd.className).toContain('bg-elevated');
    expect(idleFirstTd.className).toContain('group-hover:bg-elevated-hover');
    expect(idleMiddleTd.className).toContain('bg-elevated');
    expect(idleMiddleTd.className).toContain('group-hover:bg-elevated-hover');

    rerender(
      <DataTable
        variant="dense"
        rows={rows}
        columns={columns}
        getRowKey={(r) => r.id}
        selectedRowKey={1}
        onRowClick={vi.fn()}
      />,
    );

    const denseMiddleTd = screen.getByRole('cell', { name: 'Entry' });
    const denseSelectedFirstTd = screen.getByRole('cell', { name: 'edge-eu-01' });
    const denseIdleMiddleTd = screen.getByRole('cell', { name: 'Exit' });
    const denseIdleLastTd = screen.getByRole('cell', { name: '198.51.100.20' });
    const denseIdleTr = denseIdleLastTd.closest('tr')!;
    expect(denseIdleTr.className).not.toContain('hover:bg-elevated-hover');
    expect(denseMiddleTd.className).toContain('bg-accent-tint');
    expect(denseMiddleTd.className).toContain('group-hover:bg-elevated-hover');
    expect(denseSelectedFirstTd.className).toContain('bg-accent-tint');
    expect(denseSelectedFirstTd.className).toContain('group-hover:bg-elevated-hover');
    expect(denseIdleMiddleTd.className).toContain('bg-surface');
    expect(denseIdleMiddleTd.className).toContain('group-hover:bg-elevated-hover');
    expect(denseIdleLastTd.className).toContain('bg-surface');
    expect(denseIdleLastTd.className).toContain('group-hover:bg-elevated-hover');
  });

  it('supports keyboard-accessible DataTable rows and custom mobile summary-card slot', async () => {
    const user = userEvent.setup({ delay: null });
    const onRowClick = vi.fn();
    const onInlineAction = vi.fn();
    const rows = [{ id: 1, name: 'edge-eu-01', core: 'xray' }];
    const columns = [
      { key: 'name', header: 'Name', renderCell: (r: (typeof rows)[0]) => r.name },
      {
        key: 'actions',
        header: 'Actions',
        renderCell: (r: (typeof rows)[0]) => (
          <button type="button" onClick={() => onInlineAction(r.id)}>
            Inspect
          </button>
        ),
      },
    ];

    const { unmount } = render(
      <DataTable
        rows={rows}
        columns={columns}
        getRowKey={(r) => r.id}
        selectedRowKey={1}
        onRowClick={onRowClick}
        renderMobileCard={(row, { isSelected }) => (
          <div data-testid="mobile-summary-card">
            <span>{row.name}</span> · <span>{row.core}</span> ·{' '}
            <span>{isSelected ? 'selected' : 'idle'}</span>
          </div>
        )}
      />,
    );

    // Keyboard Enter/Space on desktop row fires onRowClick
    const dataRow = screen.getByRole('cell', { name: 'edge-eu-01' }).closest('tr')!;
    expect(dataRow).toHaveAttribute('tabindex', '0');
    expect(dataRow).toHaveAttribute('aria-selected', 'true');
    dataRow.focus();
    fireEvent.keyDown(dataRow, { key: 'Enter' });
    fireEvent.keyDown(dataRow, { key: ' ' });
    expect(onRowClick).toHaveBeenCalledTimes(2);

    // Pressing Enter/clicking an inner button does NOT trigger row click
    const inlineBtn = screen.getByRole('button', { name: 'Inspect' });
    await user.click(inlineBtn);
    expect(onInlineAction).toHaveBeenCalledWith(1);
    expect(onRowClick).toHaveBeenCalledTimes(2);
    unmount();

    // Under mobile media query, DataTable mounts only mobile summary cards
    const restoreMedia = mockMatchMedia(true);
    try {
      render(
        <DataTable
          rows={rows}
          columns={columns}
          getRowKey={(r) => r.id}
          selectedRowKey={1}
          onRowClick={onRowClick}
          renderMobileCard={(row, { isSelected }) => (
            <div data-testid="mobile-summary-card">
              <span>{row.name}</span> · <span>{row.core}</span> ·{' '}
              <span>{isSelected ? 'selected' : 'idle'}</span>
            </div>
          )}
        />,
      );
      expect(screen.queryByRole('table')).not.toBeInTheDocument();
      expect(screen.getByTestId('mobile-summary-card')).toHaveTextContent('edge-eu-01 · xray · selected');
    } finally {
      restoreMedia();
    }
  });

  it('supports client sorting and controlled onSort callbacks with aria-sort', async () => {
    const user = userEvent.setup({ delay: null });
    const rows = [
      { id: 1, name: 'zeta-01', latency: 42 },
      { id: 2, name: 'alpha-02', latency: 12 },
      { id: 3, name: 'mid-03', latency: 27 },
    ];
    const columns = [
      { key: 'name', header: 'Name', sortable: true, renderCell: (r: (typeof rows)[0]) => r.name },
      {
        key: 'latency',
        header: 'Latency',
        sortable: true,
        renderCell: (r: (typeof rows)[0]) => `${r.latency}ms`,
      },
    ];

    const { rerender } = render(<DataTable rows={rows} columns={columns} getRowKey={(r) => r.id} />);

    const nameHeader = screen.getByRole('columnheader', { name: 'Name' });
    expect(nameHeader).toHaveAttribute('aria-sort', 'none');

    await user.click(within(nameHeader).getByRole('button', { name: 'Name' }));
    expect(nameHeader).toHaveAttribute('aria-sort', 'ascending');
    const ascNames = screen
      .getAllByRole('row')
      .slice(1)
      .map((tr) => within(tr).getAllByRole('cell')[0]?.textContent);
    expect(ascNames).toEqual(['alpha-02', 'mid-03', 'zeta-01']);

    await user.click(within(nameHeader).getByRole('button', { name: 'Name' }));
    expect(nameHeader).toHaveAttribute('aria-sort', 'descending');
    const descNames = screen
      .getAllByRole('row')
      .slice(1)
      .map((tr) => within(tr).getAllByRole('cell')[0]?.textContent);
    expect(descNames).toEqual(['zeta-01', 'mid-03', 'alpha-02']);

    // Controlled sort delegates to onSort without reordering caller rows
    const onSort = vi.fn();
    rerender(
      <DataTable
        rows={rows}
        columns={columns}
        getRowKey={(r) => r.id}
        sort={{ key: 'name', direction: 'asc' }}
        onSort={onSort}
      />,
    );
    expect(screen.getByRole('columnheader', { name: 'Name' })).toHaveAttribute('aria-sort', 'ascending');
    await user.click(screen.getByRole('button', { name: 'Name' }));
    expect(onSort).toHaveBeenCalledWith({ key: 'name', direction: 'desc' });
    await user.click(screen.getByRole('button', { name: 'Latency' }));
    expect(onSort).toHaveBeenCalledWith({ key: 'latency', direction: 'asc' });
  });

  it('deduplicates toasts that share a stable id', async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <ToastProvider>
        <ToastDedupProbe />
      </ToastProvider>,
    );

    await user.click(screen.getByRole('button', { name: 'Trigger Warning 1' }));
    expect(screen.getAllByText('Node Sync Warning')).toHaveLength(1);
    expect(screen.getByText('First warning payload')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Trigger Warning 2' }));
    expect(screen.getAllByText('Node Sync Warning')).toHaveLength(1);
    expect(screen.queryByText('First warning payload')).not.toBeInTheDocument();
    expect(screen.getByText('Updated warning payload')).toBeInTheDocument();
  });

  it('renders SubHeaderStrip breadcrumbs only when provided (detail pages) and omits them on top-level pages', () => {
    const { rerender } = render(
      <TestMemoryRouter>
        <SubHeaderStrip title="Cluster Nodes" freshness="2 online" />
      </TestMemoryRouter>,
    );

    expect(screen.getByRole('heading', { name: 'Cluster Nodes' })).toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Breadcrumb' })).not.toBeInTheDocument();

    rerender(
      <TestMemoryRouter>
        <SubHeaderStrip
          breadcrumbs={[{ label: 'Nodes', to: '/nodes' }, { label: 'edge-eu-01' }]}
          title="edge-eu-01"
        />
      </TestMemoryRouter>,
    );

    const crumbNav = screen.getByRole('navigation', { name: 'Breadcrumb' });
    expect(within(crumbNav).getByRole('link', { name: 'Nodes' })).toHaveAttribute('href', '/nodes');
    expect(within(crumbNav).getByText('edge-eu-01')).toBeInTheDocument();
  });

  it('renders InlineAlertBanner with localized title, optional muted code, left border accent, and bullet details', () => {
    const { container } = render(
      <InlineAlertBanner
        severity="error"
        title="Validation Failed"
        code="SECRETS_REDACTED"
        message="2 validation issues detected"
        details={['Missing inbounds array', 'Agent dry-run failed']}
      />,
    );

    const alert = screen.getByRole('alert');
    expect(alert.className).toContain('border-l-[3px]');
    expect(alert.className).toContain('border-l-crit');
    expect(within(alert).getByText('Validation Failed')).toBeInTheDocument();
    expect(within(alert).getByText('SECRETS_REDACTED')).toBeInTheDocument();
    expect(within(alert).getByText('2 validation issues detected')).toBeInTheDocument();
    const listItems = container.querySelectorAll('li');
    expect(listItems).toHaveLength(2);
    expect(listItems[0]).toHaveTextContent('Missing inbounds array');
    expect(listItems[1]).toHaveTextContent('Agent dry-run failed');
  });

  it('wraps numeric children in PillLabel and removes shrink-0 when Pill truncate is enabled', () => {
    const { container } = render(
      <div className="flex w-32 items-center gap-1">
        <Pill size="sm">{7}</Pill>
        <Pill size="sm" truncate>
          very-long-gateway-identifier.example.com
        </Pill>
        <Pill size="sm" icon={<span className="size-1.5" />}>
          <PillLabel translate="no">@channel</PillLabel>
        </Pill>
      </div>,
    );

    const pills = container.querySelectorAll('.waygate-pill');
    expect(pills).toHaveLength(3);
    expect(pills[0]!.className).toContain('shrink-0');
    expect(screen.getByText('7').className).toContain('waygate-pill-label');

    expect(pills[1]!.className).toContain('min-w-0');
    expect(pills[1]!.className).toContain('max-w-full');
    expect(pills[1]!.className).not.toContain('shrink-0');
    const truncatedLabel = screen.getByText('very-long-gateway-identifier.example.com');
    expect(truncatedLabel.className).toContain('truncate');
    expect(truncatedLabel.className).toContain('waygate-pill-label-lower');

    const handleLabel = screen.getByText('@channel');
    expect(handleLabel).toHaveAttribute('translate', 'no');
    expect(handleLabel.className).toContain('waygate-pill-label-lower');
  });

  it('renders EmptyState with h3 heading by default and supports headingLevel="h2"', () => {
    const { rerender } = render(
      <EmptyState title="No items found" description="Try adjusting the active filter." />,
    );
    expect(screen.getByRole('heading', { level: 3, name: 'No items found' })).toBeInTheDocument();

    rerender(
      <EmptyState title="No nodes registered" headingLevel="h2" description="Add a node to start routing." />,
    );
    expect(screen.getByRole('heading', { level: 2, name: 'No nodes registered' })).toBeInTheDocument();
  });

  it('renders TabsTrigger numeric and ReactNode badges inside Pill without [object Object] coercion', () => {
    render(
      <TabsRoot defaultValue="events">
        <TabsList aria-label="Test tabs">
          <TabsTrigger value="events" badge={3}>
            Events
          </TabsTrigger>
          <TabsTrigger value="live" badge={<span data-testid="custom-tab-badge">live</span>}>
            Stream
          </TabsTrigger>
        </TabsList>
      </TabsRoot>,
    );

    const numBadge = screen.getByText('3');
    expect(numBadge.className).toContain('waygate-pill-label');
    expect(numBadge.closest('.waygate-pill')).not.toBeNull();

    const customBadge = screen.getByTestId('custom-tab-badge');
    expect(customBadge).toHaveTextContent('live');
    expect(customBadge.closest('.waygate-pill')).not.toBeNull();
    expect(document.body.textContent).not.toContain('[object Object]');
  });

  it('supports tableLayout="fixed" and tableClassName on DataTable without affecting default auto layout', () => {
    const rows = [
      {
        id: 1,
        name: 'edge-eu-01',
        detail: 'tcp connect failed: dial tcp6 [2001:db8:a:1ffd::1]:443: connect: no route to host',
      },
    ];
    const columns = [
      { key: 'name', header: 'Name', className: 'w-[180px]', renderCell: (r: (typeof rows)[0]) => r.name },
      { key: 'detail', header: 'Detail', renderCell: (r: (typeof rows)[0]) => r.detail },
    ];

    const { rerender } = render(<DataTable rows={rows} columns={columns} getRowKey={(r) => r.id} />);
    const defaultTable = screen.getByRole('table');
    expect(defaultTable.className).not.toContain('table-fixed');

    rerender(
      <DataTable
        rows={rows}
        columns={columns}
        getRowKey={(r) => r.id}
        tableLayout="fixed"
        tableClassName="min-w-[880px]"
      />,
    );
    const fixedTable = screen.getByRole('table');
    expect(fixedTable.className).toContain('table-fixed');
    expect(fixedTable.className).toContain('min-w-[880px]');
    expect(screen.getByRole('columnheader', { name: 'Name' }).className).toContain('w-[180px]');
    expect(screen.getByRole('cell', { name: 'edge-eu-01' }).className).toContain('w-[180px]');
  });

  it('gives DataTable search full mobile width even with a title, hints sortable headers, and renders neutral dot on StatusBadge variant="neutral"', () => {
    const rows = [{ id: 1, name: 'cf-primary' }];
    const columns = [
      { key: 'name', header: 'Name', sortable: true, renderCell: (r: (typeof rows)[0]) => r.name },
    ];
    const { container } = render(
      <>
        <DataTable
          title="DNS Providers"
          toolbar={<input type="search" aria-label="Search providers" />}
          rows={rows}
          columns={columns}
          getRowKey={(r) => r.id}
        />
        <StatusBadge tone="muted" variant="neutral" label="Not checked" />
      </>,
    );

    const searchInput = screen.getByRole('searchbox', { name: 'Search providers' });
    const searchWrapper = searchInput.parentElement;
    expect(searchWrapper?.className).toContain('w-full');
    expect(searchWrapper?.className).toContain('sm:w-auto');
    expect(searchWrapper?.className).toContain('sm:justify-end');

    const sortBtn = screen.getByRole('button', { name: 'Name' });
    expect(sortBtn.querySelector('svg.lucide-arrow-up-down')).not.toBeNull();

    const neutralBadge = screen.getByText('Not checked').closest('.waygate-pill');
    expect(neutralBadge?.querySelector('svg.lucide-circle-pause')).toBeNull();
    expect(neutralBadge?.querySelector('svg circle')).not.toBeNull();
    expect(container).toBeTruthy();
  });

  it('guards out-of-range client pagination footer instead of rendering an inverted range', () => {
    const columns = [
      { key: 'name', header: 'Name', renderCell: (r: { id: number; name: string }) => r.name },
    ];
    const onPageChange = vi.fn();

    const { rerender } = render(
      <DataTable
        rows={[]}
        columns={columns}
        getRowKey={(r) => r.id}
        pagination={{ mode: 'client', page: 2, pageSize: 25, totalItems: 20, onPageChange }}
      />,
    );

    expect(screen.getByText('Showing 0–0 of 20')).toBeInTheDocument();
    expect(screen.queryByText(/51–20/)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Previous' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled();

    rerender(
      <DataTable
        rows={[{ id: 1, name: 'edge-eu-01' }]}
        columns={columns}
        getRowKey={(r) => r.id}
        pagination={{ mode: 'client', page: 0, pageSize: 10, totalItems: 20, onPageChange }}
      />,
    );
    expect(screen.getByText('Showing 1–10 of 20')).toBeInTheDocument();

    rerender(
      <DataTable
        rows={[]}
        columns={columns}
        getRowKey={(r) => r.id}
        pagination={{ mode: 'client', page: 0, pageSize: 25, totalItems: 0, onPageChange }}
      />,
    );
    expect(screen.getByText('Showing 0–0 of 0')).toBeInTheDocument();
  });
});
