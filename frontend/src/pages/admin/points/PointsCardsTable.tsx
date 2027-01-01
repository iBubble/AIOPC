import React, { useState } from 'react';
import { Check, Copy } from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import {
  AdminPagination,
  formatDateTime,
  getCardStatusMeta,
  getTierLabel,
  type ActivationCardItem,
} from '../api/coreApi';

interface PointsCardsTableProps {
  items: ActivationCardItem[];
  total: number;
  page: number;
  pageSize: number;
  loading: boolean;
  canManageCards: boolean;
  onPageChange: (page: number) => void;
  onPageSizeChange?: (size: number) => void;
  onCopyError: (msg: string) => void;
  onRevoke: (card: ActivationCardItem) => Promise<void>;
}

/** 会员卡密批次分页列表 */
export const PointsCardsTable: React.FC<PointsCardsTableProps> = ({
  items,
  total,
  page,
  pageSize,
  loading,
  canManageCards,
  onPageChange,
  onPageSizeChange,
  onCopyError,
  onRevoke,
}) => {
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const copyCode = async (card: ActivationCardItem) => {
    if (await copyTextToClipboard(card.code)) {
      setCopiedId(card.id);
      window.setTimeout(() => setCopiedId((cur) => (cur === card.id ? null : cur)), 1800);
    } else {
      onCopyError('浏览器拒绝访问剪贴板，请手动复制卡密');
    }
  };

  return (
    <div className="studio-card rounded-2xl overflow-hidden">
      <AdminPagination
        position="top"
        page={page}
        pageSize={pageSize}
        total={total}
        loading={loading}
        onPageChange={onPageChange}
        onPageSizeChange={onPageSizeChange}
      />
      <div className="overflow-x-auto">
        <table className="w-full min-w-[880px] text-left text-xs">
          <thead className="border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px] font-semibold text-[var(--text-muted)]">
            <tr>
              <th className="px-4 py-3">激活卡密</th>
              <th className="px-4 py-3">会员等级</th>
              <th className="px-4 py-3">积分面值 / 天数</th>
              <th className="px-4 py-3">状态</th>
              <th className="px-4 py-3">核销用户与时间</th>
              <th className="px-4 py-3">创建时间</th>
              <th className="px-4 py-3 text-right">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-subtle)]">
            {items.length === 0 ? (
              <tr>
                <td colSpan={7} className="px-4 py-10 text-center text-[var(--text-muted)]">
                  {loading ? '正在加载卡密列表...' : '暂无卡密记录'}
                </td>
              </tr>
            ) : (
              items.map((card) => {
                const meta = getCardStatusMeta(card.status);
                const isUnused = card.status === 'unused';
                return (
                  <tr key={card.id} className="hover:bg-[var(--bg-hover)] transition-colors">
                    <td className="px-4 py-2.5">
                      <div className="inline-flex items-center gap-1.5">
                        <span className="font-mono font-semibold text-[var(--text-primary)]">{card.code}</span>
                        <button type="button" onClick={() => void copyCode(card)} title="一键复制卡密" className="rounded-md p-1 text-[var(--text-muted)] hover:bg-[var(--bg-elevated)] hover:text-[var(--accent)]">
                          {copiedId === card.id ? <Check className="h-3.5 w-3.5 text-[var(--status-ok)]" /> : <Copy className="h-3.5 w-3.5" />}
                        </button>
                      </div>
                    </td>
                    <td className="px-4 py-2.5 text-[var(--text-secondary)]">{getTierLabel(card.tier)}</td>
                    <td className="px-4 py-2.5 font-mono">
                      <span className="font-semibold text-[var(--accent)]">{(card.points_value ?? 0).toLocaleString()} pts</span>
                      <span className="ml-2 text-[var(--text-muted)]">/ {card.duration_days ?? 30} 天</span>
                    </td>
                    <td className="px-4 py-2.5">
                      <span className={`inline-flex rounded-full border px-2 py-0.5 text-[11px] font-medium ${meta.className}`}>{meta.label}</span>
                    </td>
                    <td className="px-4 py-2.5 text-[var(--text-secondary)]">
                      {card.redeemed_by_username || card.redeemed_by ? `${card.redeemed_by_username || card.redeemed_by} · ${formatDateTime(card.redeemed_at)}` : '--'}
                    </td>
                    <td className="px-4 py-2.5 font-mono text-[11px] text-[var(--text-muted)]">{formatDateTime(card.created_at)}</td>
                    <td className="px-4 py-2.5 text-right">
                      {canManageCards && isUnused ? (
                        <InlineDeleteConfirm label="作废" confirmLabel="确认作废" title="作废此未使用卡密" onConfirm={() => onRevoke(card)} />
                      ) : (
                        <span className="text-[11px] text-[var(--text-muted)]">--</span>
                      )}
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
      <AdminPagination
        page={page}
        pageSize={pageSize}
        total={total}
        loading={loading}
        onPageChange={onPageChange}
        onPageSizeChange={onPageSizeChange}
      />
    </div>
  );
};
