import React, { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowRight, Compass, Sparkles } from 'lucide-react';
import { COMMERCIAL_WORKFLOW_GUIDES } from './WorkflowGuideData';

interface WorkflowGuideCardProps {
  compact?: boolean;
}

/** 说明书 p.103「9 条按任务找操作一站式商业引导流」交互卡片 */
export const WorkflowGuideCard: React.FC<WorkflowGuideCardProps> = ({ compact = false }) => {
  const navigate = useNavigate();
  const [filterCat, setFilterCat] = useState<string>('全部');

  const categories = ['全部', '数字人', '电商与导演', '剪辑与复刻', '客服与矩阵'];
  const visibleGuides = COMMERCIAL_WORKFLOW_GUIDES.filter((g) => {
    if (filterCat === '全部') return true;
    if (filterCat === '数字人') return ['01', '02', '03'].includes(g.num);
    if (filterCat === '电商与导演') return ['04', '05'].includes(g.num);
    if (filterCat === '剪辑与复刻') return ['06', '07'].includes(g.num);
    return ['08', '09'].includes(g.num);
  });

  return (
    <section className="studio-card space-y-4 rounded-2xl p-5">
      <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-subtle)] pb-3">
        <div>
          <div className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--accent)]">
            <Compass className="h-4 w-4" />
            <span>跨功能操作指南 · 按任务找操作</span>
          </div>
          <h3 className="mt-1 text-sm font-semibold text-[var(--text-primary)]">
            9 条一站式商业生产引导流（点击任意步骤直达对应模块）
          </h3>
          <p className="mt-0.5 text-xs text-[var(--text-muted)]">
            从左到右依次点击执行，数字标签对应《桌面端全功能使用说明书》图解页码。
          </p>
        </div>

        <div className="flex flex-wrap gap-1.5">
          {categories.map((cat) => (
            <button
              key={cat}
              type="button"
              onClick={() => setFilterCat(cat)}
              className={`rounded-lg border px-2.5 py-1 text-[11px] font-medium transition-colors ${
                filterCat === cat
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {cat}
            </button>
          ))}
        </div>
      </div>

      <div className={`grid grid-cols-1 gap-3 ${compact ? 'lg:grid-cols-2' : 'xl:grid-cols-3 lg:grid-cols-2'}`}>
        {visibleGuides.map((guide) => (
          <article
            key={guide.id}
            className="flex flex-col justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5 transition-colors hover:border-[var(--accent-border)]"
          >
            <div className="flex items-start justify-between gap-2">
              <div className="flex items-start gap-2">
                <span className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-lg bg-[var(--accent-soft)] font-mono text-xs font-bold text-[var(--accent)]">
                  {guide.num}
                </span>
                <div>
                  <h4 className="text-xs font-semibold text-[var(--text-primary)]">{guide.title}</h4>
                  <span className="text-[10px] text-[var(--text-muted)]">{guide.category}</span>
                </div>
              </div>
              <Sparkles className="h-3.5 w-3.5 shrink-0 text-[var(--accent)] opacity-70" />
            </div>

            <div className="flex flex-wrap items-center gap-1.5">
              {guide.steps.map((step, idx) => (
                <React.Fragment key={`${guide.id}-${step.label}`}>
                  <button
                    type="button"
                    onClick={() => navigate(step.to)}
                    title={`直达 ${step.to}（说明书 p.${step.pageRef}）`}
                    className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[11px] font-medium text-[var(--text-primary)] transition-colors hover:border-[var(--accent)] hover:bg-[var(--accent-soft)] hover:text-[var(--accent)]"
                  >
                    <span>{step.label}</span>
                    <span className="font-mono text-[9px] text-[var(--text-muted)]">p.{step.pageRef}</span>
                  </button>
                  {idx < guide.steps.length - 1 && (
                    <ArrowRight className="h-3 w-3 shrink-0 text-[var(--text-muted)]" />
                  )}
                </React.Fragment>
              ))}
            </div>
          </article>
        ))}
      </div>

      <p className="text-[11px] text-[var(--text-muted)]">
        验收提示：检查成片时先看开头、结尾和转场，再完整播放一遍，核对配音、字幕和画面是否一致。
      </p>
    </section>
  );
};
