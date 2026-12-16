import React, { useMemo, useState } from 'react';
import { CheckCircle2, Layers, Puzzle, Search, Server, ShieldCheck } from 'lucide-react';
import type { LoraPluginItem, ServiceComponentItem, WorkflowItem } from './types';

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
}

export const PluginsTab: React.FC<PluginsTabProps> = ({ loras, services }) => {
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

      <div className="studio-card rounded-2xl p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
            <Puzzle className="h-4 w-4 text-[var(--accent)]" />
            <span>LoRA 权重插件目录（{filtered.length}/{loras.length}）</span>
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
            </div>
          ))}
        </div>
      </div>
    </div>
  );
};
