import { useState } from 'react';
import { fireEvent, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import {
  Button,
  ConfirmDialog,
  Dialog,
  Drawer,
  DropdownMenu,
  FormField,
  FormSelect,
  SegmentedControl,
  Select,
  Tabs,
} from '..';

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
    const user = userEvent.setup();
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
    const user = userEvent.setup();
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
    const user = userEvent.setup();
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
    const user = userEvent.setup();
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
    const user = userEvent.setup();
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

  it('opens tokenized Radix Select, handles empty-string sentinel options, descriptions, disabled items, and keyboard navigation', async () => {
    const user = userEvent.setup();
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
    expect(trigger.className).toContain('focus-visible:outline-focus-ring');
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
    const user = userEvent.setup();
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
    const user = userEvent.setup();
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
});
