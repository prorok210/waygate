import { createContext, useContext } from 'react';

export interface OverlayLabels {
  confirm: string;
  cancel: string;
  close: string;
  closeDialog: string;
  closeInspector: string;
  blockingItemsHeading: string;
  dirtyMessage: string;
  keepEditing: string;
  discardChanges: string;
  dismissNotification: string;
  optionalField: string;
  breadcrumbAria: string;
}

export const DEFAULT_OVERLAY_LABELS: OverlayLabels = {
  confirm: 'Confirm',
  cancel: 'Cancel',
  close: 'Close',
  closeDialog: 'Close dialog',
  closeInspector: 'Close inspector',
  blockingItemsHeading: 'Active references blocking deletion:',
  dirtyMessage: 'You have unsaved changes. Discard them?',
  keepEditing: 'Keep Editing',
  discardChanges: 'Discard Changes',
  dismissNotification: 'Dismiss notification',
  optionalField: 'Optional',
  breadcrumbAria: 'Breadcrumb',
};

export const OverlayLabelsContext = createContext<OverlayLabels>(DEFAULT_OVERLAY_LABELS);

export function useOverlayLabels(): OverlayLabels {
  return useContext(OverlayLabelsContext);
}
