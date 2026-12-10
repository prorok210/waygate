import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, screen, within } from 'storybook/test';
import { NodeJoinCommandDialog } from './NodeJoinCommandDialog';

const SAMPLE_CA = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';
const SAMPLE_CMD = `waygate-agent join --server tls://tunnel.example.com:9443 --token wgj_example_token_placeholder --ca-sha256 ${SAMPLE_CA} --name edge-eu-01`;

const SAMPLE_GENERATED = {
  id: 42,
  token: 'wgj_example_token_placeholder',
  node_name: 'edge-eu-01',
  server_url: 'tls://tunnel.example.com:9443',
  ca_sha256: SAMPLE_CA,
  join_command: SAMPLE_CMD,
  tunnel_enabled: true,
  expires_at: '2026-12-05T13:00:00Z',
  created_at: '2026-12-05T12:45:00Z',
};

const meta = {
  title: 'Modules/Nodes/NodeJoinCommandDialog',
  component: NodeJoinCommandDialog,
  args: {
    open: true,
    onOpenChange: () => {},
    generated: SAMPLE_GENERATED,
    appliedPresetTags: ['Label: FI Edge', 'VM: hetzner-de (edge-fi-05-vm)', 'DNS: edge-fi-05.example.com'],
    remainingSec: 874,
    isExpired: false,
    copied: false,
    error: null,
    isRevoking: false,
    onCopy: () => {},
    onRevoke: () => {},
  },
} satisfies Meta<typeof NodeJoinCommandDialog>;

export default meta;
type Story = StoryObj<typeof meta>;

export const WithPresets: Story = {
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('reverse-join-command-text')).toHaveTextContent(
      'waygate-agent join',
    );
    await expect(within(dialog).getByTestId('reverse-join-preset-summary')).toHaveTextContent(
      'VM: hetzner-de (edge-fi-05-vm)',
    );
  },
};

export const CopiedState: Story = {
  args: {
    copied: true,
    appliedPresetTags: [],
  },
};

export const ExpiredToken: Story = {
  args: {
    remainingSec: 0,
    isExpired: true,
  },
};

export const RevokeError: Story = {
  args: {
    error: 'Failed to revoke join token: conflict',
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByRole('alert')).toHaveTextContent('Failed to revoke join token');
  },
};

export const MobileViewport: Story = {
  globals: { viewport: { value: 'mobile' } },
};

export const RussianLocale: Story = {
  globals: { locale: 'ru' },
};
