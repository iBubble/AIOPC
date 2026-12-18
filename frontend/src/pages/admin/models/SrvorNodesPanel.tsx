import React from 'react';
import { RefreshCw, Server } from 'lucide-react';
import type { SrvorNodeItem } from '@/types/adminSettings';

interface SrvorNodesPanelProps {
  nodes: SrvorNodeItem[];
  loading: boolean;
  onRefresh: () => void;
}

/** 本机 SRVOR 全模态算力节点只读状态总览面板 */
export const SrvorNodesPanel: React.FC<SrvorNodesPanelProps> = ({ nodes, loading, onRefresh }) => {
  const onlineCount = nodes.filter((n) => n.online).length;

  return (
    <section className="studio-card rounded-2xl p-5">
      <div className="mb-3.5 flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] pb-3">
        <div className="flex items-center gap-2">
          <Server className="h-4 w-4 text-[var(--status-ok)]" />
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">本机 SRVOR 全模态算力节点状态（只读）</h2>
          <span className="rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 font-mono text-[11px] font-medium text-[var(--status-ok)]">
            {onlineCount}/{nodes.length} 在线
          </span>
        </div>
        <button
          type="button"
          disabled={loading}
          onClick={onRefresh}
          className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-50"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          <span>探活刷新</span>
        </button>
      </div>

      {nodes.length === 0 ? (
        <div className="rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-6 text-center text-xs text-[var(--text-muted)]">
          暂无节点状态上报，点击右上角「探活刷新」获取本机 SRVOR 端口健康度。
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {nodes.map((node) => (
            <div
              key={node.id || `${node.name}-${node.port}`}
              className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span
                      className={`h-2 w-2 shrink-0 rounded-full ${
                        node.online ? 'bg-[var(--status-ok)]' : 'bg-[var(--status-err)]'
                      }`}
                    />
                    <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{node.name}</span>
                  </div>
                  <div className="mt-1 font-mono text-[11px] text-[var(--text-muted)]">
                    :{node.port} · {node.role}
                  </div>
                </div>
                <span
                  className={`shrink-0 rounded-full px-2 py-0.5 font-mono text-[10px] font-medium ${
                    node.online
                      ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                      : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'
                  }`}
                >
                  {node.online ? `${node.latency_ms ?? '--'} ms` : '离线'}
                </span>
              </div>
              {(node.model_name || node.note) && (
                <div className="mt-2 truncate border-t border-[var(--border-subtle)] pt-1.5 font-mono text-[10px] text-[var(--text-secondary)]">
                  {node.model_name || node.note}
                </div>
              )}
            </div>
          ))}
        </div>
      )}
    </section>
  );
};
