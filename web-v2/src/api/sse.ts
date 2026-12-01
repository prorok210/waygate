// Temporary WP1 compatibility shim — removed in WP6.
export {
  SSEClient,
  hasDirtyGuardForNode,
  registerDirtyGuard,
  type DirtyGuardEntry,
  type SSEClientOptions,
  type SSEConnectionState,
} from './sseClient';
export { SSEProvider, useSSE, type SSEContextValue, type SSEProviderProps } from '@/modules/live';
