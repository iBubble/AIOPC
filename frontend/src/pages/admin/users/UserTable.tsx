import React from 'react';
import {
  AdminPagination,
  formatBytes,
  formatDateTime,
  getTierLabel,
  getUserStatusMeta,
  type AdminUserItem,
} from '../api/coreApi';
import { UserRowActions } from './UserRowActions';

interface UserTableProps {
  items: AdminUserItem[];
  total: number;
  page: number;
  pageSize: number;
  loading: boolean;
  canManage: boolean;
  onPageChange: (page: number) => void;
  onPageSizeChange?: (size: number) => void;
  onEdit: (user: AdminUserItem) => void;
  onResetPassword: (user: AdminUserItem) => void;
  onToggleStatus: (user: AdminUserItem) => Promise<void>;
  onKick: (user: AdminUserItem) => Promise<void>;
}

/** 平台用户目录分页表格 */
export const UserTable: React.FC<UserTableProps> = ({
  items,
  total,
  page,
  pageSize,
  loading,
  canManage,
  onPageChange,
  onPageSizeChange,
  onEdit,
  onResetPassword,
  onToggleStatus,
  onKick,
}) => {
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
        <table className="w-full min-w-[980px] text-left text-xs">
          <thead className="border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px] font-semibold text-[var(--text-muted)]">
            <tr>
              <th className="px-4 py-3">用户名 / 昵称</th>
              <th className="px-4 py-3">手机号</th>
              <th className="px-4 py-3">绑定角色</th>
              <th className="px-4 py-3">等级与积分</th>
              <th className="px-4 py-3">空间存储进度</th>
              <th className="px-4 py-3">状态</th>
              <th className="px-4 py-3">最后登录时间</th>
              <th className="px-4 py-3 text-right">管理操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-subtle)]">
            {items.length === 0 ? (
              <tr>
                <td colSpan={8} className="px-4 py-12 text-center text-[var(--text-muted)]">
                  {loading ? '正在加载用户列表...' : '暂无符合筛选条件的用户账号'}
                </td>
              </tr>
            ) : (
              items.map((u) => {
                const statusMeta = getUserStatusMeta(u.status);
                const points = u.points_balance ?? u.credits ?? 0;
                const used = Number(u.storage_used_bytes ?? 0);
                const quota = Number(u.storage_quota_bytes ?? 100 * 1024 * 1024 * 1024);
                const pct = quota > 0 ? Math.min(100, Math.round((used / quota) * 100)) : 0;
                const barColor =
                  pct >= 90 ? 'bg-[var(--status-err)]' : pct >= 70 ? 'bg-[var(--status-warn)]' : 'bg-[var(--accent)]';
                const roleList = u.roles && u.roles.length > 0 ? u.roles : [{ id: u.role, code: u.role, name: u.role }];

                return (
                  <tr key={u.id} className="hover:bg-[var(--bg-hover)] transition-colors">
                    <td className="px-4 py-3">
                      <div className="font-semibold text-[var(--text-primary)]">{u.username}</div>
                      <div className="text-[11px] text-[var(--text-secondary)]">
                        {u.nickname || '未设置昵称'}
                        {u.email ? ` · ${u.email}` : ''}
                      </div>
                    </td>
                    <td className="px-4 py-3 whitespace-nowrap font-mono text-[11px]">
                      {u.phone ? (
                        <span className="text-[var(--text-primary)]">{u.phone}</span>
                      ) : (
                        <span className="text-[var(--text-muted)]">未绑定</span>
                      )}
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex flex-wrap gap-1">
                        {roleList.map((r) => (
                          <span
                            key={r.id || r.code}
                            className={`rounded-md border px-2 py-0.5 text-[11px] font-medium ${
                              r.code === 'super_admin' || r.code === 'admin'
                                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                            }`}
                          >
                            {r.name || r.code}
                          </span>
                        ))}
                      </div>
                    </td>
                    <td className="px-4 py-3">
                      <div className="font-medium text-[var(--text-primary)]">{getTierLabel(u.tier || u.plan_name)}</div>
                      <div className="font-mono text-[11px] text-[var(--accent)]">{points.toLocaleString()} pts</div>
                    </td>
                    <td className="px-4 py-3 min-w-[170px]">
                      <div className="flex items-center justify-between text-[11px] text-[var(--text-secondary)]">
                        <span className="font-mono">{formatBytes(used)}</span>
                        <span className="font-mono text-[var(--text-muted)]">/ {formatBytes(quota)} ({pct}%)</span>
                      </div>
                      <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-[var(--bg-input)]">
                        <div className={`h-full rounded-full ${barColor}`} style={{ width: `${Math.max(used > 0 ? 4 : 0, pct)}%` }} />
                      </div>
                    </td>
                    <td className="px-4 py-3 whitespace-nowrap">
                      <span className={`inline-flex rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${statusMeta.className}`}>
                        {statusMeta.label}
                      </span>
                    </td>
                    <td className="px-4 py-3 whitespace-nowrap font-mono text-[11px] text-[var(--text-secondary)]">
                      {formatDateTime(u.last_login_at)}
                    </td>
                    <td className="px-4 py-3 text-right whitespace-nowrap">
                      <UserRowActions
                        user={u}
                        canManage={canManage}
                        onEdit={onEdit}
                        onResetPassword={onResetPassword}
                        onToggleStatus={onToggleStatus}
                        onKick={onKick}
                      />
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
