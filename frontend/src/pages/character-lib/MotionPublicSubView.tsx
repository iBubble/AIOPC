import React, { useMemo, useState } from 'react';
import { ArrowRight, Film, Layers, Play } from 'lucide-react';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { OpenDatasetsPanel } from './OpenDatasetsPanel';
import type { MotionTemplateItem, OpenDatasetItem } from './types';

interface MotionPublicSubViewProps {
  templates: MotionTemplateItem[];
  datasets: OpenDatasetItem[];
  onPreview: (tpl: MotionTemplateItem) => void;
  onUseInReplica: (tpl: MotionTemplateItem) => void;
}

/** 视频模板库 · 子页 3：公开资源（深度视频库 + 白模视频库 + 开源动作数据集许可） */
export const MotionPublicSubView: React.FC<MotionPublicSubViewProps> = ({
  templates,
  datasets,
  onPreview,
  onUseInReplica,
}) => {
  const [libraryTab, setLibraryTab] = useState<'all' | 'white_model' | 'depth'>('all');

  const publicTemplates = useMemo(
    () => templates.filter((t) => t.is_public !== false && (!t.workspace_id || t.source_type === 'open_dataset' || t.source_type === 'builtin' || t.source_type === 'preset')),
    [templates],
  );
  const whiteList = useMemo(() => publicTemplates.filter((t) => t.template_type !== 'depth'), [publicTemplates]);
  const depthList = useMemo(() => publicTemplates.filter((t) => t.template_type === 'depth'), [publicTemplates]);
  const visibleList = libraryTab === 'white_model' ? whiteList : libraryTab === 'depth' ? depthList : publicTemplates;

  return (
    <div className="space-y-5">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div>
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">公开视频动作库（白模视频库 + 深度视频库）</h3>
          <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
            预置可商用的白模（White-Model）与黑白深度（Depth）参考动作视频，可直接用于视频复刻或 @白模 / @深度 令牌引入。
          </p>
        </div>
        <div className="inline-flex rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-0.5 text-xs">
          <button type="button" onClick={() => setLibraryTab('all')} className={`rounded-lg px-3 py-1.5 font-medium ${libraryTab === 'all' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
            全部 ({publicTemplates.length})
          </button>
          <button type="button" onClick={() => setLibraryTab('white_model')} className={`rounded-lg px-3 py-1.5 font-medium ${libraryTab === 'white_model' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
            白模视频库 ({whiteList.length})
          </button>
          <button type="button" onClick={() => setLibraryTab('depth')} className={`rounded-lg px-3 py-1.5 font-medium ${libraryTab === 'depth' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
            深度视频库 ({depthList.length})
          </button>
        </div>
      </div>

      {visibleList.length === 0 ? (
        <div className="studio-card rounded-2xl py-12 text-center text-xs text-[var(--text-muted)]">
          当前子库暂无预置公开视频模板，可在下方「开源动作数据集与合规许可清单」获取更多素材并导入使用。
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {visibleList.map((tpl) => {
            const isDepth = tpl.template_type === 'depth';
            const rawThumb = (tpl.thumbnail_url || tpl.thumbnail_path || '').trim();
            const thumbSrc = rawThumb ? toThumbnailUrl(/^(https?:\/\/|data:|blob:|\/)/i.test(rawThumb) ? rawThumb : `/${rawThumb}`) : '';
            return (
              <div key={tpl.id} className="studio-card group flex flex-col justify-between overflow-hidden rounded-2xl p-4 space-y-3">
                <div className="space-y-2">
                  <button type="button" onClick={() => onPreview(tpl)} className="relative block aspect-video w-full overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
                    {thumbSrc ? (
                      <img src={thumbSrc} alt={tpl.name} loading="lazy" className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.03]" />
                    ) : (
                      <div className="flex h-full items-center justify-center text-[var(--text-muted)]"><Film className="h-7 w-7 opacity-60" /></div>
                    )}
                    <span className="absolute inset-0 flex items-center justify-center bg-[var(--bg-overlay)]/35 opacity-80 transition-opacity group-hover:opacity-100">
                      <span className="flex h-9 w-9 items-center justify-center rounded-full bg-[var(--bg-surface)] text-[var(--accent)]"><Play className="ml-0.5 h-4 w-4 fill-current" /></span>
                    </span>
                  </button>
                  <div className="flex items-center justify-between gap-2 text-[10px]">
                    <span className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]">
                      <Layers className="h-2.5 w-2.5" /> {isDepth ? '深度视频库' : '白模视频库'}
                    </span>
                    <span className="font-mono text-[var(--text-muted)]">{tpl.long_side || 512}px · {tpl.window_sec || 5}s</span>
                  </div>
                  <h4 className="truncate text-xs font-semibold text-[var(--text-primary)]">{tpl.name}</h4>
                  {tpl.description && <p className="line-clamp-2 text-[11px] text-[var(--text-muted)]">{tpl.description}</p>}
                </div>
                <div className="flex items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-2.5">
                  <button type="button" onClick={() => onPreview(tpl)} className="inline-flex items-center gap-1 text-[11px] text-[var(--text-secondary)] hover:text-[var(--accent)]">
                    <Play className="h-3 w-3" /> 预览
                  </button>
                  <button type="button" onClick={() => onUseInReplica(tpl)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]">
                    {isDepth ? '用于视频复刻' : '送入视频复刻'} <ArrowRight className="h-3 w-3" />
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      )}

      <OpenDatasetsPanel datasets={datasets} />
    </div>
  );
};
