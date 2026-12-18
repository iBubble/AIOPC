import {
  Activity,
  AudioLines,
  BookMarked,
  Bot,
  Clapperboard,
  Coins,
  CopyCheck,
  Cpu,
  Crown,
  Database,
  Film,
  FolderKanban,
  History,
  Image,
  KeyRound,
  LayoutDashboard,
  MessageSquareText,
  Music2,
  Orbit,
  ScanSearch,
  Scissors,
  ScrollText,
  Settings,
  Shield,
  ShieldCheck,
  Sliders,
  Sparkles,
  Ticket,
  Tv,
  UserCog,
  UserRound,
  Users,
  Video,
  type LucideIcon,
} from 'lucide-react';

export type ModuleIconName =
  | 'Bot'
  | 'Clapperboard'
  | 'BookMarked'
  | 'Image'
  | 'Video'
  | 'Orbit'
  | 'Sparkles'
  | 'UserRound'
  | 'Music2'
  | 'AudioLines'
  | 'Scissors'
  | 'ScanSearch'
  | 'CopyCheck'
  | 'Tv'
  | 'MessageSquareText'
  | 'Users'
  | 'FolderKanban'
  | 'History'
  | 'KeyRound'
  | 'Activity'
  | 'Crown'
  | 'Film'
  | 'Shield'
  | 'ShieldCheck'
  | 'Coins'
  | 'Settings'
  | 'Sliders'
  | 'Cpu'
  | 'Database'
  | 'LayoutDashboard'
  | 'Ticket'
  | 'ScrollText'
  | 'UserCog';

export const MODULE_ICON_MAP: Record<ModuleIconName, LucideIcon> = {
  Bot,
  Clapperboard,
  BookMarked,
  Image,
  Video,
  Orbit,
  Sparkles,
  UserRound,
  Music2,
  AudioLines,
  Scissors,
  ScanSearch,
  CopyCheck,
  Tv,
  MessageSquareText,
  Users,
  FolderKanban,
  History,
  KeyRound,
  Activity,
  Crown,
  Film,
  Shield,
  ShieldCheck,
  Coins,
  Settings,
  Sliders,
  Cpu,
  Database,
  LayoutDashboard,
  Ticket,
  ScrollText,
  UserCog,
};

export function getModuleIcon(name: ModuleIconName): LucideIcon {
  return MODULE_ICON_MAP[name] ?? Sparkles;
}
