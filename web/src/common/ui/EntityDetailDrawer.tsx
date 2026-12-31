import type { ReactNode } from 'react';
import { useOverlayLabels } from '@/common/overlayLabels';
import { Button } from './Button';
import { Drawer } from './Drawer';
import { EditIcon } from './icons';

export interface EntityDetailDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  width?: 480 | 520 | 560;
  title: string;
  subtitle?: string;
  headerActions?: ReactNode;
  badges?: ReactNode;
  banner?: ReactNode;
  /** Quick operational actions rendered on the left side of the footer. */
  leadingActions?: ReactNode;
  /** When provided, renders a standardized primary Edit action in the footer. */
  onEdit?: () => void;
  editLabel?: string;
  editDisabled?: boolean;
  editTestId?: string;
  closeLabel?: string;
  closeButtonLabel?: string;
  hideFooter?: boolean;
  testId?: string;
  className?: string;
  bodyClassName?: string;
  children: ReactNode;
}

/**
 * Standardized read-only slide-over inspector for Waygate entities.
 * Composes Drawer with a consistent badge strip, optional status banner,
 * scrollable sections body, and unified footer (quick actions + Close + Edit).
 */
export function EntityDetailDrawer({
  open,
  onOpenChange,
  width = 520,
  title,
  subtitle,
  headerActions,
  badges,
  banner,
  leadingActions,
  onEdit,
  editLabel,
  editDisabled = false,
  editTestId,
  closeLabel,
  closeButtonLabel,
  hideFooter = false,
  testId,
  className,
  bodyClassName,
  children,
}: EntityDetailDrawerProps) {
  const labels = useOverlayLabels();
  const resolvedEditLabel = editLabel ?? labels.edit;
  const resolvedCloseButtonLabel = closeButtonLabel ?? labels.close;

  return (
    <Drawer
      open={open}
      onOpenChange={onOpenChange}
      side="right"
      width={width}
      title={title}
      subtitle={subtitle}
      headerActions={headerActions}
      closeLabel={closeLabel ?? labels.closeInspector}
      className={className}
      bodyClassName={bodyClassName}
      footer={
        hideFooter
          ? undefined
          : ({ requestClose }) => (
              <div className="flex w-full flex-wrap items-center justify-between gap-2">
                {leadingActions ? (
                  <div className="flex flex-wrap items-center gap-2">{leadingActions}</div>
                ) : (
                  <span aria-hidden="true" />
                )}
                <div className="ml-auto flex flex-wrap items-center justify-end gap-2">
                  <Button variant={onEdit ? 'ghost' : 'secondary'} size="md" onClick={requestClose}>
                    {resolvedCloseButtonLabel}
                  </Button>
                  {onEdit ? (
                    <Button
                      variant="primary"
                      size="md"
                      leftIcon={<EditIcon size={14} />}
                      disabled={editDisabled}
                      data-testid={editTestId}
                      onClick={onEdit}
                    >
                      {resolvedEditLabel}
                    </Button>
                  ) : null}
                </div>
              </div>
            )
      }
    >
      <div data-testid={testId} className="flex flex-col gap-5">
        {badges ? <div className="flex flex-wrap items-center gap-2">{badges}</div> : null}
        {banner}
        {children}
      </div>
    </Drawer>
  );
}
