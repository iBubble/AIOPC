import React, { useState } from 'react';
import { ChevronDown, ChevronRight, Clapperboard, Code2, Sparkles, Users, Volume2 } from 'lucide-react';
import type { HistoryReportPayload } from './types';

interface ReportPayloadViewProps {
  summary?: string;
  payload: HistoryReportPayload;
}

const THINKING_LABEL: Record<string, string> = {
  core_conflict: '核心冲突',
  golden_hook: '前 3 秒黄金钩子',
  emotion_curve: '情绪曲线',
  pacing_notes: '节奏与剪辑要点',
};

export const ReportPayloadView: React.FC<ReportPayloadViewProps> = ({ summary, payload }) => {
  const [showRawJson, setShowRawJson] = useState(false);

  return (
    <div className="space-y-4">
      {summary && (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5 text-xs leading-relaxed text-[var(--text-secondary)]">
          {summary}
        </div>
      )}

      {payload.director_thinking && Object.keys(payload.director_thinking).length > 0 && (
        <section className="space-y-2">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
            <Sparkles className="h-4 w-4 text-[var(--accent)]" />
            <span>导演思维与情绪曲线拆解</span>
          </div>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {Object.entries(payload.director_thinking).map(([k, v]) => {
              if (v === null || v === undefined || v === '') return null;
              const label = THINKING_LABEL[k] || k;
              const isCurveArr = Array.isArray(v);
              return (
                <div
                  key={k}
                  className={`rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 ${
                    isCurveArr ? 'sm:col-span-2' : ''
                  }`}
                >
                  <div className="text-[11px] font-medium text-[var(--text-muted)]">{label}</div>
                  {isCurveArr ? (
                    <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
                      {v.map((step, i) => (
                        <React.Fragment key={i}>
                          <span className="rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                            {String(step)}
                          </span>
                          {i < v.length - 1 && <span className="text-[11px] text-[var(--text-muted)]">→</span>}
                        </React.Fragment>
                      ))}
                    </div>
                  ) : (
                    <div className="mt-1 text-xs leading-relaxed text-[var(--text-primary)]">
                      {typeof v === 'string' ? v : JSON.stringify(v)}
                    </div>
                  )}
                </div>
              );
            })}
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
            {payload.character_bible.map((ch, idx) => {
              const overall = ch.overall_prompt || ch.appearance || '';
              const front = ch.front_view_prompt || ch.front_prompt || '';
              const side = ch.side_view_prompt || ch.side_prompt || '';
              const back = ch.back_view_prompt || ch.back_prompt || '';
              return (
                <div key={`${ch.name}-${idx}`} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 text-xs">
                  <div className="font-semibold text-[var(--text-primary)]">
                    {ch.name} {ch.role && <span className="font-normal text-[var(--text-muted)]">· {ch.role}</span>}
                  </div>
                  {overall && <p className="mt-1 text-[var(--text-secondary)]">{overall}</p>}
                  {(front || side || back) && (
                    <div className="mt-2 space-y-1 text-[11px] text-[var(--text-muted)]">
                      {front && <div><span className="font-medium text-[var(--text-secondary)]">正面视图：</span>{front}</div>}
                      {side && <div><span className="font-medium text-[var(--text-secondary)]">侧面视图：</span>{side}</div>}
                      {back && <div><span className="font-medium text-[var(--text-secondary)]">背面视图：</span>{back}</div>}
                    </div>
                  )}
                </div>
              );
            })}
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
            {payload.storyboard.map((shot, idx) => {
              const camText = [shot.shot_size, shot.camera_move || shot.camera].filter(Boolean).join(' · ') || '标准机位';
              const visualText = shot.action || shot.visual || '';
              const promptText = shot.h3_prompt || shot.prompt_en || '';
              const timeLabel = shot.time_range || (shot.duration_sec ? `${shot.duration_sec}s` : '--');
              return (
                <div key={idx} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 text-xs">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="font-semibold text-[var(--text-primary)]">
                      镜头 #{shot.shot_no ?? idx + 1} · {camText}
                    </span>
                    <span className="font-mono text-[11px] text-[var(--accent)]">{timeLabel}</span>
                  </div>
                  {visualText && <p className="mt-1.5 text-[var(--text-secondary)]">{visualText}</p>}
                  {shot.dialogue && <p className="mt-1 text-[var(--text-primary)]">台词：{shot.dialogue}</p>}
                  {shot.sound && (
                    <p className="mt-1 inline-flex items-center gap-1 text-[11px] text-[var(--text-muted)]">
                      <Volume2 className="h-3 w-3" />音效：{shot.sound}
                    </p>
                  )}
                  {promptText && (
                    <p className="mt-1.5 rounded-lg bg-[var(--bg-surface)] px-2.5 py-1.5 font-mono text-[11px] text-[var(--text-muted)]">
                      {promptText}
                    </p>
                  )}
                </div>
              );
            })}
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
