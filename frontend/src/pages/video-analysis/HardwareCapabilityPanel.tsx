import React from 'react';
import { AlertTriangle, CheckCircle2, Cpu, Server } from 'lucide-react';
import type { HardwareCapabilityItem } from './types';

const STATUS_STYLE: Record<
  HardwareCapabilityItem['status'],
  { label: string; color: string; bg: string }
> = {
  onnx_ready: { label: ':29196 ONNX 实测可用', color: 'var(--status-ok)', bg: 'var(--status-ok-soft)' },
  npu_ready: { label: 'NPU 实测可用', color: 'var(--accent)', bg: 'var(--accent-soft)' },
  cpu_fallback: { label: 'CPU 降级模式', color: 'var(--status-warn)', bg: 'var(--status-warn-soft)' },
  unavailable: { label: '未挂载权重 / 已替代', color: 'var(--text-muted)', bg: 'var(--bg-elevated)' },
};

export const HardwareCapabilityPanel: React.FC<{ items: HardwareCapabilityItem[] }> = ({ items }) => (
  <section className="studio-card rounded-2xl p-4 space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
        <Server className="h-4 w-4 text-[var(--accent)]" />
        <span>:29196 ONNX 实测能力与 CPU 降级运行边界矩阵</span>
      </div>
      <span className="font-mono text-[10px] text-[var(--text-muted)]">
        ARM64 192 核 · media-venv 无 onnxruntime · 统一 HTTP 复用 :29196
      </span>
    </div>

    <div className="grid grid-cols-1 gap-2.5 md:grid-cols-2">
      {items.map((item) => {
        const st = STATUS_STYLE[item.status] || STATUS_STYLE.cpu_fallback;
        return (
          <div
            key={item.id}
            className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs space-y-1.5"
          >
            <div className="flex flex-wrap items-center justify-between gap-1.5">
              <span className="font-semibold text-[var(--text-primary)]">{item.name}</span>
              <span
                className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium"
                style={{ color: st.color, backgroundColor: st.bg }}
              >
                {item.status === 'unavailable' ? (
                  <AlertTriangle className="h-3 w-3" />
                ) : item.status === 'cpu_fallback' ? (
                  <Cpu className="h-3 w-3" />
                ) : (
                  <CheckCircle2 className="h-3 w-3" />
                )}
                <span>{st.label}</span>
              </span>
            </div>
            <div className="font-mono text-[10px] text-[var(--accent)] break-all">{item.runtime}</div>
            <div className="text-[11px] text-[var(--text-secondary)]">实测指标：{item.latency_note}</div>
            <div className="rounded-lg bg-[var(--bg-input)] px-2.5 py-1.5 text-[11px] text-[var(--text-muted)]">
              降级/边界：{item.fallback_note}
            </div>
          </div>
        );
      })}
    </div>
  </section>
);
