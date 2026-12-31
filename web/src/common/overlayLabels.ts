import { createContext, useContext } from 'react';

export interface OverlayLabels {
  confirm: string;
  cancel: string;
  close: string;
  edit: string;
  closeDialog: string;
  closeInspector: string;
  blockingItemsHeading: string;
  dirtyMessage: string;
  keepEditing: string;
  discardChanges: string;
  dismissNotification: string;
  optionalField: string;
  breadcrumbAria: string;
  copy: string;
  formatCopied: (label: string) => string;
  copyFailed: string;
}

export const DEFAULT_OVERLAY_LABELS: OverlayLabels = {
  confirm: 'Confirm',
  cancel: 'Cancel',
  close: 'Close',
  edit: 'Edit',
  closeDialog: 'Close dialog',
  closeInspector: 'Close inspector',
  blockingItemsHeading: 'Active references blocking deletion:',
  dirtyMessage: 'You have unsaved changes. Discard them?',
  keepEditing: 'Keep Editing',
  discardChanges: 'Discard Changes',
  dismissNotification: 'Dismiss notification',
  optionalField: 'Optional',
  breadcrumbAria: 'Breadcrumb',
  copy: 'Copy',
  formatCopied: (label) => `Copied ${label}`,
  copyFailed: 'Could not copy to clipboard',
};

export const OverlayLabelsContext = createContext<OverlayLabels>(DEFAULT_OVERLAY_LABELS);

export function useOverlayLabels(): OverlayLabels {
  return useContext(OverlayLabelsContext);
}
