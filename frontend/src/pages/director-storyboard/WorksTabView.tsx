import React, { useState } from 'react';
import { Award, CheckCircle2, Download, Eye, Send } from 'lucide-react';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { downloadJsonFile } from './catalogUtils';
import { WorkMethodDetailView } from './WorkMethodDetailView';
import type {
  DirectorCatalogData,
  DirectorTeachingWork,
  SegmentKeyframeState,
} from './types';

interface WorksTabViewProps {
  catalog: DirectorCatalogData;
  onUseForNewPlan: (preset: { title: string; brief: string; templateId?: string }) => void;
  onSendWorkToConsole: (work: DirectorTeachingWork, keyframes?: Record<string, SegmentKeyframeState>) => void;
}

export const WorksTabView: React.FC<WorksTabViewProps> = ({
  catalog,
  onUseForNewPlan,
  onSendWorkToConsole,
}) => {
  const [openedWork, setOpenedWork] = useState<DirectorTeachingWork | null>(null);
  const [brokenCovers, setBrokenCovers] = useState<Set<string>>(new Set());

  if (openedWork) {
    return (
      <WorkMethodDetailView
        key={openedWork.id}
        work={openedWork}
        researchSources={catalog.researchSources}
        backLabel="返回标杆作品案例 (8)"
        onBack={() => setOpenedWork(null)}
        onUseForNewPlan={(w) => {
          setOpenedWork(null);
          onUseForNewPlan({
            title: `${w.title} · 复刻方案`,
            brief: `参考标杆案例《${w.title}》方法（${w.creativeThesis || w.summary}），为我的项目重新策划分镜：`,
          });
        }}
        onSendToConsole={(w, kfs) => onSendWorkToConsole(w, kfs)}
      />
    );
  }

  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Award className="h-4 w-4 text-[var(--accent)]" />
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">
            标杆作品案例 ({catalog.works.length} 部完整生产方法)
          </h2>
        </div>
        <span className="text-xs text-[var(--text-muted)]">
          每部均含 5 大教学区块、资产圣经与逐段 H3 生成包，支持下载方法与整套送入导演台
        </span>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-4">
        {catalog.works.map((w) => {
          const totalSec = w.spec?.totalDuration ?? w.total_sec ?? 30;
          const ratio = w.spec?.aspectRatio ?? w.aspect_ratio ?? '16:9';
          const segCount = w.segments?.length ?? w.segments_count ?? 0;
          return (
            <article
              key={w.id}
              className="studio-card flex flex-col justify-between overflow-hidden rounded-2xl transition-colors hover:border-[var(--accent-border)]"
            >
              <div>
                {w.cover_image && !brokenCovers.has(w.id) && (
                  <div className="aspect-video w-full overflow-hidden border-b border-[var(--border-subtle)] bg-[var(--bg-input)]">
                    <img
                      src={toThumbnailUrl(w.cover_image)}
                      alt={w.title}
                      loading="lazy"
                      onError={() =>
                        setBrokenCovers((prev) => {
                          const next = new Set(prev);
                          next.add(w.id);
                          return next;
                        })
                      }
                      className="h-full w-full object-cover"
                    />
                  </div>
                )}
                <div className="space-y-2 p-4">
                  <div className="flex items-center justify-between gap-2">
                    <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                      {w.category || w.badge || '标杆作品'}
                    </span>
                    <span className="font-mono text-[11px] text-[var(--text-muted)]">
                      {totalSec}s · {segCount}段 · {ratio}
                    </span>
                  </div>
                  <h3 className="text-sm font-semibold text-[var(--text-primary)]">{w.title}</h3>
                  <p className="line-clamp-3 text-xs leading-relaxed text-[var(--text-secondary)]">{w.summary}</p>
                  {w.qc && w.qc.length > 0 && (
                    <ul className="space-y-1 border-t border-[var(--border-subtle)] pt-2">
                      {w.qc.slice(0, 2).map((item, i) => (
                        <li key={i} className="flex items-start gap-1.5 text-[11px] text-[var(--text-secondary)]">
                          <CheckCircle2 className="mt-0.5 h-3 w-3 shrink-0 text-[var(--status-ok)]" />
                          <span className="line-clamp-1">{item}</span>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              </div>

              <div className="space-y-2 border-t border-[var(--border-subtle)] p-3.5">
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => setOpenedWork(w)}
                    className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] py-1.5 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--accent-border)]"
                  >
                    <Eye className="h-3 w-3 text-[var(--accent)]" />
                    <span>查看完整方法</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => downloadJsonFile(w, `${w.title}-完整导演方法.json`)}
                    title="下载完整方法 JSON"
                    className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-[11px] font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                  >
                    <Download className="h-3 w-3" />
                    <span>下载方法</span>
                  </button>
                </div>
                <button
                  type="button"
                  onClick={() => onSendWorkToConsole(w)}
                  className="flex w-full items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
                >
                  <Send className="h-3.5 w-3.5" />
                  <span>整套送入导演台</span>
                </button>
              </div>
            </article>
          );
        })}
      </div>
    </section>
  );
};
