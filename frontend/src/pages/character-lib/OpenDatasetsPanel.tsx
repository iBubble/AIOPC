import React, { useState } from 'react';
import { ChevronDown, ChevronRight, ExternalLink, Scale } from 'lucide-react';
import type { OpenDatasetItem } from './types';

interface OpenDatasetsPanelProps {
  datasets: OpenDatasetItem[];
}

/** 底部折叠区：开源动作数据集与合规许可清单 */
export const OpenDatasetsPanel: React.FC<OpenDatasetsPanelProps> = ({ datasets }) => {
  const [open, setOpen] = useState(false);

  return (
    <div className="studio-card overflow-hidden rounded-2xl">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        className="flex w-full items-center justify-between px-4 py-3 text-left hover:bg-[var(--bg-hover)]"
      >
        <span className="inline-flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
          <Scale className="h-4 w-4 text-[var(--accent)]" />
          开源动作数据集与合规许可清单（{datasets.length}）
        </span>
        {open ? <ChevronDown className="h-4 w-4 text-[var(--text-muted)]" /> : <ChevronRight className="h-4 w-4 text-[var(--text-muted)]" />}
      </button>

      {open && (
        <div className="border-t border-[var(--border-subtle)] p-4">
          {datasets.length === 0 ? (
            <p className="text-xs text-[var(--text-muted)]">暂未拉取到开源数据集许可清单。</p>
          ) : (
            <div className="grid grid-cols-1 gap-2.5 md:grid-cols-2">
              {datasets.map((ds) => {
                const href = ds.source_url || ds.url;
                const summary = ds.description_zh || ds.scope || ds.notes || '';
                const commercialOk = ds.commercial_allowed === true;
                return (
                  <div key={ds.id || ds.name} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 space-y-1.5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      {href ? (
                        <a
                          href={href}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="inline-flex items-center gap-1 text-xs font-semibold text-[var(--text-primary)] hover:text-[var(--accent)]"
                        >
                          <span>{ds.name}</span>
                          <ExternalLink className="h-3 w-3 shrink-0 text-[var(--accent)]" />
                        </a>
                      ) : (
                        <span className="text-xs font-semibold text-[var(--text-primary)]">{ds.name}</span>
                      )}
                      {typeof ds.commercial_allowed === 'boolean' && (
                        <span
                          className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                          style={{
                            backgroundColor: commercialOk ? 'var(--status-ok-soft)' : 'var(--status-warn-soft)',
                            color: commercialOk ? 'var(--status-ok)' : 'var(--status-warn)',
                          }}
                        >
                          {commercialOk ? '可商用许可' : '仅限学术研究'}
                        </span>
                      )}
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      {ds.category && (
                        <span className="rounded bg-[var(--bg-surface)] px-1.5 py-0.5 text-[10px] text-[var(--text-secondary)]">
                          {ds.category}
                        </span>
                      )}
                      {ds.license && (
                        <span className="rounded bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--accent)]">
                          {ds.license}
                        </span>
                      )}
                    </div>
                    {ds.scale && <p className="font-mono text-[10px] text-[var(--text-muted)]">规模：{ds.scale}</p>}
                    {summary && <p className="text-[11px] leading-relaxed text-[var(--text-secondary)]">{summary}</p>}
                    {(ds.use_in_opc || ds.commercial_use) && (
                      <p className="text-[11px] text-[var(--text-muted)]">
                        应用说明：{ds.use_in_opc || ds.commercial_use}
                      </p>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
