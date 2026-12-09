import { useState } from 'react';
import { expect, fn, within } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { DataTable, StatusBadge, type DataTableColumn } from './index';

interface DemoNodeRow {
  id: number;
  name: string;
  core: 'xray' | 'haproxy';
  ipv4: string;
  status: 'up' | 'degraded';
}

const ROWS: DemoNodeRow[] = [
  { id: 1, name: 'core-de-02', core: 'xray', ipv4: '192.0.2.10', status: 'up' },
  { id: 2, name: 'edge-eu-01', core: 'haproxy', ipv4: '198.51.100.42', status: 'up' },
  { id: 3, name: 'exit-us-03', core: 'xray', ipv4: '203.0.113.77', status: 'degraded' },
];

const COLUMNS: DataTableColumn<DemoNodeRow>[] = [
  {
    key: 'name',
    header: 'Node',
    sortable: true,
    stickyFirst: true,
    renderCell: (row) => <span className="type-mono text-fg">{row.name}</span>,
  },
  {
    key: 'core',
    header: 'Core',
    renderCell: (row) => <StatusBadge variant={row.core} size="sm" />,
  },
  {
    key: 'ipv4',
    header: 'Public IPv4',
    renderCell: (row) => <span className="type-mono-sm text-fg-secondary">{row.ipv4}</span>,
  },
  {
    key: 'status',
    header: 'Status',
    stickyLast: true,
    renderCell: (row) => <StatusBadge variant={row.status} size="sm" />,
  },
];

const meta = preview.meta({
  title: 'UI/DataTable',
  component: DataTable,
  args: {
    columns: COLUMNS as DataTableColumn<unknown>[],
    rows: ROWS,
    getRowKey: (row) => (row as DemoNodeRow).id,
    onRowClick: fn(),
  },
});

export const Dense = meta.story({
  render: (args) => (
    <DataTable
      title="Cluster Nodes"
      columns={COLUMNS}
      rows={ROWS}
      getRowKey={(row) => row.id}
      onRowClick={args.onRowClick}
      sort={{ key: 'name', direction: 'asc' }}
      onSort={fn()}
    />
  ),
  play: async ({ canvas }) => {
    const table = canvas.getByRole('table');
    await expect(within(table).getByText('core-de-02')).toBeVisible();
    await expect(within(table).getByText('edge-eu-01')).toBeVisible();

    const heading = canvas.getByRole('heading', { name: 'Cluster Nodes' });
    const firstHeader = within(table).getByRole('columnheader', { name: 'Node' });
    const firstCell = within(table).getByText('core-de-02');
    const headingLeft = heading.getBoundingClientRect().left;
    const headerBtnLeft = within(firstHeader).getByRole('button').getBoundingClientRect().left;
    const firstCellLeft = firstCell.getBoundingClientRect().left;
    await expect(Math.abs(headingLeft - headerBtnLeft)).toBeLessThanOrEqual(1);
    await expect(Math.abs(headingLeft - firstCellLeft)).toBeLessThanOrEqual(1);

    const lastHeader = within(table).getByRole('columnheader', { name: 'Status' });
    await expect(getComputedStyle(firstHeader).paddingLeft).toBe('20px');
    await expect(getComputedStyle(lastHeader).paddingRight).toBe('20px');
  },
});

function ExpandableDataTableStory() {
  const [expandedKeys, setExpandedKeys] = useState<Set<string | number>>(() => new Set([1]));
  const toggleKey = (key: string | number) => {
    setExpandedKeys((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  return (
    <DataTable
      variant="pill-list"
      columns={COLUMNS}
      rows={ROWS}
      getRowKey={(row) => row.id}
      onRowClick={(row) => toggleKey(row.id)}
      expandable={{
        expandedKeys,
        onToggle: toggleKey,
        renderExpanded: (row) => (
          <div className="type-meta text-fg-secondary">
            Expanded node details for {row.name} ({row.ipv4})
          </div>
        ),
      }}
    />
  );
}

export const Expandable = meta.story({
  render: () => <ExpandableDataTableStory />,
  play: async ({ canvas, userEvent }) => {
    const table = canvas.getByRole('table');
    await expect(within(table).getByRole('columnheader', { name: 'Expand row' })).toBeInTheDocument();
    await expect(within(table).getByText('Expanded node details for core-de-02 (192.0.2.10)')).toBeVisible();
    const edgeRow = within(table).getByText('edge-eu-01').closest('tr')!;
    await userEvent.click(within(edgeRow).getByRole('button', { name: 'Expand details' }));
    await expect(
      within(table).getByText('Expanded node details for edge-eu-01 (198.51.100.42)'),
    ).toBeVisible();
  },
});
