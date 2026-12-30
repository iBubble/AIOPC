import React, { useEffect, useState } from 'react';
import { Hash, X } from 'lucide-react';

interface ShortOpsTagEditorProps {
  tags: string[];
  onChangeTags: (next: string[]) => void;
}

/** 从空格、中文/英文逗号、分号或 # 分隔文本中自动解析去重标签 */
export function parseShortOpsTags(raw: string): string[] {
  const parts = raw
    .split(/[\s,，;；#]+/)
    .map((s) => s.trim())
    .filter(Boolean);
  const out: string[] = [];
  for (const item of parts) {
    const clean = item.slice(0, 80);
    if (clean && !out.includes(clean)) out.push(clean);
    if (out.length >= 20) break;
  }
  return out;
}

/** 短视频话题标签编辑器：支持按空格/逗号/# 自动解析并实时计数 */
export const ShortOpsTagEditor: React.FC<ShortOpsTagEditorProps> = ({ tags, onChangeTags }) => {
  const [rawText, setRawText] = useState(() => tags.join(' '));

  useEffect(() => {
    const parsedFromText = parseShortOpsTags(rawText);
    if (parsedFromText.join('|') !== tags.join('|')) {
      setRawText(tags.join(' '));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tags]);

  const handleInputChange = (nextRaw: string) => {
    setRawText(nextRaw);
    onChangeTags(parseShortOpsTags(nextRaw));
  };

  const handleRemove = (target: string) => {
    const next = tags.filter((t) => t !== target);
    setRawText(next.join(' '));
    onChangeTags(next);
  };

  return (
    <div>
      <div className="mb-1.5 flex items-center justify-between gap-2 text-xs">
        <label htmlFor="svo-tags-input" className="inline-flex items-center gap-1 font-medium text-[var(--text-secondary)]">
          <Hash className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span>发布标签（Hashtags）</span>
        </label>
        <span className="font-mono text-[11px] text-[var(--accent)]">
          {tags.length} 个标签 · 空格 / 逗号 / # 自动解析
        </span>
      </div>

      <input
        id="svo-tags-input"
        type="text"
        value={rawText}
        onChange={(e) => handleInputChange(e.target.value)}
        placeholder="输入或粘贴标签，如：#AI工具，效率提升 短视频运营"
        className="studio-input w-full rounded-xl px-3 py-2 text-xs"
      />

      {tags.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-1.5">
          {tags.map((tag) => (
            <span
              key={tag}
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-xs text-[var(--accent)]"
            >
              <span>#{tag}</span>
              <button
                type="button"
                onClick={() => handleRemove(tag)}
                aria-label={`移除标签 ${tag}`}
                className="hover:text-[var(--status-err)]"
              >
                <X className="h-3 w-3" />
              </button>
            </span>
          ))}
        </div>
      )}
    </div>
  );
};
