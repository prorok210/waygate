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
  },
});
