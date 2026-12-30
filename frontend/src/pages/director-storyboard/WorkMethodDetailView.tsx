import React, { useState } from 'react';
import {
  ArrowLeft,
  Award,
  CheckCircle2,
  Compass,
  Download,
  ExternalLink,
  ListOrdered,
  Send,
  ShieldCheck,
  Sparkles,
} from 'lucide-react';
import { ImageMaskCanvasModal, type ImageMaskApplyPayload } from '@/components/common/ImageMaskCanvasModal';
import { api } from '@/lib/api';
import { appendTokenIfApiAsset } from '@/pages/asset-lib/downloadUtils';
import { downloadJsonFile, formatTeachingWorkCopyText } from './catalogUtils';
import { AssetBibleGrid, CopyActionButton, ShotTimelineTable } from './DirectorUiBits';
import type { DirectorTeachingWork, ResearchSourceItem, SegmentKeyframeState } from './types';

interface WorkMethodDetailViewProps {
  work: DirectorTeachingWork;
  researchSources: ResearchSourceItem[];
  backLabel?: string;
  onBack: () => void;
  onUseForNewPlan?: (work: DirectorTeachingWork) => void;
  onSendToConsole: (work: DirectorTeachingWork, keyframes?: Record<string, SegmentKeyframeState>) => void;
}

