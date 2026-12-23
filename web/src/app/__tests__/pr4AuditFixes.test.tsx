import { describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ConfirmDialog } from '@/common/ui';
import { AuthProvider } from '@/modules/auth';
import { alertsApi, WebhookStatusPanel } from '@/modules/alerts';
import { chainsApi } from '@/modules/chains';
import { gatewaysApi } from '@/modules/gateways';
import { SSEProvider } from '@/modules/live';
import { nodesApi } from '@/modules/nodes';
import { NAV_ITEMS, TopPillNavBar } from '@/modules/shell';
import { CommandPalette } from '@/modules/shell/ui/CommandPalette';
import { SubscriptionDeliveryDrawer, subscriptionsApi } from '@/modules/subscriptions';
import { usersApi } from '@/modules/users';
import { AlertsPage } from '@/pages/AlertsPage';
import { ChainsPage } from '@/pages/ChainsPage';
import { GatewaysPage } from '@/pages/GatewaysPage';
import { NodesPage } from '@/pages/NodesPage';
import { SignInPage } from '@/pages/SignInPage';
import { UsersPage } from '@/pages/UsersPage';
import { renderWithProviders } from '@/test/testUtils';

const VIEWER_ADMIN = {
  id: 9,
  username: 'audit-viewer',
  role: 'viewer' as const,
  totp_enabled: false,
};

