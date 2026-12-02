import { fireEvent, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { IngressProtocolBadge } from '@/modules/gateways';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import {
  Button,
  CloseButton,
  ConfirmDialog,
  CoreHaproxy,
  CoreXray,
  DataTable,
  KPICard,
  SegmentedQuotaBar,
  StatusBadge,
  SubHeaderStrip,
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
  it('renders CoreHaproxy without any L4 text and CoreXray as solid-fill C4 pinwheel', () => {
    render(
      <div>
        <CoreHaproxy data-testid="haproxy-icon" />
        <CoreXray data-testid="xray-icon" />
      </div>,
    );

    const haproxy = screen.getByTestId('haproxy-icon');
    expect(haproxy.textContent).toBe('');
    expect(haproxy.querySelectorAll('text')).toHaveLength(0);

    const xray = screen.getByTestId('xray-icon');
    expect(xray.getAttribute('fill')).toBe('currentColor');
    expect(xray.getAttribute('stroke')).toBe('none');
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
      </div>,
    );

    const primary = screen.getByRole('button', { name: 'Create' });
    const secondary = screen.getByRole('button', { name: 'Sync' });
    const ghost = screen.getByRole('button', { name: 'Cancel' });
    const danger = screen.getByRole('button', { name: 'Delete' });

    expect(primary).toHaveAttribute('data-variant', 'primary');
    expect(primary.className).toContain('waygate-cta-primary');
    expect(secondary.className).toContain('bg-btn-secondary-bg');
    expect(secondary.className).toContain('border-btn-secondary-border');
    expect(ghost.className).toContain('text-btn-ghost-text');
    expect(danger.className).toContain('bg-btn-danger-bg');
    for (const btn of [primary, secondary, ghost, danger]) {
      expect(btn.className).toContain('waygate-touch-target');
    }
  });

  it('renders KPICard with IN CHART badge and non-nested BentoDrillButton', async () => {
    const user = userEvent.setup();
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
    const user = userEvent.setup();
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

  it('renders triple-encoded StatusBadge and IngressProtocolBadge', () => {
    render(
      <div>
        <StatusBadge variant="in_sync" />
        <StatusBadge variant="haproxy" />
        <IngressProtocolBadge protocol="vless" />
      </div>,
    );

    expect(screen.getByText('In Sync')).toBeInTheDocument();
    expect(screen.getByText('HAProxy')).toBeInTheDocument();
    expect(screen.getByText('VLESS')).toBeInTheDocument();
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

    const pathOf = (label: string) =>
      screen.getByText(label).closest('span')?.parentElement?.querySelector('svg path')?.getAttribute('d');

    expect(pathOf('Healthy')).toBe('M5.5 8.2L7.2 10L10.8 6.2');
    expect(pathOf('WarningState')).toBe('M8 2.2L14.2 13.2H1.8Z');
    expect(pathOf('CriticalState')).toBe('M5.8 5.8L10.2 10.2M10.2 5.8L5.8 10.2');
    expect(pathOf('MutedState')).toBe('M6.5 5.8V10.2M9.5 5.8V10.2');
    expect(pathOf('InfoState')).toBe('M8 7.5V11.2');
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

    // Stacks above centered Dialog (z-50) and Select/HoverPopover (z-[60]) via z-[70] on both overlay and content
    const alertDialog = screen.getByRole('alertdialog', { name: 'Delete Gateway gw-egress-01?' });
    expect(alertDialog.className).toContain('z-[70]');
    expect(alertDialog.previousElementSibling?.className).toContain('z-[70]');
  });

  it('resets ConfirmDialog requireAckCheckbox across controlled open transitions', async () => {
    const user = userEvent.setup();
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
    const denseIdleLastTd = screen.getByRole('cell', { name: '198.51.100.20' });
    expect(denseMiddleTd.className).toContain('group-hover:bg-elevated-hover');
    expect(denseSelectedFirstTd.className).toContain('bg-accent-tint');
    expect(denseSelectedFirstTd.className).toContain('group-hover:bg-elevated-hover');
    expect(denseIdleLastTd.className).toContain('bg-surface');
    expect(denseIdleLastTd.className).toContain('group-hover:bg-elevated-hover');
  });

  it('supports keyboard-accessible DataTable rows and custom mobile summary-card slot', async () => {
    const user = userEvent.setup();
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

    // Custom mobile summary card renders
    expect(screen.getByTestId('mobile-summary-card')).toHaveTextContent('edge-eu-01 · xray · selected');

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
  });

  it('deduplicates toasts that share a stable id', async () => {
    const user = userEvent.setup();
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
});
