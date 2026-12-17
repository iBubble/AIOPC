import React, { useCallback, useEffect, useState } from 'react';
import { Award, BookOpen, CheckCircle2, Compass, ExternalLink, Layers } from 'lucide-react';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { CREATIVE_STRATEGIES, FALLBACK_WORKS, type BenchmarkWork } from './types';

interface RawWorkItem extends Partial<BenchmarkWork> {
  eyebrow?: string;
  badge?: string;
  total_sec?: number;
  segments?: number;
  aspect_ratio?: string;
  summary?: string;
  cover_image?: string;
  cover_url?: string;
  linked_script_id?: string;
}

interface RawStrategyItem {
  id?: string;
  title?: string;
  label?: string;
  name?: string;
  category?: string;
  desc?: string;
  description?: string;
  tagline?: string;
  rhythm?: string;
}

interface OpenResourceItem {
  name: string;
  type?: string;
  license?: string;
  desc?: string;
  url?: string;
}

interface WorksResponse {
  works?: RawWorkItem[];
  benchmarks?: RawWorkItem[];
  creative_strategies?: RawStrategyItem[];
  strategies?: RawStrategyItem[];
  writing_method?: string;
  open_resources?: OpenResourceItem[];
  resources?: OpenResourceItem[];
}

function normalizeWorks(list: RawWorkItem[]): BenchmarkWork[] {
  return list.map((w, i) => {
    const rawCover = (w.cover_image || w.cover_url || '').trim();
    const coverImage = rawCover
      ? /^(https?:\/\/|data:|blob:|\/)/i.test(rawCover)
        ? rawCover
        : `/${rawCover}`
      : undefined;
    return {
      id: w.id || `work_${i + 1}`,
      title: w.title || `标杆案例 #${i + 1}`,
      brand: w.brand || w.eyebrow || '',
      category: w.category || w.badge || '标杆案例',
      duration: w.duration || (w.total_sec ? `${w.total_sec}s` : '30s'),
      highlight: w.highlight || w.summary || '',
      structure:
        w.structure ||
        (w.segments || w.aspect_ratio
          ? `${w.segments ?? '-'} 段 · ${w.aspect_ratio || '16:9'} · ${w.total_sec ?? 30}s`
          : ''),
      cover_image: coverImage,
      linked_script_id: w.linked_script_id,
      takeaways: Array.isArray(w.takeaways) ? w.takeaways : [],
    };
  });
}

interface WorksMethodTabProps {
  view?: 'works' | 'method' | 'all';
}

