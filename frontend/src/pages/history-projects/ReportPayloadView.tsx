import React, { useState } from 'react';
import { ChevronDown, ChevronRight, Clapperboard, Code2, Sparkles, Users } from 'lucide-react';
import type { HistoryReportPayload } from './types';

interface ReportPayloadViewProps {
  summary?: string;
  payload: HistoryReportPayload;
}

export const ReportPayloadView: React.FC<ReportPayloadViewProps> = ({ summary, payload }) => {
  const [showRawJson, setShowRawJson] = useState(false);

  return (
    <div className="space-y-4">
      {summary && (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5 text-xs leading-relaxed text-[var(--text-secondary)]">
          {summary}
        </div>
      )}

      {payload.director_thinking && (
        <section className="space-y-2">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
            <Sparkles className="h-4 w-4 text-[var(--accent)]" />
            <span>导演思维拆解</span>
          </div>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {Object.entries(payload.director_thinking).map(([k, v]) => (
              <div key={k} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3">
                <div className="font-mono text-[11px] text-[var(--text-muted)]">{k}</div>
                <div className="mt-1 text-xs leading-relaxed text-[var(--text-primary)]">
                  {typeof v === 'string' ? v : JSON.stringify(v)}
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      {payload.character_bible && payload.character_bible.length > 0 && (
        <section className="space-y-2">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
            <Users className="h-4 w-4 text-[var(--avatar-accent)]" />
            <span>角色圣经与三视图提示词 ({payload.character_bible.length})</span>
          </div>
          <div className="space-y-2">
            {payload.character_bible.map((ch, idx) => (
              <div key={`${ch.name}-${idx}`} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 text-xs">
                <div className="font-semibold text-[var(--text-primary)]">
                  {ch.name} {ch.role && <span className="font-normal text-[var(--text-muted)]">· {ch.role}</span>}
                </div>
                {ch.appearance && <p className="mt-1 text-[var(--text-secondary)]">{ch.appearance}</p>}
                <div className="mt-2 space-y-1 text-[11px] text-[var(--text-muted)]">
                  {ch.front_prompt && <div>正面：{ch.front_prompt}</div>}
                  {ch.side_prompt && <div>侧面：{ch.side_prompt}</div>}
                  {ch.back_prompt && <div>背面：{ch.back_prompt}</div>}
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      {payload.storyboard && payload.storyboard.length > 0 && (
        <section className="space-y-2">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
            <Clapperboard className="h-4 w-4 text-[var(--accent)]" />
            <span>逐镜分镜还原 ({payload.storyboard.length} 镜)</span>
          </div>
          <div className="space-y-2">
            {payload.storyboard.map((shot, idx) => (
              <div key={idx} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 text-xs">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="font-semibold text-[var(--text-primary)]">
                    镜头 #{shot.shot_no ?? idx + 1} · {shot.camera || '标准机位'}
                  </span>
                  <span className="font-mono text-[11px] text-[var(--accent)]">{shot.time_range || '--'}</span>
                </div>
                {shot.visual && <p className="mt-1.5 text-[var(--text-secondary)]">{shot.visual}</p>}
                {shot.dialogue && <p className="mt-1 text-[var(--text-primary)]">台词：{shot.dialogue}</p>}
                {shot.prompt_en && (
                  <p className="mt-1.5 rounded-lg bg-[var(--bg-surface)] px-2.5 py-1.5 font-mono text-[11px] text-[var(--text-muted)]">
                    {shot.prompt_en}
                  </p>
                )}
              </div>
            ))}
          </div>
        </section>
      )}

      {payload.analysis_summary && (
        <section className="space-y-2">
          <div className="text-xs font-semibold text-[var(--text-primary)]">视频分析结构化指标</div>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
            {Object.entries(payload.analysis_summary).map(([k, v]) => (
              <div key={k} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-2.5">
                <div className="font-mono text-[10px] text-[var(--text-muted)]">{k}</div>
                <div className="mt-0.5 text-xs font-semibold text-[var(--text-primary)]">{String(v)}</div>
              </div>
            ))}
          </div>
        </section>
      )}

      {payload.extracted_prompts && payload.extracted_prompts.length > 0 && (
        <section className="space-y-2">
          <div className="text-xs font-semibold text-[var(--text-primary)]">提取提示词条目</div>
          {payload.extracted_prompts.map((p, idx) => (
            <div key={idx} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 text-xs">
              {p.title && <div className="font-semibold text-[var(--text-primary)]">{p.title}</div>}
              {p.prompt_zh && <p className="mt-1 text-[var(--text-secondary)]">{p.prompt_zh}</p>}
              {p.prompt_en && <p className="mt-1 font-mono text-[11px] text-[var(--text-muted)]">{p.prompt_en}</p>}
            </div>
          ))}
        </section>
      )}

      <div className="border-t border-[var(--border-subtle)] pt-3">
        <button
          type="button"
          onClick={() => setShowRawJson((prev) => !prev)}
          className="inline-flex items-center gap-1.5 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
        >
          {showRawJson ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
          <Code2 className="h-3.5 w-3.5" />
          <span>{showRawJson ? '收起原始 JSON 数据' : '展开原始 JSON 数据'}</span>
        </button>
        {showRawJson && (
          <pre className="mt-2.5 max-h-72 overflow-auto rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 font-mono text-[11px] leading-relaxed text-[var(--text-secondary)]">
            {JSON.stringify(payload, null, 2)}
          </pre>
        )}
      </div>
    </div>
  );
};