describe('PR-4 audit regressions', () => {
  it('fails closed for owner-only nav items and TopPillNavBar when role or admin is missing', () => {
    expect(NAV_ITEMS.find((item) => item.id === 'admins')).toBeUndefined();
    expect(NAV_ITEMS.find((item) => item.id === 'account')).toBeUndefined();

    for (const role of [null, undefined, 'viewer', 'operator'] as const) {
      const view = renderWithProviders(
        <CommandPalette open onOpenChange={vi.fn()} adminRole={role} entities={[]} />,
      );
      expect(screen.queryByRole('option', { name: /Admin Accounts/i })).not.toBeInTheDocument();
      if (role === 'operator') {
        expect(screen.getByRole('option', { name: /Add Node/i })).toBeInTheDocument();
      } else {
        expect(screen.queryByRole('option', { name: /Add Node/i })).not.toBeInTheDocument();
      }
      view.unmount();
    }
    const ownerView = renderWithProviders(
      <CommandPalette open onOpenChange={vi.fn()} adminRole="owner" entities={[]} />,
    );
    expect(screen.getByRole('option', { name: /Admin Accounts/i })).toBeInTheDocument();
    ownerView.unmount();

    renderWithProviders(
      <TopPillNavBar
        admin={null}
        sseState="live"
        onReconnectSSE={vi.fn()}
        activeAlertsCount={0}
        notificationsOpen={false}
        onToggleNotifications={vi.fn()}
        bellButtonRef={{ current: null }}
        onOpenCommandPalette={vi.fn()}
        onOpenMobileDrawer={vi.fn()}
        mobileDrawerOpen={false}
        onSignOut={vi.fn()}
      />,
    );
    expect(screen.queryByRole('link', { name: /Admins/i })).not.toBeInTheDocument();
  });

  it('locks ConfirmDialog recovery-codes dismissal until acknowledgement checkbox is checked', async () => {
    const user = userEvent.setup({ delay: null });
    const onOpenChange = vi.fn();
    const onConfirm = vi.fn();

    renderWithProviders(
      <ConfirmDialog
        open
        onOpenChange={onOpenChange}
        variant="recovery-codes"
        title="Save recovery codes"
        description="Store these one-time codes offline."
        confirmLabel="Done"
        requireAckCheckbox="I saved these codes safely"
        onConfirm={onConfirm}
      />,
    );

    expect(screen.queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Close dialog' })).not.toBeInTheDocument();
    const doneBtn = screen.getByRole('button', { name: 'Done' });
    expect(doneBtn).toBeDisabled();

    await user.keyboard('{Escape}');
    expect(onOpenChange).not.toHaveBeenCalledWith(false);

    await user.click(screen.getByRole('checkbox', { name: 'I saved these codes safely' }));
    expect(doneBtn).toBeEnabled();
    await user.click(doneBtn);
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it('renders valid curl auth header flags and copy controls in WebhookStatusPanel', () => {
    renderWithProviders(
      <WebhookStatusPanel
        loading={false}
        error={null}
        onRetry={vi.fn()}
        status={{
          enabled: true,
          endpoint_path: '/api/v1/alerts/webhook/security',
          auth_header: 'Authorization: Bearer <token> or X-Waygate-Webhook-Token',
          rate_limit_per_min: 30,
          max_body_bytes: 16384,
        }}
      />,
    );

    expect(screen.getByRole('button', { name: 'Copy Endpoint Path' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Copy Auth Header' })).toBeInTheDocument();
    const code = screen.getByText(/curl -X POST/);
    expect(code.textContent).toContain('-H "Authorization: Bearer <WEBHOOK_SECRET>"');
    expect(code.textContent).toContain(
      '# Alternative header: -H "X-Waygate-Webhook-Token: <WEBHOOK_SECRET>"',
    );
    expect(code.textContent).not.toContain('Bearer <token> or');
  });

  it('re-translates already-rendered SignInPage validation errors when switching EN to RU', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(
      <AuthProvider skipInitialBoot>
        <SignInPage />
      </AuthProvider>,
      { lang: 'en', initialEntries: ['/login'] },
    );

    await user.click(screen.getByRole('button', { name: 'Sign In' }));
    expect(await screen.findByText('Enter a username (2–64 characters).')).toBeInTheDocument();

    await user.click(screen.getByRole('radio', { name: 'Русский' }));
    expect(await screen.findByText('Введите имя пользователя (2–64 символа).')).toBeInTheDocument();
  });

  it('filters expired mutes from AlertMutesTab and hides mutating CTAs for viewer role across pages', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(alertsApi, 'listEvents').mockResolvedValue({ items: [] });
    vi.spyOn(alertsApi, 'listRules').mockResolvedValue({ items: [] });
    vi.spyOn(alertsApi, 'listMutes').mockResolvedValue({
      items: [
        {
          id: 1,
          rule_id: 2,
          rule_name: 'Expired Rule Mute',
          node_id: 1,
          node_name: 'edge-eu-01',
          mode: 'duration',
          muted_until: '2020-01-01T00:00:00Z',
          reason: 'Old window',
          created_by: 'admin-ops',
          created_at: '2019-12-31T23:00:00Z',
        },
      ],
    });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(gatewaysApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(usersApi, 'list').mockResolvedValue({ items: [], total: 0 });

    const { unmount } = renderWithProviders(
      <AuthProvider skipInitialBoot initialAdmin={VIEWER_ADMIN}>
        <SSEProvider>
          <AlertsPage />
        </SSEProvider>
      </AuthProvider>,
      { initialEntries: ['/alerts?tab=mutes'] },
    );

    const activeMutesLabels = await screen.findAllByText('Active Mutes');
    const activeMutesTile = activeMutesLabels[0]!.closest('div');
    expect(activeMutesTile).toHaveTextContent('0');
    expect(screen.queryByText('Expired Rule Mute')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'New Rule' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'New Mute' })).not.toBeInTheDocument();
    unmount();

    const nodesView = renderWithProviders(
      <AuthProvider skipInitialBoot initialAdmin={VIEWER_ADMIN}>
        <NodesPage />
      </AuthProvider>,
      { initialEntries: ['/nodes?action=new'] },
    );
    await screen.findByRole('heading', { name: 'Nodes' });
    expect(screen.queryByRole('button', { name: 'Add Node' })).not.toBeInTheDocument();
    nodesView.unmount();

    const gwView = renderWithProviders(
      <AuthProvider skipInitialBoot initialAdmin={VIEWER_ADMIN}>
        <GatewaysPage />
      </AuthProvider>,
    );
    await screen.findByRole('heading', { name: 'External Gateways' });
    expect(screen.queryByRole('button', { name: 'Add Gateway' })).not.toBeInTheDocument();
    gwView.unmount();

    const chainsView = renderWithProviders(
      <AuthProvider skipInitialBoot initialAdmin={VIEWER_ADMIN}>
        <ChainsPage />
      </AuthProvider>,
    );
    await screen.findByRole('heading', { name: 'Chains' });
    expect(screen.queryByRole('button', { name: 'Create Chain' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Probe All' })).not.toBeInTheDocument();
    chainsView.unmount();

    const usersView = renderWithProviders(
      <AuthProvider skipInitialBoot initialAdmin={VIEWER_ADMIN}>
        <UsersPage />
      </AuthProvider>,
    );
    await screen.findByRole('heading', { name: 'Users & Subscriptions' });
    expect(screen.queryByRole('button', { name: 'New User' })).not.toBeInTheDocument();
    await user.keyboard('{Escape}');
    usersView.unmount();
  });

  it('shows distinct toast messages when rotating subscription token with vs without credentials', async () => {
    const user = userEvent.setup({ delay: null });
    const sampleSub = {
      id: 42,
      user_id: 7,
      username: 'alice.ops',
      user_display_name: 'Alice',
      user_status: 'active' as const,
      name: 'laptop-main',
      xray_email: 'alice.ops-42',
      sub_token: 'tok_example_42',
      sub_url: 'https://sub.example.com/sub/tok_example_42',
      status: 'active' as const,
      traffic_used_bytes: 1024,
      traffic_limit_bytes: 10 * 1024 ** 3,
      traffic_reset_strategy: 'month' as const,
      last_reset_at: '2026-12-01T00:00:00Z',
      expire_at: null,
      vless_uuid: '11111111-2222-4333-8444-555555555555',
      note: '',
      chain_ids: [],
      chains: [],
      online_ips: [],
      connected_ip: '',
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    };
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(sampleSub);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue({
      sub_url: sampleSub.sub_url,
      formats: {
        vless: `${sampleSub.sub_url}?format=vless`,
        singbox: `${sampleSub.sub_url}?format=singbox`,
        clash: `${sampleSub.sub_url}?format=clash`,
        json: `${sampleSub.sub_url}?format=xray-json`,
        html: `${sampleSub.sub_url}?format=html`,
      },
      qr_svg: '',
      mirrors: [],
    });
    const rotateSpy = vi.spyOn(subscriptionsApi, 'rotateToken').mockResolvedValue(sampleSub);

    renderWithProviders(
      <SubscriptionDeliveryDrawer
        open
        onOpenChange={vi.fn()}
        subscriptionId={42}
        initialSubscription={sampleSub}
      />,
    );

    // First rotation defaults to full credential rotation (true)
    await user.click(await screen.findByRole('button', { name: 'Rotate Token' }));
    let dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Revoke & Reissue' }));
    await waitFor(() => {
      expect(rotateSpy).toHaveBeenLastCalledWith(42, { rotate_credentials: true });
    });
    expect(
      await screen.findByText(
        'Issued a new subscription URL for laptop-main and revoked/reissued active VPN credentials.',
      ),
    ).toBeInTheDocument();

    // Second rotation selects link-only mode (false)
    await user.click(screen.getByRole('button', { name: 'Rotate Token' }));
    dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('radio', { name: /Rotate subscription link only/i }));
    await user.click(within(dialog).getByRole('button', { name: 'Rotate Link Only' }));
    await waitFor(() => {
      expect(rotateSpy).toHaveBeenLastCalledWith(42, { rotate_credentials: false });
    });
    expect(
      await screen.findByText(
        'Issued a new subscription URL for laptop-main. VPN credentials were preserved.',
      ),
    ).toBeInTheDocument();
  });
});
