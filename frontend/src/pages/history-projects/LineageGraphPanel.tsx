import React from 'react';
import { ArrowRight, GitBranch, Layers } from 'lucide-react';
import { formatDateTime, type AssetLineageEdge, type AssetLineageNode } from './types';

interface LineageGraphPanelProps {
  edges?: AssetLineageEdge[];
  nodes?: AssetLineageNode[];
  refId?: string;
}

const EDGE_TYPE_LABELS: Record<string, string> = {
  drama_decompose: '短剧拆解',
  white_model_extract: '粘土白模提取',
  depth_extract: '时序深度提取',
  motion_replica: '多视图动作复刻',
  replica_output: '视频复刻成片',
  inpaint: '局部遮罩重绘',
  upscale: '视频高清超分',
  keyframe: '首帧精修生成',
};

function resolveNodeLabel(id: string, nodeMap: Map<string, AssetLineageNode>): string {
  const n = nodeMap.get(id);
  if (n?.label) return n.label;
  if (n?.filename) return n.filename;
  return id;
}

/**
 * 17 历史项目：asset_lineage_edges 资产血缘拓扑视图
 */
export const LineageGraphPanel: React.FC<LineageGraphPanelProps> = ({
  edges = [],
  nodes = [],
  refId,
}) => {
  const nodeMap = new Map<string, AssetLineageNode>(nodes.map((n) => [n.id, n]));

  return (
    <section className="space-y-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
          <GitBranch className="h-4 w-4 text-[var(--accent)]" />
          <span>资产血缘链路视图（asset_lineage_edges）</span>
        </div>
        <span className="rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
          {edges.length} 条血缘边{refId ? ` · 关联 ${refId}` : ''}
        </span>
      </div>

      {edges.length === 0 ? (
        <div className="flex items-center gap-2 rounded-lg border border-dashed border-[var(--border-subtle)] bg-[var(--bg-input)] px-3 py-3 text-[11px] text-[var(--text-muted)]">
          <Layers className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <span>
            暂未检测到该归档的跨资产血缘边记录；当通过白模提取、视频复刻、局部重绘或超分生成衍生资产时，系统将自动写入 <code className="font-mono">asset_lineage_edges</code> 并在此渲染溯源图。
          </span>
        </div>
      ) : (
        <div className="space-y-2">
          {edges.map((edge) => {
            const parentNode = nodeMap.get(edge.parent_asset_id);
            const childNode = nodeMap.get(edge.child_asset_id);
            const edgeLabel = EDGE_TYPE_LABELS[edge.edge_type] || edge.edge_type;
            return (
              <div
                key={edge.id}
                className="flex flex-wrap items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 text-xs"
              >
                <div className="min-w-0 flex-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] px-2.5 py-1.5">
                  <div className="truncate font-medium text-[var(--text-primary)]">
                    {resolveNodeLabel(edge.parent_asset_id, nodeMap)}
                  </div>
                  <div className="truncate font-mono text-[10px] text-[var(--text-muted)]">
                    {parentNode?.source_tag || parentNode?.asset_type || '源资产'} · {edge.parent_asset_id}
                  </div>
                </div>

                <div className="flex shrink-0 flex-col items-center gap-0.5 px-1">
                  <span className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2 py-0.5 text-[10px] font-semibold text-[var(--accent)]">
                    <span>{edgeLabel}</span>
                    <ArrowRight className="h-3 w-3" />
                  </span>
                  {edge.task_id && (
                    <span className="font-mono text-[9px] text-[var(--text-muted)]">{edge.task_id}</span>
                  )}
                </div>

                <div className="min-w-0 flex-1 rounded-lg border border-[var(--accent-border)] bg-[var(--bg-input)] px-2.5 py-1.5">
                  <div className="truncate font-medium text-[var(--text-primary)]">
                    {resolveNodeLabel(edge.child_asset_id, nodeMap)}
                  </div>
                  <div className="truncate font-mono text-[10px] text-[var(--text-muted)]">
                    {childNode?.source_tag || childNode?.asset_type || '衍生资产'} · {edge.child_asset_id}
                  </div>
                </div>

                {edge.created_at && (
                  <span className="w-full text-right font-mono text-[10px] text-[var(--text-muted)] sm:w-auto">
                    {formatDateTime(edge.created_at)}
                  </span>
                )}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
};
