// Thin compatibility shim — routes.tsx migrates directly to @/pages/* in WP6.
export { InfraSubContext } from '@/modules/shell';
export type { InfraSection, InfraSubContextProps } from '@/modules/shell';
export { NodesPage as NodesInventoryPage } from '@/pages/NodesPage';
export { NodeDetailPage } from '@/pages/NodeDetailPage';
export { AddNodeDrawer, KeyValueMetaEditor, NodeConfigWorkbench as CodeDiffWorkbench } from '@/modules/nodes';
export type { NodeConfigWorkbenchProps as CodeDiffWorkbenchProps, NodeDetailTab } from '@/modules/nodes';
