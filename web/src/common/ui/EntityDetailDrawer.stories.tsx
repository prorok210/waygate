import { expect, fn, screen, waitFor } from 'storybook/test';
import preview from '../../../.storybook/preview';
import {
  Button,
  DetailEntityLinkList,
  DetailList,
  DetailMetricGrid,
  DetailRow,
  DetailSection,
  DetailTimestampTile,
  EditIcon,
  EntityDetailDrawer,
  InsetMiniTile,
  NavChains,
  Probe,
  RowActionButton,
  RowActionsGroup,
  StatusBadge,
  Trash,
} from './index';

const meta = preview.meta({
  title: 'UI/EntityDetailDrawer',
  component: EntityDetailDrawer,
  args: {
    open: true,
    onOpenChange: fn(),
    title: 'gw-egress-01',
    testId: 'story-entity-detail',
    onEdit: fn(),
    children: null,
  },
});

export const Default = meta.story({
  render: (args) => (
    <EntityDetailDrawer
      {...args}
      badges={<StatusBadge variant="up" label="Healthy" size="sm" />}
      leadingActions={
        <Button variant="secondary" size="md" leftIcon={<Probe size={14} />}>
          Probe
        </Button>
      }
    >
      <DetailMetricGrid>
        <InsetMiniTile label="Probe Latency" value="28 ms" tone="ok" />
        <DetailTimestampTile label="Last Probed" iso="2026-12-02T14:55:00Z" />
      </DetailMetricGrid>
      <DetailSection title="Connection">
        <DetailList>
          <DetailRow label="Endpoint" value="203.0.113.55:443" copyable />
          <DetailRow label="SNI" value="egress.example.com" copyable />
        </DetailList>
      </DetailSection>
      <DetailSection title="Referenced by Chains" count={1}>
        <DetailEntityLinkList
          items={[
            {
              key: 1,
              title: 'eu-xhttp-relay',
              subtitle: 'EU XHTTP Relay',
              icon: <NavChains size={14} />,
              badge: <StatusBadge variant="active" label="Enabled" size="sm" />,
              to: '/chains/1',
            },
          ]}
        />
      </DetailSection>
    </EntityDetailDrawer>
  ),
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
});

export const ViewerReadOnly = meta.story({
  args: {
    onEdit: undefined,
  },
  render: (args) => (
    <EntityDetailDrawer {...args} badges={<StatusBadge variant="neutral" label="Read-only" size="sm" />}>
      <DetailSection title="Row Actions Preview">
        <RowActionsGroup>
          <RowActionButton icon={<Probe size={14} />} label="Probe" onClick={fn()} />
          <RowActionButton icon={<EditIcon size={14} />} label="Edit" onClick={fn()} />
          <RowActionButton tone="danger" icon={<Trash size={14} />} label="Delete" onClick={fn()} />
        </RowActionsGroup>
      </DetailSection>
    </EntityDetailDrawer>
  ),
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(dialog.querySelector('button[data-variant="primary"]')).toBeNull();
  },
});

export const LightTheme = meta.story({
  globals: { theme: 'light' },
  render: Default.input.render,
});

export const MobileViewport = meta.story({
  globals: { viewport: { value: 'mobile1' } },
  render: Default.input.render,
});
