import React, { useState } from 'react';
import { Sparkles } from 'lucide-react';
import type { PromptCraftDomain, PromptCraftItem } from '@/lib/promptCraftApi';
import { PromptCraftPickerModal } from './PromptCraftPickerModal';

interface PromptCraftTriggerButtonProps {
  label?: string;
  title?: string;
  defaultDomain?: PromptCraftDomain | 'all';
  moduleFilter?: string;
  className?: string;
  onInsert: (text: string, items: PromptCraftItem[]) => void;
}

/** 紧凑型技法插片触发器：在固定高度输入框旁挂载，点开独立模态框挑选表情/运镜/弧线/风格 */
export const PromptCraftTriggerButton: React.FC<PromptCraftTriggerButtonProps> = ({
  label = '表演与运镜技法',
  title,
  defaultDomain = 'all',
  moduleFilter,
  className = '',
  onInsert,
}) => {
  const [open, setOpen] = useState(false);

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className={`inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)] transition-opacity hover:opacity-90 ${className}`}
      >
        <Sparkles className="h-3 w-3 shrink-0" />
        <span>{label}</span>
      </button>
      <PromptCraftPickerModal
        open={open}
        title={title}
        defaultDomain={defaultDomain}
        moduleFilter={moduleFilter}
        onClose={() => setOpen(false)}
        onInsert={onInsert}
      />
    </>
  );
};
