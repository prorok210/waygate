import type { Schemas } from '@/api/types';
import { Drawer } from '@/common/ui';
import { useI18n } from '@/i18n';
import { NodeTlsCertsCard } from './NodeTlsCertsCard';

export interface NodeTlsCertsDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  node: Schemas['NodeDTO'];
  canMutate?: boolean;
}

export function NodeTlsCertsDrawer({ open, onOpenChange, node, canMutate = true }: NodeTlsCertsDrawerProps) {
  const { t } = useI18n();

  return (
    <Drawer
      open={open}
      onOpenChange={onOpenChange}
      width={560}
      title={t('nodes.coreTab.tlsCertsTitle')}
      subtitle={t('nodes.coreTab.tlsCertsDrawerSubtitle', { name: node.name })}
      closeLabel={t('common.dialog.closeAria')}
    >
      {open ? <NodeTlsCertsCard node={node} embedded canMutate={canMutate} /> : null}
    </Drawer>
  );
}
