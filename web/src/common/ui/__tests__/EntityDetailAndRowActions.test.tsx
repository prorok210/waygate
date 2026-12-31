import { createRef } from 'react';
import { render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { createUser, renderWithProviders } from '@/test/testUtils';
import {
  DetailCodeBlock,
  DetailEntityLinkList,
  DetailList,
  DetailMetricGrid,
  DetailRow,
  DetailSection,
  DetailTimestampTile,
  EditIcon,
  EntityDetailDrawer,
  RowActionButton,
  RowActionsGroup,
  Trash,
} from '../index';

describe('EntityDetailDrawer & DetailSection primitives', () => {
  it('renders title without duplicate sr-only description when subtitle is omitted and wires Edit/Close', async () => {
    const user = createUser();
    const onOpenChange = vi.fn();
    const onEdit = vi.fn();

    renderWithProviders(
      <EntityDetailDrawer
        open
        onOpenChange={onOpenChange}
        title="gw-egress-01"
        badges={<span>VLESS</span>}
        banner={<div>Probe error banner</div>}
        leadingActions={<button type="button">Probe</button>}
        onEdit={onEdit}
        editLabel="Edit Gateway"
        editTestId="test-edit-btn"
        testId="test-detail-drawer"
      >
        <DetailMetricGrid>
          <DetailTimestampTile label="Last Probed" iso="2026-12-02T14:55:00Z" />
          <DetailTimestampTile label="Never Tile" iso={null} fallback="Never" />
        </DetailMetricGrid>

        <DetailSection title="Connection" count={2}>
          <DetailList>
            <DetailRow label="Endpoint" value="203.0.113.55:443" copyable />
            <DetailRow label="Empty Field" value={null} />
          </DetailList>
        </DetailSection>

        <DetailSection title="Linked Chains">
          <DetailEntityLinkList
            items={[
              {
                key: 1,
                title: 'eu-xhttp-relay',
                subtitle: 'EU XHTTP Relay',
                to: '/chains/1',
              },
            ]}
          />
        </DetailSection>

        <DetailSection title="Payload">
          <DetailCodeBlock code='{"ok":true}' />
        </DetailSection>
      </EntityDetailDrawer>,
      { routes: [{ path: '/chains/$id', element: <div>Chain target</div> }] },
    );

    const dialog = await screen.findByRole('dialog');
    // Unique title match confirms Drawer does not duplicate title in an sr-only description
    expect(within(dialog).getByText('gw-egress-01')).toBeInTheDocument();
    expect(within(dialog).getByText('2026-12-02')).toBeInTheDocument();
    expect(within(dialog).getByText('14:55:00 UTC')).toBeInTheDocument();
    expect(within(dialog).getByText('Never')).toBeInTheDocument();
    expect(within(dialog).getByText('203.0.113.55:443')).toBeInTheDocument();
    expect(within(dialog).getByText('—')).toBeInTheDocument();
    expect(within(dialog).getByText('{"ok":true}')).toBeInTheDocument();

    // DetailEntityLinkList renders clean clickable link without ArrowUpRight icon
    const chainLink = within(dialog).getByRole('link', { name: /eu-xhttp-relay/i });
    expect(chainLink).toHaveAttribute('href', '/chains/1');
    expect(chainLink.querySelector('svg.lucide-arrow-up-right')).toBeNull();

    await user.click(within(dialog).getByTestId('test-edit-btn'));
    expect(onEdit).toHaveBeenCalledTimes(1);

    await user.click(within(dialog).getByRole('button', { name: 'Close' }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it('hides Edit button when onEdit is omitted (read-only / viewer mode)', async () => {
    renderWithProviders(
      <EntityDetailDrawer open onOpenChange={vi.fn()} title="Read-Only Entity">
        <DetailSection title="Items" isEmpty emptyMessage="Nothing assigned yet." />
      </EntityDetailDrawer>,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByRole('button', { name: /Edit/i })).not.toBeInTheDocument();
    expect(within(dialog).getByText('Nothing assigned yet.')).toBeInTheDocument();
  });
});

describe('RowActionsGroup & RowActionButton', () => {
  it('stops click propagation, renders canonical variants/sizes, and forwards ref', async () => {
    const user = createUser();
    const onRowClick = vi.fn();
    const onEdit = vi.fn();
    const onDelete = vi.fn();
    const btnRef = createRef<HTMLButtonElement>();

    render(
      <div data-testid="row" onClick={onRowClick}>
        <RowActionsGroup testId="actions-group">
          <RowActionButton ref={btnRef} icon={<EditIcon size={14} />} label="Edit item" onClick={onEdit} />
          <RowActionButton
            tone="active"
            icon={<EditIcon size={14} />}
            label="Active action"
            onClick={vi.fn()}
          />
          <RowActionButton tone="danger" icon={<Trash size={14} />} label="Delete item" onClick={onDelete} />
        </RowActionsGroup>
      </div>,
    );

    const group = screen.getByTestId('actions-group');
    expect(group).toHaveClass('flex', 'flex-nowrap', 'items-center', 'justify-end');
    expect(group.className).not.toContain('inline-flex');

    const editBtn = screen.getByRole('button', { name: 'Edit item' });
    const activeBtn = screen.getByRole('button', { name: 'Active action' });
    const deleteBtn = screen.getByRole('button', { name: 'Delete item' });

    expect(btnRef.current).toBe(editBtn);
    expect(editBtn).toHaveAttribute('data-variant', 'icon-only');
    expect(activeBtn).toHaveAttribute('data-variant', 'primary');
    expect(deleteBtn).toHaveAttribute('data-variant', 'danger-ghost');
    expect(deleteBtn.querySelector('svg.lucide-trash-2')).not.toBeNull();

    await user.click(editBtn);
    await user.click(deleteBtn);
    expect(onEdit).toHaveBeenCalledTimes(1);
    expect(onDelete).toHaveBeenCalledTimes(1);
    expect(onRowClick).not.toHaveBeenCalled();
  });
});
