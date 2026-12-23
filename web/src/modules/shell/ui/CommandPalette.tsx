import { useContext, useMemo, useRef, useState } from 'react';
import { QueryClientContext } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { parseRouterTarget } from '@/common/router';
import { CloseButton, Dialog, Plus, Search } from '@/common/ui';
import { useI18n, usePlural } from '@/i18n';
import { useCommandPaletteEntities } from '../hooks/useCommandPaletteEntities';
import { useCommandPaletteShortcut } from '../hooks/useCommandPaletteShortcut';
import { type PaletteEntry, buildPaletteEntries } from '../model/commandPaletteEntries';
import type { CommandPaletteAction, CommandPaletteEntity } from '../model/shellTypes';
import { NavIcon } from './navIcons';

export type { CommandPaletteAction, CommandPaletteEntity };

export interface CommandPaletteProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  adminRole?: Schemas['AdminRole'] | null;
  entities?: CommandPaletteEntity[];
  quickActions?: CommandPaletteAction[];
  loading?: boolean;
  firingAlerts?: readonly Schemas['AlertEventDTO'][];
  pendingChangesCount?: number;
  onApplyPendingChanges?: () => void;
  registerShortcut?: boolean;
}

const EMPTY_ENTITIES: CommandPaletteEntity[] = [];

