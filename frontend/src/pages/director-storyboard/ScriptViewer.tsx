import React, { useState } from 'react';
import { AlertTriangle, CheckCircle2, Download, Grid3X3, Send, ShieldCheck, Sparkles } from 'lucide-react';
import { useNavigate } from 'react-router-dom';
import { ImageMaskCanvasModal, type ImageMaskApplyPayload } from '@/components/common/ImageMaskCanvasModal';
import { api } from '@/lib/api';
import { downloadJsonFile } from './catalogUtils';
import { AssetBibleGrid } from './DirectorUiBits';
import { ScriptSegmentCard } from './ScriptSegmentCard';
import type { DirectorScript, SegmentKeyframeState } from './types';

interface ScriptViewerProps {
  script: DirectorScript;
  onSendToConsole: (script: DirectorScript, keyframes?: Record<string, SegmentKeyframeState>) => void;
}

export const ScriptViewer: React.FC<ScriptViewerProps> = ({ script, onSendToConsole }) => {
  const navigate = useNavigate();
  const [keyframes, setKeyframes] = useState<Record<string, SegmentKeyframeState>>({});
  const [maskTarget, setMaskTarget] = useState<{ segKey: string; kf: SegmentKeyframeState } | null>(null);

  const totalSec =
    script.total_duration_sec ??
    script.duration_s ??
    script.segments.reduce((s, i) => s + (Number(i.duration_s ?? i.duration) || 0), 0);
  const report = script.validation_report;

  const handleGenerateKeyframe = async (segKey: string, prompt: string) => {
    setKeyframes((prev) => ({
      ...prev,
      [segKey]: { ...(prev[segKey] ?? { imageUrl: '', prompt }), prompt, generating: true, error: undefined },
    }));
    try {
      const res = await api.post<{
        assets?: Array<{ id?: string; asset_id?: string; url?: string }>;
      }>('/api/v1/images/generate', {
        prompt,
        n: 1,
        aspect_ratio: script.aspect_ratio || '16:9',
        channel: 'srvor_local',
        sync: true,
      });
      const first = res?.assets?.[0];
      const assetId = first?.id || first?.asset_id || '';
      const imageUrl = first?.url || (assetId ? `/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1` : '');
      if (!imageUrl) throw new Error('Z-Image-Turbo 未返回有效首帧地址');
      setKeyframes((prev) => ({
        ...prev,
        [segKey]: { assetId, imageUrl, prompt, generating: false, review: null },
      }));
    } catch (err) {
      setKeyframes((prev) => ({
        ...prev,
        [segKey]: {
          ...(prev[segKey] ?? { imageUrl: '', prompt }),
          generating: false,
          error: err instanceof Error ? err.message : 'Z-Image-Turbo 首帧生成失败',
        },
      }));
    }
  };

  const handleMaskApplied = (res: ImageMaskApplyPayload) => {
    if (!maskTarget) return;
    setKeyframes((prev) => ({
      ...prev,
      [maskTarget.segKey]: {
        assetId: res.assetId || prev[maskTarget.segKey]?.assetId,
        imageUrl: res.imageUrl,
        prompt: res.prompt || prev[maskTarget.segKey]?.prompt || '',
        generating: false,
        review: res.review ?? null,
      },
    }));
    setMaskTarget(null);
  };

  const handleExportJson = async () => {
    try {
      const remote = await api.get<DirectorScript>(`/api/v1/director/scripts/${encodeURIComponent(script.id)}/export`);
      downloadJsonFile(remote || script, `${script.title || 'director_script'}.json`);
    } catch {
      downloadJsonFile(script, `${script.title || 'director_script'}.json`);
    }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card space-y-4 rounded-2xl p-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              {script.category && (
                <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                  {script.category}
                </span>
              )}
              <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[11px] text-[var(--text-secondary)]">
                {totalSec}s · {script.segments.length} 段 · {script.aspect_ratio} · {script.h3_mode?.toUpperCase()}
              </span>
              {(script.model_used || report?.model_used) && (
                <span className="rounded-md bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[11px] text-[var(--status-ok)]">
                  引擎：{script.model_used || report?.model_used}
                </span>
              )}
            </div>
            <h3 className="mt-2 text-base font-semibold text-[var(--text-primary)]">{script.title}</h3>
            {(script.creative_thesis || script.hook_strategy) && (
              <p className="mt-1.5 text-xs leading-relaxed text-[var(--text-secondary)]">
                <strong className="text-[var(--text-primary)]">导演命题 / 黄金钩子：</strong>
                {script.creative_thesis || script.hook_strategy}
              </p>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => void handleExportJson()}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            >
              <Download className="h-3.5 w-3.5" />
              <span>导出方案 JSON</span>
            </button>
            <button
              type="button"
              onClick={() =>
                navigate('/image-gen?tab=grid-storyboard', {
                  state: {
                    tab: 'grid-storyboard',
                    gridStoryboardSeed: {
                      title: script.title,
                      storyPrompt: script.creative_thesis || script.hook_strategy || script.title,
                      aspectRatio: script.aspect_ratio || '16:9',
                      shots: (script.segments || []).map((s, idx) => ({
                        index: idx + 1,
                        title: `第 ${idx + 1} 镜`,
                        shot_size: s.shot_size || '中景',
                        camera_movement: s.camera_movement || '推镜',
                        duration_sec: (Number(s.duration_s ?? s.duration) || 0) <= 5 ? 1 : 2,
                        visual_prompt: s.hero_frame_prompt || s.keyframePrompt || s.prompt_zh || s.video_prompt || s.videoPrompt || '',
                        motion_prompt: s.video_prompt || s.videoPrompt || s.prompt_en || '',
                      })),
                    },
                  },
                })
              }
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs font-semibold text-[var(--accent)] hover:opacity-90"
            >
              <Grid3X3 className="h-3.5 w-3.5" />
              <span>一键生成宫格分镜整图</span>
            </button>
            <button
              type="button"
              onClick={() => onSendToConsole(script, keyframes)}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <Send className="h-3.5 w-3.5" />
              <span>整套送入全功能导演台</span>
            </button>
          </div>
        </div>

        {report && (
          <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
            <div className="flex flex-wrap items-center gap-2">
              <span className="inline-flex items-center gap-1 font-semibold text-[var(--text-primary)]">
                <ShieldCheck className="h-3.5 w-3.5 text-[var(--accent)]" /> H3 自动校验与时间轴报告
              </span>
              <span className={`rounded px-2 py-0.5 font-mono text-[10px] font-semibold ${report.shot_coverage_ok ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
                {report.shot_coverage_ok ? '0.000 覆盖校验通过' : '0.000 覆盖异常'}
              </span>
              <span className={`rounded px-2 py-0.5 font-mono text-[10px] font-semibold ${report.h3_validated ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
                {report.h3_validated ? (report.h3_repaired ? 'H3 格式已自修通过' : 'H3 语法校验通过') : 'H3 语法待修正'}
              </span>
              <span className={`rounded px-2 py-0.5 font-mono text-[10px] font-semibold ${report.story_beats_matched ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
                节拍/段落 {report.actual_story_beats}/{report.actual_segments}
              </span>
              {report.repair_attempted && (
                <span className="rounded bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] text-[var(--accent)]">
                  {report.repair_succeeded ? '二次自修成功' : '已触发二次自修'}
                </span>
              )}
              {report.truncation_retried && (
                <span className="rounded bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] text-[var(--accent)]">
                  截断扩容重试
                </span>
              )}
            </div>
            {(report.warnings?.length || report.errors?.length) ? (
              <div className="space-y-1 text-[11px]">
                {report.warnings?.map((w, i) => (
                  <div key={`w-${i}`} className="flex items-start gap-1 text-[var(--status-warn)]">
                    <AlertTriangle className="mt-0.5 h-3 w-3 shrink-0" />
                    <span>{w}</span>
                  </div>
                ))}
                {report.errors?.map((err, i) => (
                  <div key={`e-${i}`} className="text-[var(--status-err)]">校验提示：{err}</div>
                ))}
              </div>
            ) : null}
          </div>
        )}

        {script.director_brief && (
          <div className="grid grid-cols-1 gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-[11px] sm:grid-cols-2 lg:grid-cols-3">
            {(script.director_brief.communication_goal || script.director_brief.communicationGoal) && (
              <div><strong className="text-[var(--text-primary)]">传播目标：</strong><span className="text-[var(--text-secondary)]">{script.director_brief.communication_goal || script.director_brief.communicationGoal}</span></div>
            )}
            {(script.director_brief.audience_response || script.director_brief.audienceResponse) && (
              <div><strong className="text-[var(--text-primary)]">目标反应：</strong><span className="text-[var(--text-secondary)]">{script.director_brief.audience_response || script.director_brief.audienceResponse}</span></div>
            )}
            {(script.director_brief.emotional_curve || script.director_brief.emotionalCurve) && (
              <div><strong className="text-[var(--text-primary)]">情绪曲线：</strong><span className="text-[var(--text-secondary)]">{script.director_brief.emotional_curve || script.director_brief.emotionalCurve}</span></div>
            )}
            {(script.director_brief.delivery_boundary || script.director_brief.deliveryBoundary) && (
              <div className="sm:col-span-2 lg:col-span-3"><strong className="text-[var(--status-warn)]">交付边界：</strong><span className="text-[var(--text-secondary)]">{script.director_brief.delivery_boundary || script.director_brief.deliveryBoundary}</span></div>
            )}
          </div>
        )}

        {script.story_beats && script.story_beats.length > 0 && (
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-4">
            {script.story_beats.map((b, i) => (
              <div key={b.segment_id || b.segmentId || i} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5 text-xs">
                <div className="flex items-center justify-between font-mono text-[10px] text-[var(--accent)]">
                  <span>{b.segment_id || b.segmentId || `SEG-0${i + 1}`}</span>
                  <span>{b.start_s ?? b.startS ?? 0}–{b.end_s ?? b.endS ?? 0}s</span>
                </div>
                <div className="mt-1 font-semibold text-[var(--text-primary)]">{b.event || b.beat || b.goal}</div>
                {b.change && <div className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{b.change}</div>}
              </div>
            ))}
          </div>
        )}

        <AssetBibleGrid bible={script.asset_bible} />

        {script.continuity_ledger && script.continuity_ledger.length > 0 && (
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-[11px]">
            <div className="mb-1 font-semibold text-[var(--text-primary)]">跨段连续性交接台账</div>
            <ul className="list-inside list-disc space-y-0.5 text-[var(--text-secondary)]">
              {script.continuity_ledger.map((c, i) => <li key={i}>{c}</li>)}
            </ul>
          </div>
        )}

        {(script.quality_checks?.length || script.source_ledger?.length) ? (
          <div className="grid grid-cols-1 gap-3 border-t border-[var(--border-subtle)] pt-3 lg:grid-cols-2">
            {script.quality_checks && script.quality_checks.length > 0 && (
              <div className="rounded-xl bg-[var(--bg-elevated)] p-3 text-xs">
                <div className="mb-1.5 flex items-center gap-1 font-semibold text-[var(--text-primary)]">
                  <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" /> 交付质检清单
                </div>
                <ul className="space-y-1 text-[11px] text-[var(--text-secondary)]">
                  {script.quality_checks.map((q, i) => (
                    <li key={i} className="flex items-start gap-1.5">
                      <CheckCircle2 className="mt-0.5 h-3 w-3 shrink-0 text-[var(--status-ok)]" />
                      <span>{q}</span>
                    </li>
                  ))}
                </ul>
              </div>
            )}
            {script.source_ledger && script.source_ledger.length > 0 && (
              <div className="rounded-xl bg-[var(--bg-elevated)] p-3 text-xs">
                <div className="mb-1.5 font-semibold text-[var(--text-primary)]">来源台账与权利边界</div>
                <div className="space-y-1 text-[11px]">
                  {script.source_ledger.map((src, i) => (
                    <div key={src.id || i} className="flex flex-wrap items-center justify-between gap-1 text-[var(--text-secondary)]">
                      <span>{src.id} · {src.role}（{src.origin}）</span>
                      <span className="rounded bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px]">{src.status}</span>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>
        ) : null}
      </div>

      <div className="space-y-3">
        {script.segments.map((seg, idx) => {
          const segKey = seg.id || `seg-${seg.index ?? idx + 1}`;
          return (
            <ScriptSegmentCard
              key={segKey}
              seg={seg}
              idx={idx}
              segReport={report?.segment_reports?.[idx]}
              keyframe={keyframes[segKey]}
              onGenerateKeyframe={(k, p) => void handleGenerateKeyframe(k, p)}
              onOpenMaskRepair={(k, kf) => setMaskTarget({ segKey: k, kf })}
            />
          );
        })}
      </div>

      <ImageMaskCanvasModal
        open={Boolean(maskTarget)}
        imageUrl={maskTarget?.kf.imageUrl || ''}
        assetId={maskTarget?.kf.assetId}
        title={`首帧局部修图与 AI 解剖复审 · ${maskTarget?.segKey || ''}`}
        initialPrompt={maskTarget?.kf.prompt || ''}
        aspectRatio={script.aspect_ratio}
        onClose={() => setMaskTarget(null)}
        onApplied={handleMaskApplied}
      />
    </div>
  );
};
