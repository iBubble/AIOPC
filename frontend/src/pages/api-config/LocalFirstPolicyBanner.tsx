import React from 'react';
import { ArrowLeftRight, Lock, Server, ShieldCheck } from 'lucide-react';

interface LocalFirstPolicyBannerProps {
  externalActiveCount: number;
  totalCards: number;
  allowUserOverride: boolean;
  isAdmin: boolean;
}

/**
 * Local-First 免外部密钥状态与可选外部覆盖切换规则说明栏
 */
export const LocalFirstPolicyBanner: React.FC<LocalFirstPolicyBannerProps> = ({
  externalActiveCount,
  totalCards,
  allowUserOverride,
  isAdmin,
}) => {
  const canEdit = allowUserOverride || isAdmin;

  return (
    <section className="studio-card rounded-2xl border-[var(--accent-border)] bg-[var(--bg-surface)] p-4 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <span className="inline-flex items-center gap-1.5 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-1 text-xs font-semibold text-[var(--status-ok)]">
            <Server className="h-3.5 w-3.5" />
            <span>Local-First 免外部密钥就绪</span>
          </span>
          <span className="text-xs font-medium text-[var(--text-primary)]">
            全站 21 模块默认直连本机 6×NPU 算力栈（当前 {totalCards - externalActiveCount}/{totalCards} 通道运行于本机 SRVOR）
          </span>
        </div>

        <span
          className={`inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-[11px] font-medium ${
            canEdit
              ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
              : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
          }`}
        >
          {canEdit ? <ShieldCheck className="h-3.5 w-3.5" /> : <Lock className="h-3.5 w-3.5" />}
          <span>
            {allowUserOverride
              ? '策略：允许可选外部覆盖'
              : isAdmin
                ? '策略：普通成员覆盖已锁定（管理员可编辑）'
                : '策略：管理员已锁定纯本地模式（只读）'}
          </span>
        </span>
      </div>

      <div className="grid grid-cols-1 gap-2.5 text-[11px] md:grid-cols-3">
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
          <div className="mb-1 flex items-center gap-1.5 font-semibold text-[var(--text-primary)]">
            <Server className="h-3.5 w-3.5 text-[var(--status-ok)]" />
            <span>1. 默认零密钥直连本机</span>
          </div>
          <p className="leading-relaxed text-[var(--text-secondary)]">
            留空 Base URL / API Key 或关闭单卡外部开关时，自动走本机 Qwen3.8、Z-Image、Qwen-Edit、MiniMax-H3 与 VoiceClone。
          </p>
        </div>

        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
          <div className="mb-1 flex items-center gap-1.5 font-semibold text-[var(--text-primary)]">
            <ArrowLeftRight className="h-3.5 w-3.5 text-[var(--accent)]" />
            <span>2. 可选外部覆盖切换规则</span>
          </div>
          <p className="leading-relaxed text-[var(--text-secondary)]">
            仅当某张卡片同时开启右上角开关且保存有效 Base URL / 密钥时，对应通道才会覆盖本机路由（密钥 AES-256-GCM 密文托管）。
          </p>
        </div>

        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
          <div className="mb-1 flex items-center gap-1.5 font-semibold text-[var(--text-primary)]">
            <ShieldCheck className="h-3.5 w-3.5 text-[var(--status-ok)]" />
            <span>3. 留空保原值与秒切回退</span>
          </div>
          <p className="leading-relaxed text-[var(--text-secondary)]">
            保存留空密钥不覆盖原密文；点击「清除密钥」或关闭外部开关并保存，立即无感回退本机 SRVOR 算力。
          </p>
        </div>
      </div>
    </section>
  );
};
