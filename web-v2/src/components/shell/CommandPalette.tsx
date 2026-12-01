import { useEffect, useMemo, useRef, useState } from 'react';
import { Dialog } from 'radix-ui';
import { useNavigate } from 'react-router-dom';
import { cn } from '../../lib/cn';
import { Plus, Probe, Search } from '../icons';
import { CloseButton } from '../ui/Button';
import { NAV_ITEMS } from './navConfig';

export interface CommandPaletteEntity {
  id: string;
  group: 'Nodes' | 'Gateways' | 'Chains' | 'Users' | 'Subscriptions' | 'Alerts';
  title: string;
  subtitle?: string;
  to: string;
}

export interface CommandPaletteAction {
  id: string;
  label: string;
  subtitle?: string;
  onSelect: () => void;
}

export interface CommandPaletteProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  entities?: CommandPaletteEntity[];
  quickActions?: CommandPaletteAction[];
  loading?: boolean;
}

const MAX_ENTITY_RESULTS = 40;

interface PaletteEntry {
  id: string;
  group: string;
  label: string;
  subtitle?: string;
  onSelect: () => void;
}

function CommandPaletteBody({
  onOpenChange,
  entities = [],
  quickActions,
  loading = false,
}: Omit<CommandPaletteProps, 'open'>) {
  const navigate = useNavigate();
  const [query, setQuery] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const { entries, truncatedEntityCount } = useMemo(() => {
    const needle = query.trim().toLowerCase();

    const defaultActions: CommandPaletteAction[] = quickActions ?? [
      {
        id: 'action-add-node',
        label: '+ Add Node',
        subtitle: 'Onboard Xray or HAProxy node',
        onSelect: () => navigate('/nodes?action=new'),
      },
      {
        id: 'action-create-chain',
        label: '+ Create Chain',
        subtitle: 'Open Transit Patchbay builder',
        onSelect: () => navigate('/chains/new'),
      },
      {
        id: 'action-run-ip-checks',
        label: 'Run IP Checks',
        subtitle: 'Inspect IP health & rotations',
        onSelect: () => navigate('/ip-lifecycle'),
      },
    ];

    const navEntries: PaletteEntry[] = [
      ...NAV_ITEMS.map((item) => ({
        id: `nav-${item.id}`,
        group: 'Navigation',
        label: item.label,
        subtitle: item.sectionLabel,
        onSelect: () => navigate(item.to),
      })),
      {
        id: 'nav-subscriptions',
        group: 'Navigation',
        label: 'Subscriptions & Delivery',
        subtitle: 'Users · Subscriptions',
        onSelect: () => navigate('/subscriptions'),
      },
      {
        id: 'nav-chains-new',
        group: 'Navigation',
        label: 'Create Chain',
        subtitle: 'Chains · Create Chain',
        onSelect: () => navigate('/chains/new'),
      },
    ];

    const actionEntries: PaletteEntry[] = defaultActions.map((act) => ({
      id: act.id,
      group: 'Quick Actions',
      label: act.label,
      subtitle: act.subtitle,
      onSelect: act.onSelect,
    }));

    const entityEntries: PaletteEntry[] = entities.map((ent) => ({
      id: `entity-${ent.id}`,
      group: ent.group,
      label: ent.title,
      subtitle: ent.subtitle,
      onSelect: () => navigate(ent.to),
    }));

    const matchesNeedle = (entry: PaletteEntry) =>
      !needle ||
      entry.label.toLowerCase().includes(needle) ||
      (entry.subtitle?.toLowerCase().includes(needle) ?? false) ||
      entry.group.toLowerCase().includes(needle);

    const matchedNavAndActions = [...navEntries, ...actionEntries].filter(matchesNeedle);
    const matchedEntities = entityEntries.filter(matchesNeedle);
    const cappedEntities = matchedEntities.slice(0, MAX_ENTITY_RESULTS);

    return {
      entries: [...matchedNavAndActions, ...cappedEntities],
      truncatedEntityCount: Math.max(0, matchedEntities.length - cappedEntities.length),
    };
  }, [query, entities, quickActions, navigate]);

  const safeIndex = entries.length === 0 ? -1 : Math.min(activeIndex, entries.length - 1);
  const activeEntry = safeIndex >= 0 ? entries[safeIndex] : undefined;

  const executeEntry = (entry: PaletteEntry) => {
    onOpenChange(false);
    entry.onSelect();
  };

  const handleKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (entries.length === 0) return;
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      setActiveIndex((prev) => (prev + 1) % entries.length);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      setActiveIndex((prev) => (prev - 1 + entries.length) % entries.length);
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
    <>
      <Dialog.Overlay className="fixed inset-0 z-50 bg-[rgba(4,4,8,0.72)] backdrop-blur-[2px]" />
      <Dialog.Content
        aria-label="Command palette and search"
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          inputRef.current?.focus();
        }}
        className="fixed top-[12vh] left-1/2 z-50 flex w-[calc(100vw-24px)] max-w-[560px] -translate-x-1/2 flex-col overflow-hidden rounded-[20px] border border-white/14 bg-[#171721] shadow-[0_16px_40px_rgba(0,0,0,0.68)] overscroll-contain focus-visible:outline-none"
      >
        <Dialog.Title className="sr-only">Command palette and search</Dialog.Title>
        <Dialog.Description className="sr-only">
          Search navigation routes, quick actions, nodes, gateways, chains, users, subscriptions, and alerts.
        </Dialog.Description>

        <div className="flex items-center gap-2 border-b border-white/8 bg-[#0D0D14] px-4 py-3">
          <Search size={16} className="shrink-0 text-[#A0A4B8]" />
          <input
            ref={inputRef}
            type="text"
            role="combobox"
            aria-expanded={true}
            aria-controls="command-palette-listbox"
            aria-activedescendant={activeEntry ? `cmd-opt-${activeEntry.id}` : undefined}
            aria-label="Search routes, commands, or cluster entities"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setActiveIndex(0);
            }}
            onKeyDown={handleKeyDown}
            placeholder="Search nodes, chains, routes, or actions…"
            spellCheck={false}
            className="min-w-0 flex-1 bg-transparent text-[0.9375rem] text-[#F8FAFC] placeholder:text-[#8B8FA3] focus-visible:outline-none"
          />
          <CloseButton aria-label="Close command palette" onClick={() => onOpenChange(false)} />
        </div>

        <div
          id="command-palette-listbox"
          role="listbox"
          aria-busy={loading ? true : undefined}
          aria-label="Command palette results"
          className="max-h-[380px] overflow-y-auto p-3"
        >
          {loading ? (
            <div
              role="status"
              className="mb-2.5 flex items-center gap-2 rounded-[10px] border border-white/8 bg-[#0D0D14] px-3 py-2 text-[0.75rem] text-[#A0A4B8]"
            >
              <span className="size-2 shrink-0 animate-pulse rounded-full bg-[#9D86FF]" aria-hidden="true" />
              <span>Loading cluster entities…</span>
            </div>
          ) : null}
          {grouped.length === 0 ? (
            <div className="rounded-[12px] border border-white/6 bg-[#0D0D14] px-4 py-8 text-center">
              <p className="type-table text-[#A0A4B8]">No matching routes, commands, or entities</p>
            </div>
          ) : (
            <div className="flex flex-col gap-3">
              {grouped.map(([groupName, groupItems]) => (
                <div key={groupName} className="flex flex-col gap-1">
                  <span className="type-header px-2 text-[#8B8FA3]">{groupName}</span>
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
                          'flex w-full items-center justify-between gap-3 rounded-[12px] px-3 py-2 text-left transition-[background-color,color] duration-100 ease-out',
                          isActive
                            ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                            : 'border border-transparent text-[#A0A4B8] hover:bg-[#1F1F2D] hover:text-[#F8FAFC]',
                        )}
                      >
                        <div className="flex min-w-0 items-center gap-2.5">
                          <span className="shrink-0 text-[#9D86FF]" aria-hidden="true">
                            {groupName === 'Quick Actions' ? <Plus size={14} /> : <Probe size={14} />}
                          </span>
                          <span className="type-table truncate text-[#F8FAFC]">{entry.label}</span>
                        </div>
                        {entry.subtitle ? (
                          <span className="type-mono-sm truncate text-[#8B8FA3]">{entry.subtitle}</span>
                        ) : null}
                      </button>
                    );
                  })}
                </div>
              ))}
              {truncatedEntityCount > 0 ? (
                <p className="type-meta px-2 pt-1 text-[#8B8FA3]">
                  +{truncatedEntityCount} more cluster entities hidden — type to narrow search
                </p>
              ) : null}
            </div>
          )}
        </div>
      </Dialog.Content>
    </>
  );
}

export function CommandPalette({ open, onOpenChange, entities, quickActions, loading }: CommandPaletteProps) {
  useEffect(() => {
    const handleGlobalKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        const target = event.target as HTMLElement | null;
        const isEditable =
          target &&
          (target.tagName === 'INPUT' ||
            target.tagName === 'TEXTAREA' ||
            target.tagName === 'SELECT' ||
            target.isContentEditable);

        if (isEditable && !open) {
          return;
        }
        event.preventDefault();
        onOpenChange(!open);
      }
    };

    window.addEventListener('keydown', handleGlobalKey);
    return () => window.removeEventListener('keydown', handleGlobalKey);
  }, [open, onOpenChange]);

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        {open ? (
          <CommandPaletteBody
            onOpenChange={onOpenChange}
            entities={entities}
            quickActions={quickActions}
            loading={loading}
          />
        ) : null}
      </Dialog.Portal>
    </Dialog.Root>
  );
}
