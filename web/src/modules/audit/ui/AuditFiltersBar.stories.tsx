import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { AuditFiltersBar } from './AuditFiltersBar';

const meta = preview.meta({
  title: 'Audit/AuditFiltersBar',
  component: AuditFiltersBar,
  args: {
    draftActor: '',
    draftAction: '',
    draftTargetKind: '',
    draftTargetId: '',
    pageSize: 50,
    isFiltered: false,
    onDraftActorChange: fn(),
    onDraftActionChange: fn(),
    onDraftTargetKindChange: fn(),
    onDraftTargetIdChange: fn(),
    onPageSizeChange: fn(),
    onApply: fn((e) => e.preventDefault()),
    onClear: fn(),
  },
});

export const DefaultAll = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('combobox', { name: 'Action' })).toHaveTextContent('All actions');
    await expect(canvas.getByRole('combobox', { name: 'Target Kind' })).toHaveTextContent('All target kinds');
  },
});

export const ActiveSelection = meta.story({
  args: {
    draftActor: 'admin-ops',
    draftAction: 'node.update',
    draftTargetKind: 'node',
    draftTargetId: '1',
    isFiltered: true,
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('combobox', { name: 'Action' })).toHaveTextContent('node.update');
    await expect(canvas.getByRole('combobox', { name: 'Target Kind' })).toHaveTextContent('node');
    await expect(canvas.getByRole('button', { name: 'Clear' })).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('combobox', { name: 'Действие' })).toHaveTextContent('Все действия');
    await expect(canvas.getByRole('combobox', { name: 'Тип объекта' })).toHaveTextContent(
      'Все типы объектов',
    );
  },
});

export const MobileViewport = meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
});
