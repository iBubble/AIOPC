import React, { useEffect, useMemo, useState } from 'react';
import { AlertTriangle, CheckCircle2, Cpu, Database, ExternalLink, Server, Shield } from 'lucide-react';
import { fetchOpenDatasets } from './api';
import { HardwareCapabilityPanel } from './HardwareCapabilityPanel';
import type { HardwareCapabilityItem, OpenDatasetItem, OpenModelItem } from './types';

/**
 * Tab 4：开源模型与许可（模型清单 + :29196 ONNX vs CPU 降级能力 + 合规数据集许可）
 */
export const OpenModelsTab: React.FC = () => {
  const [models, setModels] = useState<OpenModelItem[]>([]);
  const [datasets, setDatasets] = useState<OpenDatasetItem[]>([]);
  const [hardwareCapabilities, setHardwareCapabilities] = useState<HardwareCapabilityItem[]>([]);
  const [fallback, setFallback] = useState(false);
  const [commercialFilter, setCommercialFilter] = useState<'all' | 'commercial' | 'research'>('all');

  useEffect(() => {
    void fetchOpenDatasets().then((res) => {
      setModels(res.models);
      setDatasets(res.datasets);
      setHardwareCapabilities(res.hardwareCapabilities);
      setFallback(res.fallback);
    });
  }, []);

  const filteredModels = useMemo(
    () =>
      models.filter((m) =>
        commercialFilter === 'all' ? true : commercialFilter === 'commercial' ? m.commercial_ok : !m.commercial_ok,
      ),
    [commercialFilter, models],
  );

  const filteredDatasets = useMemo(
    () =>
      datasets.filter((d) =>
        commercialFilter === 'all' ? true : commercialFilter === 'commercial' ? d.commercial_ok : !d.commercial_ok,
      ),
    [commercialFilter, datasets],
  );

  return (
    <div className="space-y-5">
      {/* 合规提示与筛选条 */}
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div className="flex items-center gap-2.5 text-xs text-[var(--text-secondary)]">
          <Shield className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <span>
            商业发行前请核对开源模型与数据集许可条款，严格隔离学术非商用权重（如 AMASS / Depth-Anything NC 权重）。
          </span>
        </div>

        <div className="flex items-center gap-2">
          {fallback && (
            <span className="rounded-full bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] text-[var(--text-muted)]">
              内置合规基准目录
            </span>
          )}
          <div className="inline-flex rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-xs">
            {([
              { id: 'all', label: '全部条目' },
              { id: 'commercial', label: '支持商用' },
              { id: 'research', label: '限学术/需授权' },
            ] as const).map((opt) => (
              <button
                key={opt.id}
                type="button"
                onClick={() => setCommercialFilter(opt.id)}
                className={`rounded-lg px-2.5 py-1 font-medium transition-colors ${
                  commercialFilter === opt.id
                    ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                    : 'text-[var(--text-secondary)]'
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>
      </div>

      <HardwareCapabilityPanel items={hardwareCapabilities} />

      {/* 开源动作与深度推理模型 */}
      <section className="space-y-3">
        <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
          <Cpu className="h-4 w-4 text-[var(--accent)]" />
          <span>开源动作模型与本地 SRVOR 映射（{filteredModels.length}）</span>
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {filteredModels.map((m) => (
            <div key={m.id} className="studio-card rounded-2xl p-4 space-y-2.5">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <h3 className="text-sm font-semibold text-[var(--text-primary)]">{m.name}</h3>
                    {m.repo_url && (
                      <a
                        href={m.repo_url}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex items-center gap-0.5 text-[11px] text-[var(--accent)] hover:underline"
                      >
                        <ExternalLink className="h-3 w-3" />源码
                      </a>
                    )}
                  </div>
                  <p className="text-[11px] text-[var(--text-muted)]">
                    {[m.category, m.organization].filter(Boolean).join(' · ')}
                  </p>
                </div>
                <span
                  className="inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium"
                  style={{
                    color: m.commercial_ok ? 'var(--status-ok)' : 'var(--status-warn)',
                    backgroundColor: m.commercial_ok ? 'var(--status-ok-soft)' : 'var(--status-warn-soft)',
                  }}
                >
                  {m.commercial_ok ? <CheckCircle2 className="h-3 w-3" /> : <AlertTriangle className="h-3 w-3" />}
                  <span>{m.commercial_ok ? '可商用部署' : '注意授权边界'}</span>
                </span>
              </div>

              {m.summary && (
                <p className="text-xs leading-relaxed text-[var(--text-secondary)]">{m.summary}</p>
              )}

              <div className="space-y-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 text-[11px]">
                <div className="flex items-center gap-1.5 text-[var(--text-primary)]">
                  <Server className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />
                  <span className="font-mono break-all">{m.srvor_mapping}</span>
                </div>
                {m.local_path && (
                  <div className="font-mono text-[var(--text-muted)] break-all">权重路径：{m.local_path}</div>
                )}
                <div className="text-[var(--text-secondary)]">许可协议：{m.license}</div>
                <div className="text-[var(--text-secondary)]">合规提示：{m.commercial_note}</div>
                {m.cpu_fallback_note && (
                  <div className="rounded-lg bg-[var(--bg-elevated)] px-2 py-1 text-[var(--text-muted)]">
                    降级策略：{m.cpu_fallback_note}
                  </div>
                )}
                {m.recommended_modules && m.recommended_modules.length > 0 && (
                  <div className="flex flex-wrap gap-1 pt-1">
                    {m.recommended_modules.map((mod) => (
                      <span
                        key={mod}
                        className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 text-[10px] text-[var(--text-secondary)]"
                      >
                        {mod}
                      </span>
                    ))}
                  </div>
                )}
              </div>
            </div>
          ))}
        </div>
      </section>

      {/* 开源动作与分割数据集 */}
      <section className="space-y-3">
        <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
          <Database className="h-4 w-4 text-[var(--accent)]" />
          <span>开源动作基准数据集与许可清单（{filteredDatasets.length}）</span>
        </div>

        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          {filteredDatasets.map((ds) => (
            <div key={ds.id} className="studio-card rounded-2xl p-4 space-y-2">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <h4 className="text-xs font-semibold text-[var(--text-primary)]">{ds.name}</h4>
                    {ds.source_url && (
                      <a
                        href={ds.source_url}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex items-center gap-0.5 text-[10px] text-[var(--accent)] hover:underline"
                      >
                        <ExternalLink className="h-2.5 w-2.5" />主页
                      </a>
                    )}
                  </div>
                  {ds.category && (
                    <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">{ds.category}</div>
                  )}
                </div>
                <span
                  className="shrink-0 rounded-full px-2 py-0.5 text-[10px] font-medium"
                  style={{
                    color: ds.commercial_ok ? 'var(--status-ok)' : 'var(--status-err)',
                    backgroundColor: ds.commercial_ok ? 'var(--status-ok-soft)' : 'var(--status-err-soft)',
                  }}
                >
                  {ds.commercial_ok ? '署名可商用' : '仅限学术非商用'}
                </span>
              </div>
              {ds.description && (
                <p className="text-xs leading-relaxed text-[var(--text-secondary)]">{ds.description}</p>
              )}
              <div className="font-mono text-[11px] text-[var(--text-muted)]">规模：{ds.scale}</div>
              {ds.format && (
                <div className="text-[11px] text-[var(--text-muted)]">格式：{ds.format}</div>
              )}
              <div className="text-xs text-[var(--text-secondary)]">协议：{ds.license}</div>
              {(ds.usage_scope || ds.commercial_note) && (
                <div className="rounded-lg bg-[var(--bg-elevated)] px-2.5 py-1.5 text-[11px] text-[var(--text-secondary)]">
                  OPC 适用：{ds.usage_scope || ds.commercial_note}
                </div>
              )}
            </div>
          ))}
        </div>
      </section>
    </div>
  );
};
