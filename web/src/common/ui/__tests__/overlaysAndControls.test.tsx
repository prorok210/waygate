import { useState } from 'react';
import type { FormEvent } from 'react';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import {
  Button,
  CloseButton,
  ConfirmDialog,
  Dialog,
  Drawer,
  DropdownMenu,
  FormField,
  FormSelect,
  HoverPopover,
  SecretInput,
  SegmentedControl,
  Select,
  Tabs,
  TextInput,
  Textarea,
  ToastHost,
  ToastProvider,
  useToast,
} from '..';
import type { ToastContextValue } from '..';

function ControlledTabsHarness() {
  const [val, setVal] = useState<'overview' | 'config' | 'audit'>('overview');
  return (
    <Tabs
      aria-label="Node sections"
      value={val}
      onValueChange={setVal}
      items={[
        { value: 'overview', label: 'Overview', content: <div>Overview Panel</div> },
        { value: 'config', label: 'Config', content: <div>Config Panel</div> },
        { value: 'audit', label: 'Audit', content: <div>Audit Panel</div> },
      ]}
    />
  );
}

function ControlledSegmentedHarness({ onChange }: { onChange?: (val: string) => void }) {
  const [val, setVal] = useState<'1h' | '6h' | '24h' | '7d'>('1h');
  return (
    <SegmentedControl
      aria-label="Time window"
      value={val}
      onValueChange={(next) => {
        setVal(next);
        onChange?.(next);
      }}
      options={[
        { value: '1h', label: '1h' },
        { value: '6h', label: '6h' },
        { value: '24h', label: '24h' },
        { value: '7d', label: '7d' },
      ]}
    />
  );
}

