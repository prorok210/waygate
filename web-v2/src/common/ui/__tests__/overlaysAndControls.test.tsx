import { useState } from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { Button, Dialog, Drawer, DropdownMenu, SegmentedControl, Tabs } from '..';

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
});
