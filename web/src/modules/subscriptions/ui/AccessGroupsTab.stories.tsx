import type { Meta, StoryObj } from '@storybook/react-vite';
import { fn } from 'storybook/test';
import { MOCK_ACCESS_GROUPS, MOCK_CHAINS } from '@/app/mocks/fixtures';
import { AccessGroupsTab } from './AccessGroupsTab';

const meta: Meta<typeof AccessGroupsTab> = {
  title: 'Modules/Subscriptions/AccessGroupsTab',
  component: AccessGroupsTab,
  args: {
    groups: MOCK_ACCESS_GROUPS,
    chains: MOCK_CHAINS,
    isLoading: false,
    errorMessage: null,
    canMutate: true,
    formState: { open: false, mode: 'create', group: null },
    deleteTarget: null,
    saving: false,
    deleting: false,
    onRetry: fn(),
    onOpenCreate: fn(),
    onOpenEdit: fn(),
    onCloseForm: fn(),
    onCreate: fn(async () => undefined),
    onUpdate: fn(async () => undefined),
    onRequestDelete: fn(),
    onCancelDelete: fn(),
    onConfirmDelete: fn(async () => undefined),
  },
};

export default meta;
type Story = StoryObj<typeof AccessGroupsTab>;

export const Default: Story = {};
export const Empty: Story = { args: { groups: [] } };
export const ViewerReadOnly: Story = { args: { canMutate: false } };
export const LoadError: Story = { args: { errorMessage: 'Failed to load access groups.' } };
export const MobileViewport: Story = {
  parameters: { viewport: { defaultViewport: 'mobile390' } },
};
