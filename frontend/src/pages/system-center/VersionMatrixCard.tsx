import React from 'react';
import { Activity, Cpu, GitBranch, Layers, ShieldCheck } from 'lucide-react';
import type { HostTelemetry, SystemComplianceLineageSummary } from './types';

interface VersionMatrixCardProps {
  summary: SystemComplianceLineageSummary;
  telemetry: HostTelemetry;
}

/**
 * v2.0.0 版本牌：6×NPU (NPU 2-7) + 11 模型探活 + 19+ LoRA + 合规/血缘摘要
 */
export const VersionMatrixCard: React.FC<VersionMatrixCardProps> = ({ summary, telemetry }) => {
  const onlineModels = telemetry.srvor_models.filter((m) => m.online).length;
  const totalModels = telemetry.srvor_models.length;
  const onlineNpus = telemetry.npus.filter((n) => n.health === 'OK').length;

  return (
    <section className="studio-card rounded-2xl border-[var(--accent-border)] p-4 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <span className="rounded-lg bg-[var(--accent)] px-2.5 py-0.5 font-mono text-xs font-bold text-[var(--accent-fg)]">
            {summary.version}
          </span>
          <span className="text-xs font-semibold text-[var(--text-primary)]">
            AI-OPC 全本地全模态算力矩阵 · Wave C (M4+M5) 竣工版
          </span>
        </div>
        <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 font-mono text-[10px] font-medium text-[var(--status-ok)]">
          <ShieldCheck className="h-3 w-3" />
          <span>{summary.complianceMode}</span>
        </span>
      </div>

      <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-4">
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
          <div className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
            <Cpu className="h-3.5 w-3.5 text-[var(--accent)]" />
            <span>6×NPU (NPU 2–7)</span>
          </div>
          <div className="mt-1 font-mono text-lg font-semibold text-[var(--text-primary)]">
            {onlineNpus}/{telemetry.npus.length} <span className="text-xs font-normal text-[var(--status-ok)]">在线</span>
          </div>
          <div className="text-[10px] text-[var(--text-muted)]">Ascend 910B4-1 · NPU 0–1 隔离</div>
        </div>

        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
          <div className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
            <Activity className="h-3.5 w-3.5 text-[var(--status-ok)]" />
            <span>11 模型实时探活</span>
          </div>
          <div className="mt-1 font-mono text-lg font-semibold text-[var(--text-primary)]">
            {onlineModels}/{totalModels} <span className="text-xs font-normal text-[var(--status-ok)]">就绪</span>
          </div>
          <div className="text-[10px] text-[var(--text-muted)]">全本地 SRVOR + MediaWorker</div>
        </div>

        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
          <div className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
            <Layers className="h-3.5 w-3.5 text-[var(--accent)]" />
            <span>19+ LoRA 与加速清单</span>
          </div>
          <div className="mt-1 font-mono text-lg font-semibold text-[var(--text-primary)]">
            {summary.peftLoraCount}+ <span className="text-xs font-normal text-[var(--text-secondary)]">({summary.verifiedLoraCount} 实测)</span>
          </div>
          <div className="text-[10px] text-[var(--text-muted)]">含 H3 {summary.testedH3LoraCount} PEFT LoRA + {summary.turboCount} Turbo</div>
        </div>

        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
          <div className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
            <GitBranch className="h-3.5 w-3.5 text-[var(--status-ok)]" />
            <span>合规与血缘摘要</span>
          </div>
          <div className="mt-1 font-mono text-lg font-semibold text-[var(--text-primary)]">
            {summary.openModelsCount} 模型 · {summary.openDatasetsCount} 数据集
          </div>
          <div className="text-[10px] text-[var(--text-muted)]">
            血缘边 {summary.lineageEdgesTotal} 条 · nsfw_flag / compliance_meta 守卫
          </div>
        </div>
      </div>

      {summary.hardwareBoundaries.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {summary.hardwareBoundaries.map((item, i) => (
            <span
              key={i}
              className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] px-2.5 py-1 text-[10px] text-[var(--text-secondary)]"
            >
              {item}
            </span>
          ))}
        </div>
      )}
    </section>
  );
};