function CommandPaletteBody({
  onOpenChange,
  adminRole,
  entities = EMPTY_ENTITIES,
  quickActions,
  loading = false,
  pendingChangesCount = 0,
  onApplyPendingChanges,
  queryValue,
  onQueryValueChange,
}: Omit<CommandPaletteProps, 'open' | 'firingAlerts' | 'registerShortcut'> & {
  queryValue?: string;
  onQueryValueChange?: (q: string) => void;
}) {
  const navigate = useNavigate();
  const { t } = useI18n();
  const plural = usePlural();
  const [internalQuery, setInternalQuery] = useState('');
  const query = queryValue ?? internalQuery;
  const setQuery = (next: string) => {
    setInternalQuery(next);
    onQueryValueChange?.(next);
  };
  const [activeIndex, setActiveIndex] = useState(0);
  const listboxRef = useRef<HTMLDivElement | null>(null);

  const { entries, truncatedEntityCount } = useMemo(
    () =>
      buildPaletteEntries({
        query,
        adminRole,
        entities,
        quickActions,
        pendingChangesCount,
        onApplyPendingChanges,
        serverSearchActive: queryValue !== undefined,
        onNavigateTarget: (to) => void navigate(parseRouterTarget(to)),
        onNavigateNodeNew: () => void navigate({ to: '/nodes', search: { action: 'new' } }),
        onNavigateChainNew: () => void navigate({ to: '/chains/new' }),
        onNavigateUserNew: () => void navigate({ to: '/users', search: { action: 'new' } }),
        onNavigateSubNew: () => void navigate({ to: '/subscriptions', search: { action: 'new' } }),
        onNavigateGatewayNew: () => void navigate({ to: '/gateways', search: { action: 'new' } }),
        onNavigateMirrorNew: () =>
          void navigate({ to: '/subscriptions', search: { tab: 'mirrors', action: 'new' } }),
        onNavigateProviderNew: () =>
          void navigate({
            to: '/settings',
            search: { tab: 'infrastructure', section: 'dns', action: 'new' },
          }),
        onNavigateAdmins: () =>
          void navigate({ to: '/settings', search: { tab: 'access', section: 'admins' } }),
        onNavigateAccount: () => void navigate({ to: '/account' }),
        t,
      }),
    [
      query,
      queryValue,
      adminRole,
      entities,
      quickActions,
      pendingChangesCount,
      onApplyPendingChanges,
      navigate,
      t,
    ],
  );

  const safeIndex = entries.length === 0 ? -1 : Math.min(activeIndex, entries.length - 1);
  const activeEntry = safeIndex >= 0 ? entries[safeIndex] : undefined;

  const scrollEntryIntoView = (entry: PaletteEntry | undefined) => {
    if (!entry) return;
    const node = document.getElementById(`cmd-opt-${entry.id}`);
    if (node && listboxRef.current?.contains(node) && typeof node.scrollIntoView === 'function') {
      node.scrollIntoView({ block: 'nearest' });
    }
  };

  const executeEntry = (entry: PaletteEntry) => {
    onOpenChange(false);
    entry.onSelect();
  };

  const handleKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (entries.length === 0) return;
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      const nextIdx = (safeIndex + 1) % entries.length;
      setActiveIndex(nextIdx);
      scrollEntryIntoView(entries[nextIdx]);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      const nextIdx = (safeIndex - 1 + entries.length) % entries.length;
      setActiveIndex(nextIdx);
      scrollEntryIntoView(entries[nextIdx]);
    } else if (event.key === 'Enter' && activeEntry) {
      event.preventDefault();
      executeEntry(activeEntry);
    }
  };

  const grouped = useMemo(() => {
    const map = new Map<string, Array<{ entry: PaletteEntry; flatIndex: number }>>();
    entries.forEach((entry, idx) => {
      const bucket = map.get(entry.group) ?? [];
      bucket.push({ entry, flatIndex: idx });
      map.set(entry.group, bucket);
    });
    return Array.from(map.entries());
  }, [entries]);

  return (
    <div className="flex flex-col">
      <div className="flex items-center gap-2 border-b border-line-hairline bg-input px-4 py-3 transition-[border-color,box-shadow] duration-150 has-[input:focus-visible]:border-focus-ring has-[input:focus-visible]:ring-2 has-[input:focus-visible]:ring-focus-ring/40 has-[input:focus-visible]:ring-inset">
        <Search size={16} className="shrink-0 text-fg-secondary" />
        <input
          autoFocus
          type="text"
          role="combobox"
          aria-expanded={true}
          aria-controls="command-palette-listbox"
          aria-activedescendant={activeEntry ? `cmd-opt-${activeEntry.id}` : undefined}
          aria-label={t('nav.commandPaletteInputLabel')}
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setActiveIndex(0);
          }}
          onKeyDown={handleKeyDown}
          placeholder={t('nav.commandPalettePlaceholder')}
          spellCheck={false}
          className="waygate-input-inner min-w-0 flex-1 bg-transparent text-[0.9375rem] text-fg placeholder:text-fg-muted"
        />
        <CloseButton aria-label={t('nav.commandPaletteClose')} onClick={() => onOpenChange(false)} />
      </div>

      <div
        ref={listboxRef}
        id="command-palette-listbox"
        role="listbox"
        aria-busy={loading ? true : undefined}
        aria-label={t('nav.commandPaletteResults')}
        className="max-h-[380px] overflow-y-auto p-3"
      >
        {loading ? (
          <div
            role="status"
            className="mb-2.5 flex items-center gap-2 rounded-md border border-line-hairline bg-surface px-3 py-2 text-[0.75rem] text-fg-secondary"
          >
            <span
              className="animate-spin-fast inline-block size-3 shrink-0 rounded-full border-2 border-accent-signal border-t-transparent"
              aria-hidden="true"
            />
            <span>{t('nav.commandPaletteLoading')}</span>
          </div>
        ) : null}

        {grouped.length === 0 ? (
          <div className="rounded-lg border border-line-hairline bg-surface px-4 py-8 text-center">
            <p className="type-table text-fg-secondary">{t('nav.commandPaletteEmpty')}</p>
          </div>
        ) : (
          <div className="flex flex-col gap-3">
            {grouped.map(([groupName, groupItems]) => (
              <div key={groupName} className="flex flex-col gap-1">
                <span className="type-header px-2 text-fg-muted">{groupName}</span>
                {groupItems.map(({ entry, flatIndex }) => {
                  const isActive = flatIndex === safeIndex;
                  return (
                    <button
                      key={entry.id}
                      id={`cmd-opt-${entry.id}`}
                      type="button"
                      role="option"
                      aria-selected={isActive}
                      onMouseEnter={() => setActiveIndex(flatIndex)}
                      onClick={() => executeEntry(entry)}
                      className={cn(
                        'waygate-touch-target flex min-h-10 w-full items-center justify-between gap-3 rounded-md border px-3 py-2 text-left transition-[background-color,border-color,color] duration-100 ease-out',
                        isActive
                          ? 'border-accent-signal/25 bg-accent-tint text-fg'
                          : 'border-transparent text-fg-secondary hover:bg-elevated-hover hover:text-fg',
                      )}
                    >
                      <div className="flex min-w-0 items-center gap-2.5">
                        <span className="shrink-0 text-accent-signal" aria-hidden="true">
                          {entry.isQuickAction ? (
                            <Plus size={14} />
                          ) : (
                            <NavIcon id={entry.iconId ?? 'overview'} size={14} />
                          )}
                        </span>
                        <span className="type-table truncate text-fg">{entry.label}</span>
                      </div>
                      {entry.subtitle ? (
                        <span
                          className={cn(
                            'type-meta truncate',
                            isActive ? 'text-fg-secondary' : 'text-fg-muted',
                          )}
                        >
                          {entry.subtitle}
                        </span>
                      ) : null}
                    </button>
                  );
                })}
              </div>
            ))}
            {truncatedEntityCount > 0 ? (
              <p className="type-meta px-2 pt-1 text-fg-muted">
                {plural(truncatedEntityCount, {
                  one: t('nav.commandPaletteTruncatedOne'),
                  few: t('nav.commandPaletteTruncatedFew'),
                  many: t('nav.commandPaletteTruncated'),
                  other: t('nav.commandPaletteTruncated'),
                })}
              </p>
            ) : null}
          </div>
        )}
      </div>
    </div>
  );
}