describe('common/ui Overlays & Controls', () => {
  it('supports keyboard navigation (ArrowRight, ArrowLeft, Home, End) in Tabs', async () => {
    const user = userEvent.setup({ delay: null });
    render(<ControlledTabsHarness />);

    const overviewTab = screen.getByRole('tab', { name: 'Overview' });
    const configTab = screen.getByRole('tab', { name: 'Config' });
    const auditTab = screen.getByRole('tab', { name: 'Audit' });

    expect(screen.getByText('Overview Panel')).toBeInTheDocument();
    overviewTab.focus();

    await user.keyboard('{ArrowRight}');
    expect(configTab).toHaveFocus();
    expect(configTab).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByText('Config Panel')).toBeInTheDocument();

    await user.keyboard('{End}');
    expect(auditTab).toHaveFocus();
    expect(screen.getByText('Audit Panel')).toBeInTheDocument();

    await user.keyboard('{Home}');
    expect(overviewTab).toHaveFocus();
    expect(screen.getByText('Overview Panel')).toBeInTheDocument();

    await user.keyboard('{ArrowLeft}');
    expect(auditTab).toHaveFocus();
  });

  it('supports radiogroup semantics and keyboard navigation in SegmentedControl', async () => {
    const user = userEvent.setup({ delay: null });
    const onChange = vi.fn();
    render(<ControlledSegmentedHarness onChange={onChange} />);

    const group = screen.getByRole('radiogroup', { name: 'Time window' });
    expect(group).toBeInTheDocument();

    const r1h = screen.getByRole('radio', { name: '1h' });
    const r6h = screen.getByRole('radio', { name: '6h' });
    const r7d = screen.getByRole('radio', { name: '7d' });

    expect(r1h).toHaveAttribute('aria-checked', 'true');
    r1h.focus();

    await user.keyboard('{ArrowRight}');
    expect(r6h).toHaveFocus();
    expect(r6h).toHaveAttribute('aria-checked', 'true');
    expect(onChange).toHaveBeenCalledWith('6h');

    await user.keyboard('{End}');
    expect(r7d).toHaveFocus();
    expect(r7d).toHaveAttribute('aria-checked', 'true');

    await user.keyboard('{Home}');
    expect(r1h).toHaveFocus();
    expect(r1h).toHaveAttribute('aria-checked', 'true');
  });

  it('renders Dialog with aria-modal="true", traps focus, and closes on Escape', async () => {
    const user = userEvent.setup({ delay: null });
    const onOpenChange = vi.fn();
    render(
      <Dialog
        open
        onOpenChange={onOpenChange}
        title="Create Chain"
        description="Configure transit hops"
        footer={<Button variant="primary">Save</Button>}
      >
        <input aria-label="Chain name" />
      </Dialog>,
    );

    const dialog = screen.getByRole('dialog', { name: 'Create Chain' });
    expect(dialog).toHaveAttribute('aria-modal', 'true');
    expect(dialog.contains(document.activeElement)).toBe(true);

    await user.keyboard('{Escape}');
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it('guards dirty Drawer close with Keep Editing / Discard Changes confirmation', async () => {
    const user = userEvent.setup({ delay: null });
    const onOpenChange = vi.fn();

    render(
      <Drawer open onOpenChange={onOpenChange} title="Edit Node" dirty>
        <div>Form fields</div>
      </Drawer>,
    );

    const dialog = screen.getByRole('dialog', { name: 'Edit Node' });
    expect(dialog).toHaveAttribute('aria-modal', 'true');

    await user.click(screen.getByRole('button', { name: 'Close inspector' }));
    expect(onOpenChange).not.toHaveBeenCalled();
    expect(screen.getByRole('alert')).toHaveTextContent('You have unsaved changes. Discard them?');

    await user.click(screen.getByRole('button', { name: 'Keep Editing' }));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalled();

    // Escape also opens discard warning when dirty
    fireEvent.keyDown(dialog, { key: 'Escape' });
    expect(screen.getByRole('alert')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Discard Changes' }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it('opens DropdownMenu with keyboard navigation and visible focus-ring styling', async () => {
    const user = userEvent.setup({ delay: null });
    const onEdit = vi.fn();
    const onDelete = vi.fn();

    render(
      <DropdownMenu
        trigger={<Button variant="secondary">Actions</Button>}
        items={[
          { id: 'edit', label: 'Edit Chain', onSelect: onEdit },
          { id: 'delete', label: 'Delete Chain', tone: 'danger', separatorBefore: true, onSelect: onDelete },
        ]}
      />,
    );

    const trigger = screen.getByRole('button', { name: 'Actions' });
    await user.click(trigger);

    const editItem = await screen.findByRole('menuitem', { name: 'Edit Chain' });
    const deleteItem = screen.getByRole('menuitem', { name: 'Delete Chain' });

    expect(editItem.className).toContain('data-[highlighted]:outline-focus-ring');
    expect(deleteItem.className).toContain('text-crit');

    await user.click(deleteItem);
    expect(onDelete).toHaveBeenCalledTimes(1);
    expect(onEdit).not.toHaveBeenCalled();
  });

  it('opens tokenized Base UI Select, handles empty-string sentinel options, descriptions, disabled items, and keyboard navigation', async () => {
    const user = userEvent.setup({ delay: null });
    const onValueChange = vi.fn();

    function ControlledSelectHarness() {
      const [value, setValue] = useState('');
      return (
        <FormField id="node-filter" label="Target node" helperText="Choose a node or all nodes">
          <Select
            id="node-filter"
            value={value}
            onValueChange={(next) => {
              setValue(next);
              onValueChange(next);
            }}
            ariaDescribedBy="node-filter-helper"
            placeholder="Select node…"
            size="sm"
            options={[
              { value: '', label: 'All nodes' },
              { value: 'xray', label: 'edge-eu-01', description: 'Xray VLESS' },
              { value: 'disabled-node', label: 'offline-node', disabled: true },
            ]}
          />
        </FormField>
      );
    }

    render(<ControlledSelectHarness />);

    const trigger = screen.getByRole('combobox', { name: 'Target node' });
    expect(trigger).toHaveTextContent('All nodes');
    expect(trigger).toHaveAttribute('data-value', '');
    expect(trigger).toHaveAttribute('aria-describedby', 'node-filter-helper');
    expect(trigger.className).toContain('focus:border-focus-ring');
    expect(trigger.className).toContain('focus:ring-focus-ring/35');
    expect(document.querySelector('select')).toBeNull();

    await user.click(trigger);
    const listbox = await screen.findByRole('listbox');
    const allOpt = within(listbox).getByRole('option', { name: 'All nodes' });
    const xrayOpt = within(listbox).getByRole('option', { name: /edge-eu-01/ });
    const disabledOpt = within(listbox).getByRole('option', { name: 'offline-node' });

    expect(allOpt).toHaveAttribute('aria-selected', 'true');
    expect(within(listbox).getByText('Xray VLESS')).toBeInTheDocument();
    expect(disabledOpt).toHaveAttribute('aria-disabled', 'true');
    expect(xrayOpt.className).toContain('data-[highlighted]:outline-focus-ring');

    await user.click(xrayOpt);
    expect(onValueChange).toHaveBeenCalledWith('xray');
    expect(trigger).toHaveTextContent('edge-eu-01');
    expect(trigger).toHaveAttribute('data-value', 'xray');

    // Re-select empty-string sentinel option
    await user.click(trigger);
    const reopened = await screen.findByRole('listbox');
    await user.click(within(reopened).getByRole('option', { name: 'All nodes' }));
    expect(onValueChange).toHaveBeenLastCalledWith('');
    expect(trigger).toHaveTextContent('All nodes');
    expect(trigger).toHaveAttribute('data-value', '');
  });

  it('supports legacy <option>/<optgroup> children, onChange adapter, placeholder, and ariaInvalid in FormSelect', async () => {
    const user = userEvent.setup({ delay: null });
    const onChange = vi.fn();

    function LegacyChildrenHarness() {
      const [val, setVal] = useState('');
      return (
        <FormSelect
          ariaLabel="Hop target"
          name="hop_target"
          value={val}
          placeholder="Select target…"
          ariaInvalid
          onChange={(e) => {
            setVal(e.target.value);
            onChange(e.target.value, e.target.name);
          }}
        >
          <optgroup label="Managed nodes">
            <option value="1">edge-eu-01</option>
            <option value="2">relay-de-02</option>
          </optgroup>
        </FormSelect>
      );
    }

    render(<LegacyChildrenHarness />);

    const trigger = screen.getByRole('combobox', { name: 'Hop target' });
    expect(trigger).toHaveTextContent('Select target…');
    expect(trigger).toHaveAttribute('aria-invalid', 'true');
    expect(trigger.className).toContain('border-crit');

    await user.click(trigger);
    const listbox = await screen.findByRole('listbox');
    expect(within(listbox).getByText('Managed nodes')).toBeInTheDocument();
    await user.click(within(listbox).getByRole('option', { name: 'relay-de-02' }));

    expect(onChange).toHaveBeenCalledWith('2', 'hop_target');
    expect(trigger).toHaveTextContent('relay-de-02');
    expect(trigger).toHaveAttribute('data-value', '2');
  });

  it('supports custom blockingItemsHeading and closeLabel in conflict-409 ConfirmDialog with sensible defaults', async () => {
    const user = userEvent.setup({ delay: null });
    const onOpenChange = vi.fn();

    const { rerender } = render(
      <TestMemoryRouter>
        <ConfirmDialog
          open
          onOpenChange={onOpenChange}
          variant="conflict-409"
          title="Cannot switch core"
          description="Active chains block switching"
          blockingItems={[{ label: 'eu-transit-01', to: '/chains?chain=10' }]}
        />
      </TestMemoryRouter>,
    );

    const dialog = screen.getByRole('alertdialog', { name: 'Cannot switch core' });
    expect(within(dialog).getByText('Active references blocking deletion:')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Close dialog' })).toBeInTheDocument();

    rerender(
      <TestMemoryRouter>
        <ConfirmDialog
          open
          onOpenChange={onOpenChange}
          variant="conflict-409"
          title="Невозможно сменить драйвер ядра"
          description="Активные цепочки блокируют переход"
          blockingItemsHeading="Активные цепочки, блокирующие смену драйвера ядра:"
          closeLabel="Закрыть диалог"
          confirmLabel="Закрыть"
          blockingItems={[{ label: 'eu-transit-01', to: '/chains?chain=10' }]}
        />
      </TestMemoryRouter>,
    );

    const customDialog = screen.getByRole('alertdialog', { name: 'Невозможно сменить драйвер ядра' });
    expect(
      within(customDialog).getByText('Активные цепочки, блокирующие смену драйвера ядра:'),
    ).toBeInTheDocument();
    expect(within(customDialog).queryByText('Active references blocking deletion:')).not.toBeInTheDocument();

    const closeBtn = within(customDialog).getByRole('button', { name: 'Закрыть диалог' });
    await user.click(closeBtn);
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it('forwards Button defaults, external form submit attributes, loading state, and CloseButton aria-label', async () => {
    const user = userEvent.setup({ delay: null });
    const onSubmit = vi.fn((e: FormEvent<HTMLFormElement>) => e.preventDefault());
    const onLoadingClick = vi.fn();
    const onClose = vi.fn();

    render(
      <div>
        <form id="external-node-form" onSubmit={onSubmit}>
          <input aria-label="Hostname" defaultValue="edge-01.example.com" />
        </form>
        <Button>Default Action</Button>
        <Button type="submit" form="external-node-form" variant="primary">
          Save External
        </Button>
        <Button loading onClick={onLoadingClick}>
          Applying
        </Button>
        <CloseButton aria-label="Dismiss panel" onClick={onClose} />
      </div>,
    );

    const defaultBtn = screen.getByRole('button', { name: 'Default Action' });
    expect(defaultBtn).toHaveAttribute('type', 'button');

    const submitBtn = screen.getByRole('button', { name: 'Save External' });
    expect(submitBtn).toHaveAttribute('type', 'submit');
    expect(submitBtn).toHaveAttribute('form', 'external-node-form');
    await user.click(submitBtn);
    expect(onSubmit).toHaveBeenCalledTimes(1);

    const loadingBtn = screen.getByRole('button', { name: 'Applying' });
    expect(loadingBtn).toBeDisabled();
    expect(loadingBtn).toHaveAttribute('aria-busy', 'true');
    await user.click(loadingBtn);
    expect(onLoadingClick).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: 'Dismiss panel' }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('guards dirty Dialog close on Escape, keeps z-50 stacking, and restores focus to trigger on close', async () => {
    const user = userEvent.setup({ delay: null });

    function DialogHarness() {
      const [open, setOpen] = useState(false);
      const [dirty, setDirty] = useState(true);
      return (
        <div>
          <Button onClick={() => setOpen(true)}>Open Dialog</Button>
          <Dialog
            open={open}
            onOpenChange={setOpen}
            title="Edit Policy"
            description="Adjust traffic limits"
            dirty={dirty}
          >
            <Button onClick={() => setDirty(false)}>Mark Clean</Button>
          </Dialog>
        </div>
      );
    }

    render(<DialogHarness />);

    const trigger = screen.getByRole('button', { name: 'Open Dialog' });
    await user.click(trigger);

    const dialog = screen.getByRole('dialog', { name: 'Edit Policy' });
    expect(dialog.className).toContain('z-60');
    expect(dialog.parentElement?.querySelector('[data-slot="dialog-backdrop"]')?.className).toContain('z-60');

    await user.keyboard('{Escape}');
    expect(screen.getByRole('alert')).toHaveTextContent('You have unsaved changes. Discard them?');

    await user.click(screen.getByRole('button', { name: 'Keep Editing' }));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByRole('dialog', { name: 'Edit Policy' })).toBeInTheDocument();

    await user.keyboard('{Escape}');
    await user.click(screen.getByRole('button', { name: 'Discard Changes' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Edit Policy' })).not.toBeInTheDocument();
    });
    expect(trigger).toHaveFocus();
  });

  it('clears stale discard confirmation in Dialog across programmatic close/reopen and dirty reset', async () => {
    const user = userEvent.setup({ delay: null });

    function ProgrammaticDialogHarness() {
      const [open, setOpen] = useState(true);
      const [dirty, setDirty] = useState(true);
      return (
        <div>
          <Button onClick={() => setOpen(true)}>Reopen Dialog</Button>
          <Dialog open={open} onOpenChange={setOpen} title="Add Node" dirty={dirty}>
            <Button
              onClick={() => {
                setOpen(false);
                setDirty(false);
              }}
            >
              Submit And Close
            </Button>
            <Button onClick={() => setDirty(true)}>Make Dirty</Button>
            <Button onClick={() => setDirty(false)}>Mark Clean</Button>
          </Dialog>
        </div>
      );
    }

    render(<ProgrammaticDialogHarness />);

    // Open dirty -> trigger close (shows discard confirmation)
    await user.click(screen.getByRole('button', { name: 'Close dialog' }));
    expect(screen.getByRole('alert')).toHaveTextContent('You have unsaved changes. Discard them?');

    // Parent closes programmatically (e.g., submit succeeds) -> reopen & become dirty again
    await user.click(screen.getByRole('button', { name: 'Submit And Close' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Add Node' })).not.toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: 'Reopen Dialog' }));
    expect(screen.getByRole('dialog', { name: 'Add Node' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Make Dirty' }));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();

    // Trigger close again while open, then revert dirty -> true -> false -> true without closing
    await user.click(screen.getByRole('button', { name: 'Close dialog' }));
    expect(screen.getByRole('alert')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Mark Clean' }));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Make Dirty' }));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('clears stale discard confirmation in Drawer across programmatic close/reopen and dirty reset', async () => {
    const user = userEvent.setup({ delay: null });

    function ProgrammaticDrawerHarness() {
      const [open, setOpen] = useState(true);
      const [dirty, setDirty] = useState(true);
      return (
        <div>
          <Button onClick={() => setOpen(true)}>Reopen Drawer</Button>
          <Drawer open={open} onOpenChange={setOpen} title="Inspect Node" dirty={dirty}>
            <Button
              onClick={() => {
                setOpen(false);
                setDirty(false);
              }}
            >
              Submit Drawer
            </Button>
            <Button onClick={() => setDirty(true)}>Make Dirty</Button>
            <Button onClick={() => setDirty(false)}>Mark Clean</Button>
          </Drawer>
        </div>
      );
    }

    render(<ProgrammaticDrawerHarness />);

    // Open dirty -> trigger close (shows discard confirmation)
    await user.click(screen.getByRole('button', { name: 'Close inspector' }));
    expect(screen.getByRole('alert')).toHaveTextContent('You have unsaved changes. Discard them?');

    // Parent closes programmatically -> reopen & become dirty again -> discard confirmation must NOT appear
    await user.click(screen.getByRole('button', { name: 'Submit Drawer' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Inspect Node' })).not.toBeInTheDocument();
    });

    await user.click(screen.getByRole('button', { name: 'Reopen Drawer' }));
    expect(screen.getByRole('dialog', { name: 'Inspect Node' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Make Dirty' }));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();

    // Dirty reset while open: dirty true -> trigger close -> dirty false -> dirty true
    await user.click(screen.getByRole('button', { name: 'Close inspector' }));
    expect(screen.getByRole('alert')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Mark Clean' }));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Make Dirty' }));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('gives HoverPopover an accessible dialog name, z-[60], hover open/close timing, and Escape focus restore', async () => {
    vi.useFakeTimers();
    try {
      render(
        <HoverPopover
          openDelay={120}
          closeDelay={150}
          contentTestId="chains-hover-popover"
          trigger={<button type="button">2 chains</button>}
        >
          <a href="/chains/1">eu-transit-01</a>
        </HoverPopover>,
      );

      const trigger = screen.getByRole('button', { name: '2 chains' });
      expect(trigger).toHaveAttribute('aria-expanded', 'false');

      fireEvent.pointerEnter(trigger, { pointerType: 'mouse' });
      act(() => {
        vi.advanceTimersByTime(119);
      });
      expect(screen.queryByTestId('chains-hover-popover')).not.toBeInTheDocument();

      act(() => {
        vi.advanceTimersByTime(2);
      });
      const popover = screen.getByTestId('chains-hover-popover');
      expect(popover).toHaveAttribute('role', 'dialog');
      expect(popover).toHaveAccessibleName('2 chains');
      expect(popover.className).toContain('z-70');
      expect(trigger).toHaveAttribute('aria-expanded', 'true');

      fireEvent.pointerLeave(trigger, { pointerType: 'mouse' });
      act(() => {
        vi.advanceTimersByTime(151);
      });
      expect(screen.queryByTestId('chains-hover-popover')).not.toBeInTheDocument();

      // Click opens popover and Escape closes it restoring focus to trigger
      fireEvent.click(trigger);
      const clickPopover = screen.getByTestId('chains-hover-popover');
      expect(clickPopover).toHaveFocus();
      fireEvent.keyDown(clickPopover, { key: 'Escape' });
      expect(screen.queryByTestId('chains-hover-popover')).not.toBeInTheDocument();
      expect(trigger).toHaveFocus();
    } finally {
      vi.useRealTimers();
    }
  });

  it('toggles SecretInput visibility, supports redacted lock mode, and copies revealed values', async () => {
    const user = userEvent.setup({ delay: null });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    });

    function SecretHarness() {
      const [val, setVal] = useState('example-secret-token');
      return (
        <FormField id="api-secret" label="API Secret" helperText="Stored encrypted">
          <SecretInput
            id="api-secret"
            value={val}
            onChange={(e) => setVal(e.target.value)}
            copyable
            aria-describedby="api-secret-helper"
          />
        </FormField>
      );
    }

    const { rerender } = render(<SecretHarness />);

    const input = screen.getByLabelText('API Secret');
    expect(input).toHaveAttribute('type', 'password');
    expect(input).toHaveAttribute('aria-describedby', 'api-secret-helper');
    expect(input.className).toContain('waygate-input-inner');
    expect(input.className).toContain('focus-visible:outline-none');
    expect(input.closest('.waygate-composite-input')).not.toBeNull();

    await user.click(screen.getByRole('button', { name: 'Reveal secret' }));
    expect(input).toHaveAttribute('type', 'text');
    expect(screen.getByRole('button', { name: 'Hide secret' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Copy secret' }));
    expect(writeText).toHaveBeenCalledWith('example-secret-token');

    rerender(
      <FormField id="redacted-secret" label="Redacted Key">
        <SecretInput id="redacted-secret" value="secret-val" redacted copyable readOnly />
      </FormField>,
    );
    expect(screen.getByText('[REDACTED]')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Copy secret' })).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Reveal secret' }));
    expect(screen.queryByText('[REDACTED]')).not.toBeInTheDocument();
    expect(screen.getByLabelText('Redacted Key')).toHaveValue('secret-val');
  });

  it('disables reveal toggle and copy buttons when SecretInput is disabled', async () => {
    const user = userEvent.setup({ delay: null });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    });

    render(
      <FormField id="disabled-secret" label="Disabled Secret">
        <SecretInput id="disabled-secret" value="example-secret-token" copyable disabled />
      </FormField>,
    );

    const input = screen.getByLabelText('Disabled Secret');
    const revealBtn = screen.getByRole('button', { name: 'Reveal secret' });
    const copyBtn = screen.getByRole('button', { name: 'Copy secret' });

    expect(input).toBeDisabled();
    expect(revealBtn).toBeDisabled();
    expect(copyBtn).toBeDisabled();

    await user.click(revealBtn);
    await user.click(copyBtn);
    expect(input).toHaveAttribute('type', 'password');
    expect(writeText).not.toHaveBeenCalled();
  });

  it('wires FormField labels, deduplicated aria-describedby, and role="alert" errors onto TextInput and Textarea', () => {
    render(
      <div>
        <FormField id="node-name" label="Node name" error="Hostname is required" required>
          <TextInput id="node-name" hasError aria-describedby="node-name-error" />
        </FormField>
        <FormField id="node-notes" label="Notes" helperText="Optional operator memo" optional>
          <Textarea id="node-notes" aria-describedby="node-notes-helper" />
        </FormField>
      </div>,
    );

    const nameInput = screen.getByRole('textbox', { name: 'Node name' });
    expect(nameInput).toHaveAttribute('aria-invalid', 'true');
    expect(nameInput).toHaveAttribute('aria-describedby', 'node-name-error');
    expect(screen.getByRole('alert')).toHaveTextContent('Hostname is required');

    const notesArea = screen.getByLabelText('Notes');
    expect(notesArea).toHaveAttribute('aria-describedby', 'node-notes-helper');
    expect(screen.getByText('Optional')).toBeInTheDocument();
  });

  it('manages ToastProvider auto-dismiss, persistent errors, actions, and manual dismiss', () => {
    vi.useFakeTimers();
    const onUndo = vi.fn();

    function ToastTrigger() {
      const { toast } = useToast();
      return (
        <div>
          <Button
            onClick={() =>
              toast({
                severity: 'success',
                title: 'Rule saved',
                description: 'Synced to edge-01',
              })
            }
          >
            Show Success
          </Button>
          <Button
            onClick={() =>
              toast({
                severity: 'error',
                title: 'Apply failed',
                action: { label: 'Retry', onClick: onUndo },
              })
            }
          >
            Show Error
          </Button>
        </div>
      );
    }

    try {
      render(
        <ToastProvider>
          <ToastTrigger />
        </ToastProvider>,
      );

      fireEvent.click(screen.getByRole('button', { name: 'Show Success' }));
      const statusToast = screen.getByRole('status');
      expect(statusToast).toHaveTextContent('Rule saved');
      expect(statusToast).toHaveTextContent('Synced to edge-01');

      act(() => {
        vi.advanceTimersByTime(5001);
      });
      expect(screen.queryByText('Rule saved')).not.toBeInTheDocument();

      fireEvent.click(screen.getByRole('button', { name: 'Show Error' }));
      const alertToast = screen.getByRole('alert');
      expect(alertToast).toHaveTextContent('Apply failed');

      act(() => {
        vi.advanceTimersByTime(10000);
      });
      expect(screen.getByRole('alert')).toHaveTextContent('Apply failed');

      fireEvent.click(within(alertToast).getByRole('button', { name: 'Retry' }));
      expect(onUndo).toHaveBeenCalledTimes(1);
      expect(screen.queryByText('Apply failed')).not.toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });

  it('closes an open Select inside a dirty Drawer on Escape without triggering the Drawer discard prompt', async () => {
    const user = userEvent.setup({ delay: null });

    function DrawerWithSelectHarness() {
      const [open, setOpen] = useState(true);
      const [mode, setMode] = useState('dedicated');
      return (
        <Drawer open={open} onOpenChange={setOpen} title="Mirror Drawer" dirty>
          <Select
            id="drawer-select-mode"
            ariaLabel="Listen Mode"
            value={mode}
            onValueChange={setMode}
            options={[
              { value: 'dedicated', label: 'Dedicated Port' },
              { value: 'shared', label: 'Shared :443' },
            ]}
          />
        </Drawer>
      );
    }

    render(<DrawerWithSelectHarness />);

    const trigger = screen.getByRole('combobox', { name: 'Listen Mode' });
    await user.click(trigger);
    expect(await screen.findByRole('listbox')).toBeInTheDocument();

    await user.keyboard('{Escape}');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByRole('dialog', { name: 'Mirror Drawer' })).toBeInTheDocument();
  });

  it('portals toasts at z-[80] above modal Drawer and Dialog overlays, outside aria-hidden siblings, and never collides with form getByLabel', async () => {
    const user = userEvent.setup({ delay: null });

    function ToastWithModalDrawerHarness() {
      const { toast } = useToast();
      const [drawerOpen, setDrawerOpen] = useState(true);
      const [dialogOpen, setDialogOpen] = useState(false);
      return (
        <div data-testid="app-root-shell">
          <Drawer open={drawerOpen} onOpenChange={setDrawerOpen} title="Edit Node">
            <Button
              onClick={() =>
                toast({
                  severity: 'error',
                  title: 'Chain "alpha-chain" failed validation.',
                })
              }
            >
              Trigger Drawer Error
            </Button>
            <Button onClick={() => setDialogOpen(true)}>Open Apply Modal</Button>
            <label>
              <input type="checkbox" />
              alpha-chain
            </label>
          </Drawer>
          <Dialog open={dialogOpen} onOpenChange={setDialogOpen} title="Apply Pending Changes">
            <p>Review diff before applying</p>
          </Dialog>
        </div>
      );
    }

    render(
      <ToastProvider>
        <ToastWithModalDrawerHarness />
      </ToastProvider>,
    );

    const dialog = screen.getByRole('dialog', { name: 'Edit Node' });
    await user.click(within(dialog).getByRole('button', { name: 'Trigger Drawer Error' }));

    const alertToast = screen.getByRole('alert');
    expect(alertToast).toHaveTextContent('Chain "alpha-chain" failed validation.');
    // Must be portaled outside the app shell's modal aria-hidden sibling tree
    const appShell = document.querySelector('[data-testid="app-root-shell"]');
    expect(appShell?.contains(alertToast)).toBe(false);
    expect(alertToast.closest('[aria-hidden="true"]')).toBeNull();
    // Viewport z-80 sits above modal Drawer (z-50), Dialog/ConfirmDialog (z-60), and Popover/Select (z-70)
    expect(screen.getByRole('region', { name: 'Notifications' }).className).toContain('z-80');

    // Must match strictly the checkbox, never the toast alert/status div
    const checkbox = screen.getByLabelText('alpha-chain');
    expect(checkbox).toHaveAttribute('type', 'checkbox');

    // Toast remains interactive and dismissible while modal Drawer stays open
    await user.click(within(alertToast).getByRole('button', { name: 'Dismiss notification' }));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByRole('dialog', { name: 'Edit Node' })).toBeInTheDocument();

    // Opening a modal Dialog renders its popup at z-60 while ToastProvider remains z-80
    await user.click(within(dialog).getByRole('button', { name: 'Open Apply Modal' }));
    const applyDialog = await screen.findByRole('dialog', { name: 'Apply Pending Changes' });
    expect(applyDialog.className).toContain('z-60');
  });

  it('focuses the first form input inside Drawer before the header close button', async () => {
    render(
      <Drawer open onOpenChange={() => undefined} title="Create User">
        <label htmlFor="drawer-first-input">Username</label>
        <TextInput id="drawer-first-input" />
      </Drawer>,
    );

    const input = await screen.findByLabelText('Username');
    await waitFor(() => {
      expect(input).toHaveFocus();
    });
  });

  it('keeps underline TabsList on a single horizontally scrollable row on narrow viewports', () => {
    render(
      <Tabs
        aria-label="Settings sections"
        variant="underline"
        value="general"
        onValueChange={() => undefined}
        items={[
          { value: 'general', label: 'General', content: <div>General</div> },
          { value: 'dns', label: 'DNS', content: <div>DNS</div> },
        ]}
      />,
    );
    const tablist = screen.getByRole('tablist', { name: 'Settings sections' });
    expect(tablist.className).toContain('flex-nowrap');
    expect(tablist.className).toContain('overflow-x-auto');
    expect(tablist.className).toContain('scrollbar-none');
  });

  it('registers ToastHost API once without churning onRegister across toast updates', async () => {
    const registrations: Array<ToastContextValue | null> = [];
    const onRegister = (api: ToastContextValue | null) => {
      registrations.push(api);
    };

    const { unmount } = render(<ToastHost onRegister={onRegister} />);
    expect(registrations).toHaveLength(1);
    const api = registrations[0];
    expect(api).not.toBeNull();

    act(() => {
      api!.toast({ severity: 'info', title: 'First toast' });
      api!.toast({ severity: 'success', title: 'Second toast' });
    });

    await waitFor(() => {
      expect(screen.getByText('First toast')).toBeInTheDocument();
      expect(screen.getByText('Second toast')).toBeInTheDocument();
    });
    // Must not detach/re-register on toast state updates
    expect(registrations).toHaveLength(1);

    unmount();
    expect(registrations).toHaveLength(2);
    expect(registrations[1]).toBeNull();
  });
});
