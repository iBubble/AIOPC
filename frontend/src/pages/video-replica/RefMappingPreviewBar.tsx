import React from 'react';
import { ArrowRightLeft, Layers, Sparkles } from 'lucide-react';
import type { ReferenceMappingItem } from './refMappingUtils';

interface RefMappingPreviewBarProps {
  mappings: ReferenceMappingItem[];
  promptNormalized: string;
  loraId?: string;
  onInsertNormalizedPrefix?: () => void;
}

/**
 * 规范化 <Picture i><Video 1> 参考映射预览条（严格对齐 SRVOR :29102 Ref2VA 协议）
 */
export const RefMappingPreviewBar: React.FC<RefMappingPreviewBarProps> = ({
  mappings,
  promptNormalized,
  loraId,
  onInsertNormalizedPrefix,
}) => (
  <div className="rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] p-3 space-y-2 text-xs">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex items-center gap-1.5 font-semibold text-[var(--accent)]">
        <ArrowRightLeft className="h-3.5 w-3.5" />
        <span>:29102 Ref2VA 参考映射规范（&lt;Picture i&gt;&lt;Video 1&gt;）</span>
      </div>
      {onInsertNormalizedPrefix && mappings.length > 0 && (
        <button
          type="button"
          onClick={onInsertNormalizedPrefix}
          className="inline-flex items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--bg-surface)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)] hover:opacity-90"
        >
          <Sparkles className="h-3 w-3" />
          <span>插入映射前缀</span>
        </button>
      )}
    </div>

    <div className="flex flex-wrap gap-1.5">
      {mappings.length === 0 ? (
        <span className="text-[11px] text-[var(--text-muted)]">
          选择 @角色 与 @白模/源视频后自动生成 &lt;Picture 1&gt;&lt;Video 1&gt; 映射
        </span>
      ) : (
        mappings.map((m) => (
          <span
            key={`${m.placeholder}-${m.id}`}
            className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[11px]"
          >
            <code className="font-mono font-semibold text-[var(--accent)]">{m.placeholder}</code>
            <span className="text-[var(--text-muted)]">←</span>
            <span className="max-w-[150px] truncate text-[var(--text-primary)]">{m.label}</span>
          </span>
        ))
      )}
      {loraId && (
        <span className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] text-[var(--status-ok)]">
          <Layers className="h-3 w-3" />
          <span>单 LoRA: {loraId}</span>
        </span>
      )}
    </div>

    {promptNormalized && (
      <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] px-2.5 py-1.5 font-mono text-[11px] leading-relaxed text-[var(--text-secondary)] break-words">
        规范提示词：{promptNormalized}
      </div>
    )}
  </div>
);
