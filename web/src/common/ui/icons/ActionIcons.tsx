import {
  Activity,
  ArrowUpDown as LucideArrowUpDown,
  ArrowUpRight as LucideArrowUpRight,
  Check as LucideCheck,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronUp,
  Code2 as LucideCode,
  Copy as LucideCopy,
  Download as LucideDownload,
  Ellipsis,
  EllipsisVertical,
  ExternalLink as LucideExternalLink,
  Eye,
  EyeOff as LucideEyeOff,
  FlipVertical2 as LucideMirror,
  Globe as LucideGlobe,
  KeyRound,
  Lock as LucideLock,
  Menu as LucideMenu,
  Moon as LucideMoon,
  PanelLeft as LucidePanelLeft,
  Pause,
  Pencil as LucidePencil,
  Play,
  Plus as LucidePlus,
  QrCode as LucideQrCode,
  RefreshCw,
  RotateCcw,
  Search as LucideSearch,
  Server as LucideServer,
  SlidersHorizontal as LucideSliders,
  SquareTerminal,
  Star as LucideStar,
  Sun as LucideSun,
  Trash2 as LucideTrash,
  X,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { getIconA11yProps } from './types';
import type { IconProps } from './types';

function renderActionIcon(
  IconComponent: LucideIcon,
  { size = 16, strokeWidth = 1.75, title, ...rest }: IconProps,
) {
  const a11y = getIconA11yProps({ ...rest, title });
  return (
    <IconComponent size={size} strokeWidth={strokeWidth} {...a11y} {...rest}>
      {title ? <title>{title}</title> : null}
    </IconComponent>
  );
}

export function Lock(props: IconProps) {
  return renderActionIcon(LucideLock, props);
}

export function Key(props: IconProps) {
  return renderActionIcon(KeyRound, props);
}

export function Copy(props: IconProps) {
  return renderActionIcon(LucideCopy, props);
}

export function EyeOpen(props: IconProps) {
  return renderActionIcon(Eye, props);
}

export function EyeOff(props: IconProps) {
  return renderActionIcon(LucideEyeOff, props);
}

export function Refresh(props: IconProps) {
  return renderActionIcon(RefreshCw, props);
}

export function Probe(props: IconProps) {
  return renderActionIcon(Activity, props);
}

export function Rollback(props: IconProps) {
  return renderActionIcon(RotateCcw, props);
}

export function Terminal(props: IconProps) {
  return renderActionIcon(SquareTerminal, props);
}

export function ExternalLink(props: IconProps) {
  return renderActionIcon(LucideExternalLink, props);
}

export function Menu(props: IconProps) {
  return renderActionIcon(LucideMenu, props);
}

export function MoreHorizontal(props: IconProps) {
  return renderActionIcon(Ellipsis, props);
}

export function MoreVertical(props: IconProps) {
  return renderActionIcon(EllipsisVertical, props);
}

export function PauseIcon(props: IconProps) {
  return renderActionIcon(Pause, props);
}

export function PlayIcon({ fill = 'currentColor', ...props }: IconProps) {
  return renderActionIcon(Play, { fill, ...props });
}

export interface ChevronProps extends IconProps {
  direction?: 'down' | 'right' | 'up' | 'left';
}

const CHEVRON_BY_DIRECTION: Record<NonNullable<ChevronProps['direction']>, LucideIcon> = {
  down: ChevronDown,
  up: ChevronUp,
  left: ChevronLeft,
  right: ChevronRight,
};

export function Chevron({ direction = 'down', ...props }: ChevronProps) {
  return renderActionIcon(CHEVRON_BY_DIRECTION[direction], props);
}

export function CloseIcon(props: IconProps) {
  return renderActionIcon(X, props);
}

export function Plus(props: IconProps) {
  return renderActionIcon(LucidePlus, props);
}

export function ArrowUpDown(props: IconProps) {
  return renderActionIcon(LucideArrowUpDown, props);
}

export function ArrowUpRight(props: IconProps) {
  return renderActionIcon(LucideArrowUpRight, props);
}

export function Search(props: IconProps) {
  return renderActionIcon(LucideSearch, props);
}

export function Check(props: IconProps) {
  return renderActionIcon(LucideCheck, props);
}

export function PanelLeft(props: IconProps) {
  return renderActionIcon(LucidePanelLeft, props);
}

export function Download(props: IconProps) {
  return renderActionIcon(LucideDownload, props);
}

export function Globe(props: IconProps) {
  return renderActionIcon(LucideGlobe, props);
}

export function Trash(props: IconProps) {
  return renderActionIcon(LucideTrash, props);
}

export function Star(props: IconProps) {
  return renderActionIcon(LucideStar, props);
}

export function Mirror(props: IconProps) {
  return renderActionIcon(LucideMirror, props);
}

export function EditIcon(props: IconProps) {
  return renderActionIcon(LucidePencil, props);
}

export function CodeIcon(props: IconProps) {
  return renderActionIcon(LucideCode, props);
}

export function ServerIcon(props: IconProps) {
  return renderActionIcon(LucideServer, props);
}

export function SlidersIcon(props: IconProps) {
  return renderActionIcon(LucideSliders, props);
}

export function SunIcon(props: IconProps) {
  return renderActionIcon(LucideSun, props);
}

export function MoonIcon(props: IconProps) {
  return renderActionIcon(LucideMoon, props);
}

export function QrCodeIcon(props: IconProps) {
  return renderActionIcon(LucideQrCode, props);
}