function CommandPaletteWithEntities(props: CommandPaletteProps) {
  const [query, setQuery] = useState('');
  const [prevOpen, setPrevOpen] = useState(props.open);
  if (props.open !== prevOpen) {
    setPrevOpen(props.open);
    if (props.open) {
      setQuery('');
    }
  }
  const selfFetch = useCommandPaletteEntities({
    enabled: props.open && props.entities === undefined,
    query,
    firingAlerts: props.firingAlerts,
  });
  return (
    <CommandPaletteDialog
      {...props}
      entities={props.entities ?? selfFetch.entities}
      loading={props.loading ?? (props.entities === undefined ? selfFetch.loading : false)}
      queryValue={query}
      onQueryValueChange={setQuery}
    />
  );
}

function CommandPaletteDialog({
  open,
  onOpenChange,
  adminRole,
  entities,
  quickActions,
  loading,
  pendingChangesCount,
  onApplyPendingChanges,
  registerShortcut = true,
  queryValue,
  onQueryValueChange,
}: CommandPaletteProps & {
  queryValue?: string;
  onQueryValueChange?: (q: string) => void;
}) {
  const { t } = useI18n();
  const [sessionKey, setSessionKey] = useState(0);
  const [prevOpen, setPrevOpen] = useState(open);
  if (open !== prevOpen) {
    setPrevOpen(open);
    if (open) {
      setSessionKey((k) => k + 1);
    }
  }
  useCommandPaletteShortcut(open, onOpenChange, registerShortcut);

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      hideHeader
      size="md"
      title={t('nav.commandPaletteTitle')}
      description={t('nav.commandPaletteDesc')}
      bodyClassName="p-0"
      className="top-[12vh] translate-y-0"
    >
      <CommandPaletteBody
        key={sessionKey}
        onOpenChange={onOpenChange}
        adminRole={adminRole}
        entities={entities}
        quickActions={quickActions}
        loading={loading}
        pendingChangesCount={pendingChangesCount}
        onApplyPendingChanges={onApplyPendingChanges}
        queryValue={queryValue}
        onQueryValueChange={onQueryValueChange}
      />
    </Dialog>
  );
}

export function CommandPalette(props: CommandPaletteProps) {
  const queryClient = useContext(QueryClientContext);
  if (queryClient && props.entities === undefined) {
    return <CommandPaletteWithEntities {...props} />;
  }
  return <CommandPaletteDialog {...props} />;
}

export default CommandPalette;