export const WorksMethodTab: React.FC<WorksMethodTabProps> = ({ view = 'all' }) => {
  const [works, setWorks] = useState<BenchmarkWork[]>(FALLBACK_WORKS);
  const [brokenCovers, setBrokenCovers] = useState<Set<string>>(new Set());
  const [strategies, setStrategies] = useState<Array<{ id: string; label: string; desc: string; rhythm?: string }>>(
    CREATIVE_STRATEGIES,
  );
  const [writingMethod, setWritingMethod] = useState<string>(
    '核心结构：先定资产圣经（人物/场景/道具/光线/声音五锁定）-> 再拆 ≤10s 因果段落（每段明确起止状态与唯一动作变化）-> 同步生成中英文 H3 音画提示词。',
  );
  const [resources, setResources] = useState<OpenResourceItem[]>([
    { name: 'MiniMax-H3 视频提示词语法指南', license: '实测验证', desc: '单段 ≤10s、物理因果、环境拟音与 1–2s 英雄帧稳态留白。' },
    { name: 'OpenTimelineIO (OTIO)', license: 'Apache-2.0', url: 'https://github.com/AcademySoftwareFoundation/OpenTimelineIO', desc: '专业影视级镜头编号、入出点与轨道时间线开放标准。' },
    { name: 'FFmpeg 开源音视频工程管线', license: 'LGPL/GPL', url: 'https://ffmpeg.org/', desc: '标准音视频帧级剪裁、无损拼接与多轨混音管线。' },
  ]);

  const loadData = useCallback(() => {
    api
      .get<WorksResponse | RawWorkItem[]>('/api/v1/director/works')
      .then((res) => {
        if (Array.isArray(res) && res.length > 0) {
          setWorks(normalizeWorks(res));
          return;
        }
        const obj = res as WorksResponse;
        const list = obj?.works ?? obj?.benchmarks;
        if (Array.isArray(list) && list.length > 0) setWorks(normalizeWorks(list));
        const rawStrategies = obj?.creative_strategies ?? obj?.strategies;
        if (Array.isArray(rawStrategies) && rawStrategies.length > 0) {
          setStrategies(
            rawStrategies.map((s, idx) => ({
              id: s.id || `st_${idx}`,
              label: s.name || s.label || s.title || `策略 ${idx + 1}`,
              desc: s.tagline || s.desc || s.description || '',
              rhythm: s.rhythm,
            })),
          );
        }
        if (typeof obj?.writing_method === 'string' && obj.writing_method.trim()) {
          setWritingMethod(obj.writing_method.trim());
        }
        const rawRes = obj?.open_resources ?? obj?.resources;
        if (Array.isArray(rawRes) && rawRes.length > 0) setResources(rawRes);
      })
      .catch(() => undefined);
  }, []);

  useEffect(() => { loadData(); }, [loadData]);
  useAuthRefresh(loadData);

  const showWorks = view === 'all' || view === 'works';
  const showMethod = view === 'all' || view === 'method';

  return (
    <div className="space-y-6">
      {showWorks && (
        <section>
          <div className="mb-3 flex items-center gap-2">
            <Award className="h-4 w-4 text-[var(--accent)]" />
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">8 大标杆品牌片与短剧拆解案例</h2>
          </div>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-4">
            {works.map((w) => (
              <div key={w.id} className="studio-card flex flex-col overflow-hidden rounded-2xl">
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
                <div className="flex flex-1 flex-col p-4">
                  <div className="flex items-center justify-between gap-2">
                    <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">{w.category || '标杆案例'}</span>
                    <span className="font-mono text-[11px] text-[var(--text-muted)]">{w.duration || '30s'}</span>
                  </div>
                  <h3 className="mt-2.5 text-sm font-semibold text-[var(--text-primary)]">{w.title}</h3>
                  {w.brand && <div className="mt-0.5 font-mono text-[10px] text-[var(--text-muted)]">{w.brand}</div>}
                  {w.highlight && <p className="mt-2 text-xs leading-relaxed text-[var(--text-secondary)]">{w.highlight}</p>}
                  {w.structure && (
                    <div className="mt-2.5 rounded-xl bg-[var(--bg-elevated)] p-2.5 text-[11px] text-[var(--text-secondary)]">
                      <span className="font-semibold text-[var(--text-primary)]">拍点结构：</span>{w.structure}
                    </div>
                  )}
                  {w.takeaways && w.takeaways.length > 0 && (
                    <ul className="mt-2.5 space-y-1 border-t border-[var(--border-subtle)] pt-2.5">
                      {w.takeaways.map((tk, i) => (
                        <li key={i} className="flex items-start gap-1.5 text-[11px] text-[var(--text-secondary)]">
                          <CheckCircle2 className="mt-0.5 h-3 w-3 shrink-0 text-[var(--status-ok)]" />
                          <span>{tk}</span>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              </div>
            ))}
          </div>
        </section>
      )}
      {showMethod && (
        <section className="space-y-4">
          <div className="studio-card rounded-2xl p-5">
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">工业级导演分镜写作核心方法论</h2>
            <p className="mt-2 text-xs leading-relaxed text-[var(--text-secondary)]">{writingMethod}</p>
          </div>
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <div className="studio-card rounded-2xl p-5">
              <div className="mb-3 flex items-center gap-2">
                <Compass className="h-4 w-4 text-[var(--accent)]" />
                <h2 className="text-sm font-semibold text-[var(--text-primary)]">4 大商业广告创意策略矩阵</h2>
              </div>
              <div className="space-y-2.5">
                {strategies.map((st, idx) => (
                  <div key={st.id} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
                    <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
                      <span className="font-mono text-[var(--accent)]">0{idx + 1}</span>
                      <span>{st.label}</span>
                    </div>
                    <p className="mt-1 text-xs text-[var(--text-secondary)]">{st.desc}</p>
                    {st.rhythm && <p className="mt-1 font-mono text-[11px] text-[var(--text-muted)]">节奏：{st.rhythm}</p>}
                  </div>
                ))}
              </div>
            </div>
            <div className="studio-card rounded-2xl p-5">
              <div className="mb-3 flex items-center gap-2">
                <BookOpen className="h-4 w-4 text-[var(--status-ok)]" />
                <h2 className="text-sm font-semibold text-[var(--text-primary)]">开源规范与工具链参考</h2>
              </div>
              <div className="space-y-2.5">
                {resources.map((res, idx) => (
                  <div key={idx} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
                    <div className="flex items-center justify-between gap-2">
                      {res.url ? (
                        <a href={res.url} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--accent)] hover:underline">
                          <Layers className="h-3.5 w-3.5" /><span>{res.name}</span><ExternalLink className="h-3 w-3" />
                        </a>
                      ) : (
                        <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
                          <Layers className="h-3.5 w-3.5 text-[var(--accent)]" />{res.name}
                        </span>
                      )}
                      {(res.license || res.type) && (
                        <span className="rounded bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[10px] text-[var(--status-ok)]">
                          {res.license || res.type}
                        </span>
                      )}
                    </div>
                    {res.desc && <p className="mt-1 text-xs text-[var(--text-secondary)]">{res.desc}</p>}
                  </div>
                ))}
              </div>
            </div>
          </div>
        </section>
      )}
    </div>
  );
};
