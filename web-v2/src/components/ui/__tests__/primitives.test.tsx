import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import { CoreHaproxy, CoreXray } from '../../icons';
import {
  CloseButton,
  ConfirmDialog,
  DataTable,
  IngressProtocolBadge,
  KPICard,
  SegmentedQuotaBar,
  StatusBadge,
} from '..';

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
    const svg = btn.querySelector('svg');
    expect(svg?.getAttribute('width')).toBe('16');
    expect(svg?.getAttribute('height')).toBe('16');
  });

  it('renders KPICard with IN CHART badge and non-nested BentoDrillButton', async () => {
    const user = userEvent.setup();
    const onSelectChart = vi.fn();

    render(
      <MemoryRouter>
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
      </MemoryRouter>,
    );

    expect(screen.getByText('IN CHART')).toBeInTheDocument();
    const selectBtn = screen.getByRole('button', { pressed: true });
    const drillLink = screen.getByRole('link', { name: 'Open Nodes inventory' });

    expect(selectBtn.contains(drillLink)).toBe(false);
    await user.click(selectBtn);
    expect(onSelectChart).toHaveBeenCalledTimes(1);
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

  it('does not auto-focus the destructive CTA in ConfirmDialog', () => {
    render(
      <MemoryRouter>
        <ConfirmDialog
          open
          onOpenChange={vi.fn()}
          variant="destructive"
          title="Delete Gateway gw-egress-01?"
          description="This permanently removes gateway gw-egress-01 (203.0.113.77)."
          confirmLabel="Delete Gateway"
          cancelLabel="Cancel"
        />
      </MemoryRouter>,
    );

    const deleteBtn = screen.getByRole('button', { name: 'Delete Gateway' });
    const cancelBtn = screen.getByRole('button', { name: 'Cancel' });
    expect(document.activeElement).not.toBe(deleteBtn);
    expect(document.activeElement).toBe(cancelBtn);
  });

  it('resets ConfirmDialog requireAckCheckbox across controlled open transitions', async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <MemoryRouter>
        <ConfirmDialog
          open
          onOpenChange={vi.fn()}
          variant="destructive"
          title="Delete Node edge-eu-01?"
          description="This permanently removes edge-eu-01 (192.0.2.10)."
          confirmLabel="Delete Node"
          requireAckCheckbox="I understand this action is permanent"
        />
      </MemoryRouter>,
    );

    const ackCheckbox = screen.getByRole('checkbox', { name: 'I understand this action is permanent' });
    const deleteBtn = screen.getByRole('button', { name: 'Delete Node' });
    expect(ackCheckbox).not.toBeChecked();
    expect(deleteBtn).toBeDisabled();

    await user.click(ackCheckbox);
    expect(ackCheckbox).toBeChecked();
    expect(deleteBtn).toBeEnabled();

    rerender(
      <MemoryRouter>
        <ConfirmDialog
          open={false}
          onOpenChange={vi.fn()}
          variant="destructive"
          title="Delete Node edge-eu-01?"
          description="This permanently removes edge-eu-01 (192.0.2.10)."
          confirmLabel="Delete Node"
          requireAckCheckbox="I understand this action is permanent"
        />
      </MemoryRouter>,
    );

    rerender(
      <MemoryRouter>
        <ConfirmDialog
          open
          onOpenChange={vi.fn()}
          variant="destructive"
          title="Delete Node edge-eu-01?"
          description="This permanently removes edge-eu-01 (192.0.2.10)."
          confirmLabel="Delete Node"
          requireAckCheckbox="I understand this action is permanent"
        />
      </MemoryRouter>,
    );

    const reopenedCheckbox = screen.getByRole('checkbox', { name: 'I understand this action is permanent' });
    const reopenedDeleteBtn = screen.getByRole('button', { name: 'Delete Node' });
    expect(reopenedCheckbox).not.toBeChecked();
    expect(reopenedDeleteBtn).toBeDisabled();
  });

  it('applies rounded-l-[12px] to expandable pill-list chevron cell and bg-[#111118] to dense sticky cells', () => {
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
    expect(expandTd?.className).toContain('rounded-l-[12px]');
    const firstDataTd = screen.getByRole('cell', { name: 'edge-eu-01' });
    expect(firstDataTd.className).not.toContain('rounded-l-[12px]');
    expect(firstDataTd.className).toContain('bg-[#171721]');

    rerender(<DataTable variant="dense" rows={rows} columns={columns} getRowKey={(r) => r.id} />);

    const denseFirstTd = screen.getByRole('cell', { name: 'edge-eu-01' });
    const denseLastTd = screen.getByRole('cell', { name: '192.0.2.10' });
    expect(denseFirstTd.className).toContain('bg-[#111118]');
    expect(denseLastTd.className).toContain('bg-[#111118]');
  });
});
