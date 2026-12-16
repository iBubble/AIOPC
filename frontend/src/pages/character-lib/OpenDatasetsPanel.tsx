import React, { useState } from 'react';
import { ChevronDown, ChevronRight, Scale } from 'lucide-react';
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
              {datasets.map((ds) => (
                <div key={ds.name} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 space-y-1">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-semibold text-[var(--text-primary)]">{ds.name}</span>
                    <span className="rounded bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] text-[var(--accent)]">
                      {ds.license}
                    </span>
                  </div>
                  {ds.scope && <p className="text-[11px] text-[var(--text-secondary)]">{ds.scope}</p>}
                  {(ds.commercial_use || ds.notes) && (
                    <p className="text-[11px] text-[var(--text-muted)]">{ds.commercial_use || ds.notes}</p>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
