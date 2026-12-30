import React from 'react';
import { Gauge, ShieldCheck, UserPlus } from 'lucide-react';
import type { AdminRateLimitsConfig, AdminRegistrationPolicy, AdminSecurityPolicy } from '@/types/admin';

interface PolicySecurityCardProps {
  registration: AdminRegistrationPolicy;
  security: AdminSecurityPolicy;
  rateLimits: AdminRateLimitsConfig;
  canManage: boolean;
  onChangeRegistration: (next: AdminRegistrationPolicy) => void;
  onChangeSecurity: (next: AdminSecurityPolicy) => void;
  onChangeRateLimits: (next: AdminRateLimitsConfig) => void;
}

/** 注册策略、密码会话安全与接口限流配置卡片 */
export const PolicySecurityCard: React.FC<PolicySecurityCardProps> = ({
  registration,
  security,
  rateLimits,
  canManage,
  onChangeRegistration,
  onChangeSecurity,
  onChangeRateLimits,
}) => {
  return (
    <section className="studio-card rounded-2xl p-5 space-y-5 text-xs">
      <div className="flex items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        <ShieldCheck className="h-4 w-4 text-[var(--accent)]" />
        <div>
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">注册、安全与并发限流策略</h2>
          <p className="text-[11px] text-[var(--text-muted)]">控制新用户自主注册、默认赠送配额、改密踢出策略与单用户并发上限</p>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4 space-y-3">
          <div className="flex items-center gap-1.5 font-semibold text-[var(--text-primary)]">
            <UserPlus className="h-3.5 w-3.5 text-[var(--accent)]" />
            <span>开放注册与初始配额</span>
          </div>
          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-2.5">
            <div>
              <div className="font-medium text-[var(--text-primary)]">允许开放自主注册</div>
              <div className="text-[11px] text-[var(--text-muted)]">关闭后登录页与认证弹窗将禁止自助注册</div>
            </div>
            <input type="checkbox" disabled={!canManage} checked={registration.allow_registration} onChange={(e) => onChangeRegistration({ ...registration, allow_registration: e.target.checked })} className="h-4 w-4 accent-[var(--accent)]" />
          </label>
          <div className="grid grid-cols-2 gap-3">
            <label className="block space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">新用户默认赠送积分</span>
              <input type="number" min={0} disabled={!canManage} value={registration.default_register_points} onChange={(e) => onChangeRegistration({ ...registration, default_register_points: Number(e.target.value) })} className="studio-input w-full rounded-xl px-3 py-2 font-mono disabled:opacity-60" />
            </label>
            <label className="block space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">默认存储配额 (GB)</span>
              <input type="number" min={1} max={102400} disabled={!canManage} value={registration.default_storage_quota_gb} onChange={(e) => onChangeRegistration({ ...registration, default_storage_quota_gb: Number(e.target.value) })} className="studio-input w-full rounded-xl px-3 py-2 font-mono disabled:opacity-60" />
            </label>
          </div>
        </div>

        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4 space-y-3">
          <div className="flex items-center gap-1.5 font-semibold text-[var(--text-primary)]">
            <Gauge className="h-3.5 w-3.5 text-[var(--accent)]" />
            <span>账号安全与接口限流</span>
          </div>
          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-2.5">
            <div>
              <div className="font-medium text-[var(--text-primary)]">修改密码强制踢出全端会话</div>
              <div className="text-[11px] text-[var(--text-muted)]">改密后自动递增会话版本号并吊销旧端凭证</div>
            </div>
            <input type="checkbox" disabled={!canManage} checked={security.kick_on_password_change !== false} onChange={(e) => onChangeSecurity({ ...security, kick_on_password_change: e.target.checked })} className="h-4 w-4 accent-[var(--accent)]" />
          </label>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <label className="block space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">API 限流 (RPM)</span>
              <input type="number" min={10} max={10000} disabled={!canManage} value={rateLimits.api_rpm ?? 120} onChange={(e) => onChangeRateLimits({ ...rateLimits, api_rpm: Number(e.target.value) })} className="studio-input w-full rounded-xl px-2.5 py-2 font-mono disabled:opacity-60" />
            </label>
            <label className="block space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">单次上传 (MB)</span>
              <input type="number" min={10} max={20480} disabled={!canManage} value={rateLimits.upload_max_mb ?? 2048} onChange={(e) => onChangeRateLimits({ ...rateLimits, upload_max_mb: Number(e.target.value) })} className="studio-input w-full rounded-xl px-2.5 py-2 font-mono disabled:opacity-60" />
            </label>
            <label className="block space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">单人并发上限</span>
              <input type="number" min={1} max={100} disabled={!canManage} value={rateLimits.max_concurrent_tasks_per_user ?? 5} onChange={(e) => onChangeRateLimits({ ...rateLimits, max_concurrent_tasks_per_user: Number(e.target.value) })} className="studio-input w-full rounded-xl px-2.5 py-2 font-mono disabled:opacity-60" />
            </label>
            <label className="block space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">会话附件上限</span>
              <input type="number" min={1} max={32} disabled={!canManage} value={rateLimits.chat_max_attachments ?? 8} onChange={(e) => onChangeRateLimits({ ...rateLimits, chat_max_attachments: Number(e.target.value) })} className="studio-input w-full rounded-xl px-2.5 py-2 font-mono disabled:opacity-60" />
            </label>
          </div>
        </div>
      </div>
    </section>
  );
};
