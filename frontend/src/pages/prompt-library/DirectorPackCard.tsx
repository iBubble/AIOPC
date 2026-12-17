import React, { useState } from 'react';
import { ChevronDown, ChevronUp, Clapperboard, Download, Layers, Send, Trash2 } from 'lucide-react';
import { isBuiltinDirectorPack, type DirectorPack } from './types';

interface DirectorPackCardProps {
  pack: DirectorPack;
  exportingId: string | null;
  deletingId: string | null;
  onSendToDirector: (pack: DirectorPack) => void;
  onExportZip: (pack: DirectorPack) => void;
  onDeletePack: (pack: DirectorPack) => void;
}

export const DirectorPackCard: React.FC<DirectorPackCardProps> = ({
  pack,
  exportingId,
  deletingId,
  onSendToDirector,
  onExportZip,
  onDeletePack,
}) => {
  const [expanded, setExpanded] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const isBuiltin = isBuiltinDirectorPack(pack);
  const segList = Array.isArray(pack.segments) ? pack.segments : [];
  const totalSec = segList.reduce((acc, s) => acc + (Number(s.duration_sec) || 0), 0);

  return (
    <article className="studio-card flex flex-col justify-between rounded-2xl p-4 transition-colors hover:border-[var(--border-strong)]">
      <div>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="inline-flex items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
            <Clapperboard className="h-3 w-3" />
            {pack.workflow_id || 'DIRECTOR_TESTED8'}
          </span>
          <span className="font-mono text-[11px] text-[var(--text-muted)]">
            {segList.length} 段 · {totalSec}s
          </span>
        </div>

        <h3 className="mt-2.5 text-sm font-semibold text-[var(--text-primary)]">{pack.name}</h3>
        {pack.description && (
          <p className="mt-1 line-clamp-2 text-xs leading-relaxed text-[var(--text-secondary)]">
            {pack.description}
          </p>
        )}

        <div className="mt-3">
          <button
            type="button"
            onClick={() => setExpanded((prev) => !prev)}
            className="inline-flex items-center gap-1 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--accent)]"
          >
            <Layers className="h-3.5 w-3.5" />
            <span>{expanded ? '收起分段摘要' : `预览分段摘要 (${segList.length})`}</span>
            {expanded ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
          </button>

          {expanded && (
            <div className="mt-2 space-y-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-2.5">
              {segList.length === 0 ? (
                <p className="text-[11px] text-[var(--text-muted)]">暂无分镜片段配置。</p>
              ) : (
                segList.map((seg, idx) => (
                  <div
                    key={idx}
                    className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px]"
                  >
                    <div className="flex items-center justify-between font-mono text-[10px] text-[var(--text-muted)]">
                      <span>
                        #{seg.index ?? idx + 1} {seg.camera ? `· ${seg.camera}` : ''}
                      </span>
                      <span className="text-[var(--accent)]">{seg.duration_sec}s</span>
                    </div>
                    <p className="mt-0.5 line-clamp-2 text-[var(--text-secondary)]">{seg.prompt}</p>
                  </div>
                ))
              )}
            </div>
          )}
        </div>
      </div>

      <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-[var(--border-subtle)] pt-3">
        <button
          type="button"
          onClick={() => onSendToDirector(pack)}
          className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)]"
        >
          <Send className="h-3.5 w-3.5" />
          <span>一键送入全功能导演台</span>
        </button>
        <button
          type="button"
          disabled={exportingId === pack.id}
          onClick={() => onExportZip(pack)}
          className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-60"
        >
          <Download className="h-3.5 w-3.5" />
          <span>{exportingId === pack.id ? '导出中...' : '导出 ZIP'}</span>
        </button>
        {!isBuiltin && (
          confirmDelete ? (
            <div className="inline-flex items-center gap-1">
              <button
                type="button"
                disabled={deletingId === pack.id}
                onClick={() => {
                  setConfirmDelete(false);
                  onDeletePack(pack);
                }}
                className="rounded-lg bg-[var(--status-err)] px-2.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-50"
              >
                {deletingId === pack.id ? '删除中' : '确认删除'}
              </button>
              <button
                type="button"
                onClick={() => setConfirmDelete(false)}
                className="rounded-lg border border-[var(--border-subtle)] px-2 py-1.5 text-xs text-[var(--text-secondary)]"
              >
                取消
              </button>
            </div>
          ) : (
            <button
              type="button"
              onClick={() => setConfirmDelete(true)}
              className="inline-flex items-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--text-muted)] hover:text-[var(--status-err)]"
              aria-label={`删除导演包 ${pack.name}`}
            >
              <Trash2 className="h-3.5 w-3.5" />
            </button>
          )
        )}
      </div>
    </article>
  );
};
