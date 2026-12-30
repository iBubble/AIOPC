import React, { useMemo, useState } from 'react';
import { CheckCircle2, GitBranch, Layers, Puzzle, Search, Server, ShieldCheck } from 'lucide-react';
import type { LoraPluginItem, ServiceComponentItem, SystemComplianceLineageSummary, WorkflowItem } from './types';

interface WorkflowsTabProps {
  workflows: WorkflowItem[];
}

export const WorkflowsTab: React.FC<WorkflowsTabProps> = ({ workflows }) => (
  <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
    {workflows.map((wf) => (
      <div key={wf.id} className="studio-card flex flex-col justify-between rounded-2xl p-5">
        <div>
          <div className="flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-1.5 font-mono text-[11px] font-semibold text-[var(--accent)]">
              <Layers className="h-3.5 w-3.5" />{wf.id}
            </span>
            <span className={`rounded-full px-2 py-0.5 text-[10px] font-medium ${wf.status === 'ready' ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
              {wf.status === 'ready' ? '已就绪' : wf.status}
            </span>
          </div>
          <h3 className="mt-2 text-sm font-semibold text-[var(--text-primary)]">{wf.name}</h3>
          <p className="mt-1.5 text-xs leading-relaxed text-[var(--text-secondary)]">{wf.description}</p>
        </div>
        <div className="mt-4 space-y-2 border-t border-[var(--border-subtle)] pt-3">
          <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
            <span>所属模块：{wf.module}</span>
            <span className="font-mono text-[var(--text-secondary)]">{wf.engine}</span>
          </div>
          {wf.tags && wf.tags.length > 0 && (
            <div className="flex flex-wrap gap-1.5">
              {wf.tags.map((tag) => (
                <span key={tag} className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 text-[10px] text-[var(--text-secondary)]">{tag}</span>
              ))}
            </div>
          )}
        </div>
      </div>
    ))}
  </div>
);

interface PluginsTabProps {
  loras: LoraPluginItem[];
  services: ServiceComponentItem[];
  summary?: SystemComplianceLineageSummary;
}

export const PluginsTab: React.FC<PluginsTabProps> = ({ loras, services, summary }) => {
  const [engine, setEngine] = useState('all');
  const [keyword, setKeyword] = useState('');

  const engines = useMemo(() => ['all', ...Array.from(new Set(loras.map((l) => l.engine)))], [loras]);
  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return loras.filter((item) => {
      if (engine !== 'all' && item.engine !== engine) return false;
      if (!q) return true;
      return `${item.display_name} ${item.id} ${item.category} ${item.description_zh}`.toLowerCase().includes(q);
    });
  }, [loras, engine, keyword]);

  return (
    <div className="space-y-5">
      <div className="studio-card rounded-2xl p-5">
        <div className="mb-3 flex items-center justify-between">
          <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
            <Server className="h-4 w-4 text-[var(--accent)]" />
            <span>核心服务组件只读运维状态</span>
          </div>
          <span className="inline-flex items-center gap-1 rounded-full bg-[var(--bg-elevated)] px-2.5 py-0.5 text-[11px] text-[var(--text-muted)]">
            <ShieldCheck className="h-3 w-3 text-[var(--status-ok)]" />只读受控，不干扰 NPU 存量容器
          </span>
        </div>
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          {services.map((svc) => (
            <div key={svc.name} className="flex items-start justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className={`h-2 w-2 rounded-full ${svc.status === 'online' ? 'bg-[var(--status-ok)]' : 'bg-[var(--status-warn)]'}`} />
                  <span className="text-xs font-semibold text-[var(--text-primary)]">{svc.name}</span>
                  <span className="font-mono text-[10px] text-[var(--text-muted)]">{svc.endpoint}</span>
                </div>
                <p className="mt-1 text-[11px] text-[var(--text-secondary)]">{svc.note}</p>
              </div>
              <span className="shrink-0 rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">{svc.mode}</span>
            </div>
          ))}
        </div>
      </div>

      {summary && (
        <div className="studio-card rounded-2xl p-5 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
              <GitBranch className="h-4 w-4 text-[var(--status-ok)]" />
              <span>合规与血缘治理摘要</span>
            </div>
            <span className="font-mono text-[11px] text-[var(--status-ok)]">{summary.complianceMode}</span>
          </div>
          <div className="grid grid-cols-1 gap-3 text-xs sm:grid-cols-3">
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <div className="text-[11px] text-[var(--text-muted)]">开源模型与数据集合规</div>
              <div className="mt-1 font-mono font-semibold text-[var(--text-primary)]">
                {summary.openModelsCount} 模型 · {summary.openDatasetsCount} 数据集
              </div>
              <div className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
                已隔离 NC 学术非商用权重，支持商用 {summary.commercialModelsCount} 项
              </div>
            </div>
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <div className="text-[11px] text-[var(--text-muted)]">资产血缘追踪（asset_lineage_edges）</div>
              <div className="mt-1 font-mono font-semibold text-[var(--text-primary)]">
                {summary.lineageEdgesTotal} 条记录边
              </div>
              <div className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
                追踪 原片 → 白模/深度 → 重绘/复刻/超分 完整链路
              </div>
            </div>
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <div className="text-[11px] text-[var(--text-muted)]">已实测 H3 PEFT LoRA</div>
              <div className="mt-1 font-mono font-semibold text-[var(--text-primary)]">
                {summary.peftLoraCount}+ 全栈 ({summary.testedH3LoraCount} H3)
              </div>
              <div className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
                单路 JSON 挂载 /mnt/data/srvor/weights/loras/
              </div>
            </div>
          </div>
        </div>
      )}

      <div className="studio-card rounded-2xl p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
            <Puzzle className="h-4 w-4 text-[var(--accent)]" />
            <span>19+ LoRA 权重插件目录（{filtered.length}/{loras.length}）</span>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <select value={engine} onChange={(e) => setEngine(e.target.value)} className="studio-input rounded-lg px-2.5 py-1.5 text-xs">
              {engines.map((eng) => <option key={eng} value={eng}>{eng === 'all' ? '全部引擎' : eng}</option>)}
            </select>
            <div className="relative">
              <Search className="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-[var(--text-muted)]" />
              <input value={keyword} onChange={(e) => setKeyword(e.target.value)} placeholder="检索 LoRA 名称或分类..." className="studio-input rounded-lg py-1.5 pl-8 pr-3 text-xs" />
            </div>
          </div>
        </div>
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
          {filtered.map((lora) => (
            <div key={lora.id} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{lora.display_name}</span>
                {lora.verified && (
                  <span className="inline-flex shrink-0 items-center gap-0.5 rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 text-[10px] font-medium text-[var(--status-ok)]">
                    <CheckCircle2 className="h-3 w-3" />NPU实测
                  </span>
                )}
              </div>
              <div className="mt-1 flex flex-wrap gap-1.5 font-mono text-[10px] text-[var(--text-muted)]">
                <span>{lora.engine}</span>
                <span>·</span>
                <span>权重 {lora.default_scale}</span>
                <span>·</span>
                <span>{lora.size_mb} MB</span>
              </div>
              <p className="mt-2 text-xs leading-relaxed text-[var(--text-secondary)]">{lora.description_zh}</p>
              {lora.local_path && (
                <div className="mt-1.5 truncate font-mono text-[10px] text-[var(--text-muted)]" title={lora.local_path}>
                  {lora.local_path}
                </div>
              )}
              {lora.verify_note && (
                <div className="mt-1 text-[10px] text-[var(--status-ok)]">{lora.verify_note}</div>
              )}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
};
