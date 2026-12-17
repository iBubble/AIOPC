import React, { useState } from 'react';
import { ArrowRight, Check, Loader2, Sparkles, Wand2, X } from 'lucide-react';
import { api } from '@/lib/api';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { LongWriteSegment } from './types';

interface AiWriteDrawerProps {
  mode: 'single' | 'long' | null;
  onClose: () => void;
  onApplySingle: (prompt: string) => void;
  onSendLongToDirector: (segments: LongWriteSegment[], title: string) => void;
}

/** 快捷抽屉：① 单段 AI 写作（一键回填） ② 长视频 1-3 段拆解（10s/20s 一键送入导演台） */
export const AiWriteDrawer: React.FC<AiWriteDrawerProps> = ({
  mode,
  onClose,
  onApplySingle,
  onSendLongToDirector,
}) => {
  const [idea, setIdea] = useState('');
  const [style, setStyle] = useState('电影写实商业广告');
  const [targetDuration, setTargetDuration] = useState<10 | 20 | 30>(20);
  const [segmentCount, setSegmentCount] = useState<1 | 2 | 3>(2);
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [singleResult, setSingleResult] = useState('');
  const [longSegments, setLongSegments] = useState<LongWriteSegment[]>([]);

  useEscapeKey(Boolean(mode), onClose);

  if (!mode) return null;

  const handleGenerate = async () => {
    if (!idea.trim()) return;
    setLoading(true);
    setErrorMsg(null);
    try {
      if (mode === 'single') {
        const res = await api.post<Record<string, unknown>>('/api/v1/videos/ai-write', {
          idea: idea.trim(),
          strategy: style,
          duration_sec: 6,
          aspect_ratio: '16:9',
        });
        setSingleResult(String(res.prompt_zh ?? res.prompt_en ?? res.prompt ?? res.text ?? ''));
      } else {
        const res = await api.post<{ segments?: Array<Record<string, unknown>> }>('/api/v1/videos/long-write', {
          story: idea.trim(),
          style,
          total_duration_sec: targetDuration,
          segment_duration: 10,
          segment_count: segmentCount,
          aspect_ratio: '16:9',
        });
        const list = Array.isArray(res.segments) ? res.segments : [];
        setLongSegments(
          list.map((s, idx) => ({
            index: Number(s.index ?? idx + 1),
            duration_s: Number(s.duration_sec ?? s.duration_s ?? 10) || 10,
            prompt: String(s.prompt_zh ?? s.prompt ?? s.prompt_en ?? ''),
            shot_size: typeof s.shot_size === 'string' ? s.shot_size : undefined,
            camera_movement: typeof s.camera_movement === 'string' ? s.camera_movement : undefined,
          })),
        );
      }
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'AI 写作服务暂不可用');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex justify-end bg-[var(--bg-overlay)] backdrop-blur-sm" onClick={onClose}>
      <div
        className="flex h-full w-full max-w-lg flex-col border-l border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-4">
          <div className="flex items-center gap-2">
            <Wand2 className="h-4 w-4 text-[var(--accent)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">
              {mode === 'single' ? '单段视频 AI 提示词写作' : '长视频 1–3 段智能拆解'}
            </h3>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="flex-1 space-y-4 overflow-y-auto p-5">
          <label className="block space-y-1.5 text-xs">
            <span className="font-medium text-[var(--text-secondary)]">创意主题 / 剧情简述 *</span>
            <textarea
              rows={3}
              value={idea}
              onChange={(e) => setIdea(e.target.value)}
              placeholder="例如：雨夜霓虹咖啡馆，主理人手冲咖啡的蒸汽升腾，镜头从特写缓慢拉远..."
              className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed"
            />
          </label>

          <div className="grid grid-cols-2 gap-2.5 text-xs">
            <label className="space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">镜头美学风格</span>
              <input value={style} onChange={(e) => setStyle(e.target.value)} className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs" />
            </label>
            {mode === 'long' && (
              <label className="space-y-1">
                <span className="font-medium text-[var(--text-secondary)]">总时长 / 拆段数</span>
                <div className="flex gap-1.5">
                  {([10, 20, 30] as const).map((sec) => (
                    <button
                      key={sec}
                      type="button"
                      onClick={() => {
                        setTargetDuration(sec);
                        setSegmentCount(sec === 10 ? 1 : sec === 20 ? 2 : 3);
                      }}
                      className={`flex-1 rounded-lg border py-1.5 font-mono text-xs font-medium ${
                        targetDuration === sec
                          ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                          : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                      }`}
                    >
                      {sec}s
                    </button>
                  ))}
                </div>
              </label>
            )}
          </div>

          <button
            type="button"
            disabled={loading || !idea.trim()}
            onClick={() => void handleGenerate()}
            className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
            <span>{mode === 'single' ? '生成电影级单段提示词' : `拆解为 ${segmentCount} 段（每段 ≤10s）`}</span>
          </button>

          {errorMsg && <p className="text-xs text-[var(--status-err)]">{errorMsg}</p>}

          {mode === 'single' && singleResult && (
            <div className="space-y-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
              <div className="text-[11px] font-semibold text-[var(--text-muted)]">生成结果预览</div>
              <p className="whitespace-pre-wrap text-xs leading-relaxed text-[var(--text-primary)]">{singleResult}</p>
              <button
                type="button"
                onClick={() => {
                  onApplySingle(singleResult);
                  onClose();
                }}
                className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)]"
              >
                <Check className="h-3.5 w-3.5" />
                <span>一键回填至提示词</span>
              </button>
            </div>
          )}

          {mode === 'long' && longSegments.length > 0 && (
            <div className="space-y-2.5">
              {longSegments.map((seg, i) => (
                <div key={i} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
                  <div className="flex items-center justify-between font-mono text-[11px] text-[var(--accent)]">
                    <span>第 {seg.index || i + 1} 段 · {seg.shot_size || '镜头'}</span>
                    <span>{seg.duration_s}s</span>
                  </div>
                  <p className="mt-1.5 text-xs leading-relaxed text-[var(--text-primary)]">{seg.prompt}</p>
                </div>
              ))}
              <button
                type="button"
                onClick={() => {
                  onSendLongToDirector(longSegments, idea.slice(0, 32));
                  onClose();
                }}
                className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl bg-[var(--status-ok)] py-2.5 text-xs font-semibold text-[var(--accent-fg)]"
              >
                <span>一键送入全功能导演台 ({longSegments.length} 段)</span>
                <ArrowRight className="h-4 w-4" />
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
