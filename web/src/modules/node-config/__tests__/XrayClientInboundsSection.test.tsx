import { useState } from 'react';
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS, MOCK_NODES } from '@/app/mocks/fixtures';
import { resolveXrayFormValues } from '../model/nodeCoreModel';
import { renderWithProviders, selectRadixOption } from '@/test/testUtils';
import { SingboxTransitIdentitySection } from '../ui/NodeConfigWorkbench/SingboxTransitIdentitySection';
import { XrayClientInboundsSection } from '../ui/NodeConfigWorkbench/XrayClientInboundsSection';
import { XrayTransitIdentitySection } from '../ui/NodeConfigWorkbench/XrayTransitIdentitySection';

function StatefulHarness({
  initialConfig,
  savedConfig,
  node = MOCK_NODES[0]!,
  chains = MOCK_CHAINS,
}: {
  initialConfig: Record<string, unknown>;
  savedConfig?: Record<string, unknown>;
  node?: Schemas['NodeDTO'];
  chains?: Schemas['ChainDTO'][];
}) {
  const [cfg, setCfg] = useState<Record<string, unknown>>(initialConfig);
  return (
    <XrayClientInboundsSection
      node={node}
      nodes={MOCK_NODES}
      chains={chains}
      coreConfig={cfg}
      savedCoreConfig={savedConfig}
      onChangeConfig={setCfg}
    />
  );
}

