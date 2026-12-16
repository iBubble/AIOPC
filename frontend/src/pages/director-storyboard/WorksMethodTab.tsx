import React, { useEffect, useState } from 'react';
import { Award, BookOpen, CheckCircle2, Compass, Layers } from 'lucide-react';
import { api } from '@/lib/api';
import { CREATIVE_STRATEGIES, FALLBACK_WORKS, type BenchmarkWork } from './types';

interface WorksResponse {
  works?: BenchmarkWork[];
  benchmarks?: BenchmarkWork[];
  strategies?: { id?: string; title?: string; label?: string; desc?: string; description?: string }[];
  resources?: { name: string; license?: string; desc?: string; url?: string }[];
}

export const WorksMethodTab: React.FC = () => {
  const [works, setWorks] = useState<BenchmarkWork[]>(FALLBACK_WORKS);
  const [resources, setResources] = useState<{ name: string; license?: string; desc?: string; url?: string }[]>([
    { name: 'ShotGrid / OpenTimelineIO 影视分镜标准', license: 'Apache-2.0', desc: '专业影视级镜头编号、入出点与轨道时间线规范。' },
    { name: 'MiniMax-H3 本地运镜提示词手册', license: 'KUNGONG 实测', desc: '单段 ≤10s、首尾帧平滑过渡与 4 套运镜 LoRA 协同技巧。' },
    { name: 'Qwen-Image-Edit 资产圣经一致性工作流', license: 'Apache-2.0', desc: '先定三视图与光影圣经，再进视频生成锁定主体一致性。' },
  ]);

  useEffect(() => {
    api
      .get<WorksResponse | BenchmarkWork[]>('/api/v1/director/works')
      .then((res) => {
        if (Array.isArray(res) && res.length > 0) {
          setWorks(res);
          return;
        }
        const obj = res as WorksResponse;
        const list = obj?.works ?? obj?.benchmarks;
        if (Array.isArray(list) && list.length > 0) setWorks(list);
        if (Array.isArray(obj?.resources) && obj.resources.length > 0) setResources(obj.resources);
      })
      .catch(() => {
        // 保留内置 8 大标杆案例与完整方法论
      });
  }, []);

  return (
    <div className="space-y-6">
      <section>
        <div className="mb-3 flex items-center gap-2">
          <Award className="h-4 w-4 text-[var(--accent)]" />
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">8 大标杆品牌片与短剧拆解案例</h2>
        </div>
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-4">
          {works.map((w) => (
            <div key={w.id} className="studio-card flex flex-col rounded-2xl p-4">
              <div className="flex items-center justify-between gap-2">
                <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                  {w.category || '标杆案例'}
                </span>
                <span className="font-mono text-[11px] text-[var(--text-muted)]">{w.duration || '30s'}</span>
              </div>
              <h3 className="mt-2.5 text-sm font-semibold text-[var(--text-primary)]">{w.title}</h3>
              {w.brand && <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">{w.brand}</div>}
              {w.highlight && <p className="mt-2 text-xs leading-relaxed text-[var(--text-secondary)]">{w.highlight}</p>}
              {w.structure && (
                <div className="mt-2.5 rounded-xl bg-[var(--bg-elevated)] p-2.5 text-[11px] text-[var(--text-secondary)]">
                  <span className="font-semibold text-[var(--text-primary)]">拍点结构：</span>
                  {w.structure}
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
          ))}
        </div>
      </section>

      <section className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div className="studio-card rounded-2xl p-5">
          <div className="mb-3 flex items-center gap-2">
            <Compass className="h-4 w-4 text-[var(--accent)]" />
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">4 大商业广告创意策略矩阵</h2>
          </div>
          <div className="space-y-2.5">
            {CREATIVE_STRATEGIES.map((st, idx) => (
              <div key={st.id} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
                <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
                  <span className="font-mono text-[var(--accent)]">0{idx + 1}</span>
                  <span>{st.label}</span>
                </div>
                <p className="mt-1 text-xs text-[var(--text-secondary)]">{st.desc}</p>
              </div>
            ))}
          </div>
        </div>

        <div className="studio-card rounded-2xl p-5">
          <div className="mb-3 flex items-center gap-2">
            <BookOpen className="h-4 w-4 text-[var(--status-ok)]" />
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">影视分镜工业方法与开源参考</h2>
          </div>
          <div className="space-y-2.5">
            {resources.map((res, idx) => (
              <div key={idx} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
                    <Layers className="h-3.5 w-3.5 text-[var(--accent)]" />
                    {res.name}
                  </span>
                  {res.license && (
                    <span className="rounded bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[10px] text-[var(--status-ok)]">
                      {res.license}
                    </span>
                  )}
                </div>
                {res.desc && <p className="mt-1 text-xs text-[var(--text-secondary)]">{res.desc}</p>}
              </div>
            ))}
          </div>
        </div>
      </section>
    </div>
  );
};