export const WorkMethodDetailView: React.FC<WorkMethodDetailViewProps> = ({
  work,
  researchSources,
  backLabel = '返回列表',
  onBack,
  onUseForNewPlan,
  onSendToConsole,
}) => {
  const [keyframes, setKeyframes] = useState<Record<string, SegmentKeyframeState>>({});
  const [maskTarget, setMaskTarget] = useState<{ segKey: string; kf: SegmentKeyframeState } | null>(null);

  const totalSec = work.spec?.totalDuration ?? work.total_sec ?? work.bucket_sec ?? 0;
  const segSec = work.spec?.segmentDuration ?? work.segment_sec ?? 10;
  const ratio = work.spec?.aspectRatio ?? work.aspect_ratio ?? '16:9';
  const mode = work.spec?.mode ?? work.h3_mode ?? 'T2VA';
  const adaptTips = work.customizationTips ?? work.teaching_sections?.adapt_guide ?? [];
  const ledger = work.sourceLedger ?? work.teaching_sections?.sources ?? [];
  const genOrder = work.generationOrder ?? work.teaching_sections?.generation_order ?? [];
  const learningSources = work.learningSources ?? work.teaching_sections?.learned?.learning_sources ?? [];
  const fullCopyText = formatTeachingWorkCopyText(work, researchSources);

  const handleGenerateKf = async (segKey: string, prompt: string) => {
    setKeyframes((prev) => ({
      ...prev,
      [segKey]: { ...(prev[segKey] ?? { imageUrl: '', prompt }), prompt, generating: true, error: undefined },
    }));
    try {
      const res = await api.post<{ assets?: Array<{ id?: string; asset_id?: string; url?: string }> }>(
        '/api/v1/images/generate',
        { prompt, n: 1, aspect_ratio: ratio, channel: 'srvor_local', sync: true },
      );
      const first = res?.assets?.[0];
      const assetId = first?.id || first?.asset_id || '';
      const imageUrl = first?.url || (assetId ? `/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1` : '');
      if (!imageUrl) throw new Error('Z-Image-Turbo 未返回有效图像');
      setKeyframes((prev) => ({ ...prev, [segKey]: { assetId, imageUrl, prompt, generating: false, review: null } }));
    } catch (err) {
      setKeyframes((prev) => ({
        ...prev,
        [segKey]: {
          ...(prev[segKey] ?? { imageUrl: '', prompt }),
          generating: false,
          error: err instanceof Error ? err.message : '首帧生成失败',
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

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <button
          type="button"
          onClick={onBack}
          className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3.5 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent-border)]"
        >
          <ArrowLeft className="h-3.5 w-3.5" />
          <span>{backLabel}</span>
        </button>

        <div className="flex flex-wrap items-center gap-2">
          <CopyActionButton value={fullCopyText} label="复制整套" className="px-3 py-2 text-xs" />
          {onUseForNewPlan && (
            <button
              type="button"
              onClick={() => onUseForNewPlan(work)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs font-medium text-[var(--accent)] hover:opacity-90"
            >
              <Sparkles className="h-3.5 w-3.5" />
              <span>用于新方案</span>
            </button>
          )}
          <button
            type="button"
            onClick={() => downloadJsonFile(work, `${work.title}-完整导演方法.json`)}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <Download className="h-3.5 w-3.5" />
            <span>下载完整方法</span>
          </button>
          <button
            type="button"
            onClick={() => onSendToConsole(work, keyframes)}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
          >
            <Send className="h-3.5 w-3.5" />
            <span>整套送入导演台 · {work.segments.length} 段</span>
          </button>
        </div>
      </div>

      <div className="studio-card space-y-3 rounded-2xl p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
            {work.cover?.eyebrow || work.eyebrow || work.category}
          </span>
          <span className="font-mono text-xs text-[var(--text-muted)]">
            {totalSec} 秒 · {work.segments.length} 段 × {segSec} 秒 · {ratio} · {work.spec?.model || 'MiniMax H3'} {mode}
          </span>
        </div>
        <h2 className="text-lg font-semibold text-[var(--text-primary)]">{work.title}</h2>
        <p className="text-xs leading-relaxed text-[var(--text-secondary)]">{work.summary}</p>
        {work.creativeThesis && (
          <div className="rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] p-3 text-xs">
            <span className="font-semibold text-[var(--accent)]">导演命题：</span>
            <span className="text-[var(--text-primary)]">{work.creativeThesis}</span>
          </div>
        )}
      </div>

      {/* 教学区块 1：这套模板学了什么 & 完整生产方法 */}
      <section className="studio-card space-y-3 rounded-2xl p-5">
        <div className="flex items-center gap-2">
          <Award className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">这套模板学了什么 · 完整制作方法</h3>
        </div>
        {work.method && work.method.length > 0 && (
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-4">
            {work.method.map((step) => (
              <div key={step.step} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
                <span className="font-mono text-[11px] font-bold text-[var(--accent)]">{step.step}</span>
                <h4 className="mt-1 font-semibold text-[var(--text-primary)]">{step.title}</h4>
                <p className="mt-1 leading-relaxed text-[var(--text-secondary)]">{step.deliverable}</p>
              </div>
            ))}
          </div>
        )}
        {learningSources.length > 0 && (
          <div className="grid grid-cols-1 gap-2.5 pt-1 md:grid-cols-2">
            {learningSources.map((ls) => {
              const src = researchSources.find((r) => r.id === ls.sourceId);
              return (
                <div key={ls.sourceId} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
                  <div className="flex items-center justify-between gap-2">
                    {src?.url ? (
                      <a
                        href={src.url}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex items-center gap-1 font-semibold text-[var(--accent)] hover:underline"
                      >
                        <span>{src.title}</span>
                        <ExternalLink className="h-3 w-3" />
                      </a>
                    ) : (
                      <span className="font-semibold text-[var(--text-primary)]">{src?.title || ls.sourceId}</span>
                    )}
                    {src?.license && (
                      <span className="rounded bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
                        {src.license}
                      </span>
                    )}
                  </div>
                  <p className="mt-1 text-[var(--text-secondary)]">{ls.lesson}</p>
                </div>
              );
            })}
          </div>
        )}
      </section>

      {/* 教学区块 2：怎样改成自己的短视频 */}
      {adaptTips.length > 0 && (
        <section className="studio-card space-y-2.5 rounded-2xl p-5">
          <div className="flex items-center gap-2">
            <Compass className="h-4 w-4 text-[var(--accent)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">怎样改成自己的短视频</h3>
          </div>
          <ul className="space-y-1.5 text-xs text-[var(--text-secondary)]">
            {adaptTips.map((tip, i) => (
              <li key={i} className="flex items-start gap-2">
                <CheckCircle2 className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--status-ok)]" />
                <span>{tip}</span>
              </li>
            ))}
          </ul>
        </section>
      )}

      {/* 教学区块 3：每一条作品都有出处（来源与使用边界） */}
      {ledger.length > 0 && (
        <section className="studio-card space-y-2.5 rounded-2xl p-5">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[var(--status-ok)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">每一条作品都有出处（来源与使用边界）</h3>
          </div>
          <div className="grid grid-cols-1 gap-2.5 md:grid-cols-2">
            {ledger.map((item, idx) => (
              <div key={item.id || idx} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold text-[var(--text-primary)]">
                    {item.id} · {item.role}
                  </span>
                  <span className="rounded bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[10px] text-[var(--status-ok)]">
                    {item.status}
                  </span>
                </div>
                <p className="mt-1 text-[var(--text-secondary)]">{item.origin}</p>
                <p className="mt-0.5 text-[11px] text-[var(--text-muted)]">{item.allowedUse || item.allowed_use}</p>
              </div>
            ))}
          </div>
        </section>
      )}

      {/* 资产圣经 */}
      {work.assetBible && (
        <section className="studio-card space-y-3 rounded-2xl p-5">
          <div className="flex items-center justify-between gap-2">
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">资产圣经（人物 / 场景 / 道具 / 视觉 / 声音）</h3>
          </div>
          <AssetBibleGrid bible={work.assetBible} />
        </section>
      )}

      {/* 教学区块 4：逐段生成包 */}
      <section className="space-y-3">
        <div className="flex items-center justify-between gap-2">
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">
            逐段生成包 ({work.segments.length} 段)
          </h3>
          <span className="text-[11px] text-[var(--text-muted)]">
            每段含入口/出口状态、0.000 毫秒镜头表、关键帧（支持一键生图与局部修图）、H3 正文、负面约束与声音剪辑
          </span>
        </div>
        {work.segments.map((seg, idx) => {
          const segKey = seg.id || `work-seg-${idx + 1}`;
          const segDur = seg.duration ?? seg.duration_s ?? segSec;
          const entry = seg.entryState || seg.entry_state || '';
          const exit = seg.exitState || seg.exit_state || '';
          const kfPrompt = seg.keyframePrompt || seg.hero_frame_prompt || '';
          const vp = seg.videoPrompt || seg.video_prompt || seg.prompt_en || '';
          const neg = seg.negativePrompt || (seg.negative_constraints ?? []).join('，');
          const audio = seg.audioEdit || seg.audio_edit || '';
          const kf = keyframes[segKey];
          return (
            <details key={segKey} open={idx === 0} className="studio-card rounded-2xl p-4">
              <summary className="flex cursor-pointer list-none flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="rounded-lg bg-[var(--accent-soft)] px-2.5 py-1 font-mono text-xs font-semibold text-[var(--accent)]">
                    {seg.id || `SEG-0${idx + 1}`}
                  </span>
                  <span className="text-xs font-semibold text-[var(--text-primary)]">{seg.purpose}</span>
                  <span className="font-mono text-[11px] text-[var(--text-muted)]">
                    {seg.editRange || seg.time_range || `${segDur}s`} · {segDur} 秒
                  </span>
                </div>
                <button
                  type="button"
                  disabled={Boolean(kf?.generating) || !kfPrompt}
                  onClick={(e) => {
                    e.preventDefault();
                    void handleGenerateKf(segKey, kfPrompt);
                  }}
                  className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
                >
                  <span>{kf?.generating ? 'Z-Image 生成中...' : kf?.imageUrl ? '重新生成首帧' : 'Z-Image 生成首帧'}</span>
                </button>
              </summary>

              <div className="mt-3 space-y-3 border-t border-[var(--border-subtle)] pt-3 text-xs">
                {(entry || exit) && (
                  <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                    {entry && (
                      <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5 text-[var(--text-secondary)]">
                        <strong className="text-[var(--text-primary)]">入口状态：</strong>
                        {entry}
                      </div>
                    )}
                    {exit && (
                      <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5 text-[var(--text-secondary)]">
                        <strong className="text-[var(--text-primary)]">出口状态：</strong>
                        {exit}
                      </div>
                    )}
                  </div>
                )}

                <ShotTimelineTable shots={seg.shots} />

                {kf?.imageUrl && (
                  <div className="flex flex-wrap items-center gap-3 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] p-3">
                    <img
                      src={appendTokenIfApiAsset(kf.imageUrl)}
                      alt={segKey}
                      className="h-20 w-20 rounded-lg border border-[var(--border-subtle)] object-cover"
                    />
                    <div className="space-y-1">
                      <div className="font-semibold text-[var(--text-primary)]">首帧已生成（可立即涂抹修图与复审）</div>
                      <button
                        type="button"
                        onClick={() => setMaskTarget({ segKey, kf })}
                        className="rounded-lg border border-[var(--accent-border)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)]"
                      >
                        局部涂抹修图 / AI 复审
                      </button>
                    </div>
                  </div>
                )}
                {kf?.error && <div className="rounded-xl bg-[var(--status-err-soft)] p-2 text-[var(--status-err)]">{kf.error}</div>}

                {kfPrompt && (
                  <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
                    <div className="mb-1 flex items-center justify-between">
                      <span className="font-semibold text-[var(--text-primary)]">关键帧 / 英雄帧提示词</span>
                      <CopyActionButton value={kfPrompt} />
                    </div>
                    <pre className="whitespace-pre-wrap font-mono text-[11px] text-[var(--text-secondary)]">{kfPrompt}</pre>
                  </div>
                )}
                {vp && (
                  <div className="rounded-xl border border-[var(--accent-border)] bg-[var(--bg-input)] p-2.5">
                    <div className="mb-1 flex items-center justify-between">
                      <span className="font-semibold text-[var(--accent)]">MiniMax H3 视频提示词</span>
                      <CopyActionButton value={vp} />
                    </div>
                    <pre className="whitespace-pre-wrap font-mono text-[11px] text-[var(--text-primary)]">{vp}</pre>
                  </div>
                )}
                {(neg || audio) && (
                  <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                    {neg && <div className="rounded-xl bg-[var(--status-err-soft)] p-2.5 text-[var(--status-err)]"><strong>负面约束：</strong>{neg}</div>}
                    {audio && <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5 text-[var(--text-secondary)]"><strong>声音与剪辑：</strong>{audio}</div>}
                  </div>
                )}
              </div>
            </details>
          );
        })}
      </section>

      {/* 教学区块 5：建议生成顺序 & 交付前质检 */}
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {genOrder.length > 0 && (
          <article className="studio-card space-y-2 rounded-2xl p-4 text-xs">
            <div className="flex items-center gap-1.5 font-semibold text-[var(--text-primary)]">
              <ListOrdered className="h-4 w-4 text-[var(--accent)]" />
              <span>建议生成顺序</span>
            </div>
            <ol className="list-inside list-decimal space-y-1 text-[var(--text-secondary)]">
              {genOrder.map((item, idx) => (
                <li key={idx}>{item}</li>
              ))}
            </ol>
          </article>
        )}
        {work.qc && work.qc.length > 0 && (
          <article className="studio-card space-y-2 rounded-2xl p-4 text-xs">
            <div className="flex items-center gap-1.5 font-semibold text-[var(--text-primary)]">
              <CheckCircle2 className="h-4 w-4 text-[var(--status-ok)]" />
              <span>交付前质检</span>
            </div>
            <ul className="space-y-1 text-[var(--text-secondary)]">
              {work.qc.map((item, idx) => (
                <li key={idx} className="flex items-start gap-1.5">
                  <CheckCircle2 className="mt-0.5 h-3 w-3 shrink-0 text-[var(--status-ok)]" />
                  <span>{item}</span>
                </li>
              ))}
            </ul>
          </article>
        )}
      </div>

      <ImageMaskCanvasModal
        open={Boolean(maskTarget)}
        imageUrl={maskTarget?.kf.imageUrl || ''}
        assetId={maskTarget?.kf.assetId}
        title={`首帧局部修图 · ${maskTarget?.segKey || ''}`}
        initialPrompt={maskTarget?.kf.prompt || ''}
        aspectRatio={ratio}
        onClose={() => setMaskTarget(null)}
        onApplied={handleMaskApplied}
      />
    </div>
  );
};