describe('XrayClientInboundsSection', () => {
  it('allows deleting unbound Primary inbound, shows exit-only banner + restore CTA, and edits Primary via drawer', async () => {
    const user = userEvent.setup({ delay: null });
    const initial = { client_transport: 'xhttp', direct_port: 8443, transit_port: 8444, exit_sni_mux: true };
    renderWithProviders(<StatefulHarness initialConfig={initial} savedConfig={initial} chains={[]} />);

    const primaryRow = screen.getByTestId('xray-inbound-row-primary');
    expect(within(primaryRow).getByText('default')).toBeInTheDocument();
    expect(within(primaryRow).getByText('Primary')).toBeInTheDocument();
    expect(within(primaryRow).getByText(':8443')).toBeInTheDocument();

    await user.click(screen.getByTestId('xray-inbound-edit-primary'));
    const drawer = await screen.findByTestId('xray-inbound-drawer-form');
    await selectRadixOption(user, within(drawer).getByLabelText(/Client Transport/i), 'vision');
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));

    expect(within(screen.getByTestId('xray-inbound-row-primary')).getByText('vision')).toBeInTheDocument();
    expect(within(screen.getByTestId('xray-inbound-row-primary')).getByText('Draft')).toBeInTheDocument();
    expect(screen.getByText(/staged in your local draft/i)).toBeInTheDocument();

    // Unbound primary can be deleted cleanly, leaving 0 client inbounds + Restore CTA
    const delPrimaryBtn = screen.getByTestId('xray-inbound-delete-primary');
    expect(delPrimaryBtn).not.toHaveAttribute('aria-disabled', 'true');
    await user.click(delPrimaryBtn);

    expect(screen.queryByTestId('xray-inbound-row-primary')).not.toBeInTheDocument();
    expect(screen.getByText(/No client inbounds are configured/i)).toBeInTheDocument();
    const restoreBtn = screen.getByTestId('xray-restore-primary-btn');
    await user.click(restoreBtn);
    expect(screen.getByTestId('xray-inbound-row-primary')).toBeInTheDocument();
  });

  it('blocks deleting Primary inbound when referenced by a chain', async () => {
    const user = userEvent.setup({ delay: null });
    const initial = { client_transport: 'xhttp', direct_port: 8443, transit_port: 8444 };
    const boundPrimaryChain = MOCK_CHAINS.find(
      (c) => !c.client_inbound_tag && c.hops.some((h) => h.node_id === MOCK_NODES[0]!.id),
    )!;
    renderWithProviders(
      <StatefulHarness initialConfig={initial} savedConfig={initial} chains={[boundPrimaryChain]} />,
    );

    const delPrimaryBtn = screen.getByTestId('xray-inbound-delete-primary');
    expect(delPrimaryBtn).toHaveAttribute('aria-disabled', 'true');
    expect(delPrimaryBtn).toHaveAttribute('title', expect.stringContaining(boundPrimaryChain.name));
    await user.click(delPrimaryBtn);
    const reasonPopover = await screen.findByTestId('xray-inbound-delete-primary-reason');
    expect(within(reasonPopover).getByText(/Inbound is in use/i)).toBeInTheDocument();
    expect(within(reasonPopover).getByText(new RegExp(boundPrimaryChain.name))).toBeInTheDocument();
    expect(screen.getByTestId('xray-inbound-row-primary')).toBeInTheDocument();
  });

  it('adds a new inbound via drawer, shows Draft badge & staged banner, and allows deleting unbound inbounds', async () => {
    const user = userEvent.setup({ delay: null });
    const initial = { client_transport: 'xhttp', direct_port: 8443, transit_port: 8444 };
    renderWithProviders(<StatefulHarness initialConfig={initial} savedConfig={initial} chains={[]} />);

    await user.click(screen.getByTestId('xray-add-inbound-btn'));
    const drawer = await screen.findByTestId('xray-inbound-drawer-form');

    // Validation blocks empty tag
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));
    expect(within(drawer).getByText(/Inbound tag is required/i)).toBeInTheDocument();

    await user.type(within(drawer).getByLabelText(/Inbound Tag/i), 'ws-alt');
    await user.type(within(drawer).getByLabelText(/Display Label/i), 'WS Alt');
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));

    const row = await screen.findByTestId('xray-inbound-row-ws-alt');
    expect(within(row).getByText('ws-alt')).toBeInTheDocument();
    expect(within(row).getByText('Draft')).toBeInTheDocument();
    expect(screen.getByText(/staged in your local draft/i)).toBeInTheDocument();

    // Unbound inbound can be deleted cleanly
    await user.click(screen.getByTestId('xray-inbound-delete-ws-alt'));
    expect(screen.queryByTestId('xray-inbound-row-ws-alt')).not.toBeInTheDocument();
    expect(screen.getByTestId('xray-inbound-row-primary')).toBeInTheDocument();
  });

  it('protects bound inbounds from deletion, locks saved tag on edit, and warns when disabling', async () => {
    const user = userEvent.setup({ delay: null });
    const saved = MOCK_NODES[0]!.core_config ?? {};
    renderWithProviders(<StatefulHarness initialConfig={saved} savedConfig={saved} />);

    // vision-2443 is bound by MOCK_CHAINS[1] (de-direct-vision) — shows chain name inline and explains why delete is disabled
    const boundRow = screen.getByTestId('xray-inbound-row-vision-2443');
    expect(within(boundRow).getByText(/de-direct-vision/)).toBeInTheDocument();
    const delBoundBtn = screen.getByTestId('xray-inbound-delete-vision-2443');
    expect(delBoundBtn).toHaveAttribute('aria-disabled', 'true');
    expect(delBoundBtn).toHaveAttribute('title', expect.stringContaining('de-direct-vision'));
    await user.click(delBoundBtn);
    const reasonPopover = await screen.findByTestId('xray-inbound-delete-vision-2443-reason');
    expect(within(reasonPopover).getByText(/Inbound is in use/i)).toBeInTheDocument();
    expect(within(reasonPopover).getByText(/de-direct-vision/)).toBeInTheDocument();
    expect(screen.getByTestId('xray-inbound-row-vision-2443')).toBeInTheDocument();

    // cdn-ws is unbound -> delete enabled
    expect(screen.getByTestId('xray-inbound-delete-cdn-ws')).not.toBeDisabled();

    // Edit vision-2443: tag is locked and toggling enabled off shows bound-chain warning
    await user.click(screen.getByTestId('xray-inbound-edit-vision-2443'));
    const drawer = await screen.findByTestId('xray-inbound-drawer-form');
    expect(within(drawer).getByLabelText(/Inbound Tag/i)).toBeDisabled();

    await user.click(within(drawer).getByRole('switch', { name: /Inbound Enabled/i }));
    expect(within(drawer).getByText(/de-direct-vision/)).toBeInTheDocument();
  });

  it('provides a compact copy button beside truncated realityPublicKey in Xray and Sing-box transit sections', async () => {
    const user = userEvent.setup({ delay: null });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });
    const pubKey = 'abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG';

    const { unmount } = renderWithProviders(
      <XrayTransitIdentitySection
        node={MOCK_NODES[0]}
        values={resolveXrayFormValues(MOCK_NODES[0], {})}
        realityPublicKey={pubKey}
        coreConfig={{}}
        onChangeConfig={vi.fn()}
        keygenPending={false}
        onGenerateKeypair={vi.fn()}
      />,
    );
    await user.click(screen.getByTestId('xray-reality-public-key-copy'));
    expect(writeText).toHaveBeenCalledWith(pubKey);
    unmount();

    renderWithProviders(
      <SingboxTransitIdentitySection
        coreConfig={{}}
        realityPublicKey={pubKey}
        keygenPending={false}
        onGenerateKeypair={vi.fn()}
        onChangeConfig={vi.fn()}
      />,
    );
    await user.click(screen.getByTestId('singbox-reality-public-key-copy'));
    expect(writeText).toHaveBeenCalledWith(pubKey);
  });
});
