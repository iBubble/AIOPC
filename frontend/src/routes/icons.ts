import {
  Activity,
  AudioLines,
  BookMarked,
  Bot,
  Clapperboard,
  CopyCheck,
  Crown,
  Film,
  FolderKanban,
  History,
  Image,
  KeyRound,
  MessageSquareText,
  Music2,
  Orbit,
  ScanSearch,
  Scissors,
  Sparkles,
  Tv,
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
  | 'Film';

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
};

export function getModuleIcon(name: ModuleIconName): LucideIcon {
  return MODULE_ICON_MAP[name] ?? Sparkles;
}
