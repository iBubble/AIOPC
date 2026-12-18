import React from 'react';
import { Palette } from 'lucide-react';
import type { AdminBrandingSettings } from '@/types/admin';

interface BrandingSettingsCardProps {
  branding: AdminBrandingSettings;
  canManage: boolean;
  onChange: (next: AdminBrandingSettings) => void;
}

/** 平台品牌白标与全局版权配置卡片 */
export const BrandingSettingsCard: React.FC<BrandingSettingsCardProps> = ({
  branding,
  canManage,
  onChange,
}) => {
  return (
    <section className="studio-card rounded-2xl p-5 space-y-4">
      <div className="flex items-center justify-between border-b border-[var(--border-subtle)] pb-3">
        <div className="flex items-center gap-2">
          <Palette className="h-4 w-4 text-[var(--accent)]" />
          <div>
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">平台品牌与白标配置</h2>
            <p className="text-[11px] text-[var(--text-muted)]">保存后立即同步前台与后台导航抬头及页脚版权信息</p>
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 text-xs">
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">平台品牌名称</span>
          <input
            disabled={!canManage}
            value={branding.brand_name}
            onChange={(e) => onChange({ ...branding, brand_name: e.target.value })}
            placeholder="例如：OPC工作站"
            className="studio-input w-full rounded-xl px-3 py-2 disabled:opacity-60"
          />
        </label>
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">平台副标题</span>
          <input
            disabled={!canManage}
            value={branding.brand_subtitle}
            onChange={(e) => onChange({ ...branding, brand_subtitle: e.target.value })}
            placeholder="例如：新媒体 Agent 智能工作台"
            className="studio-input w-full rounded-xl px-3 py-2 disabled:opacity-60"
          />
        </label>
        <label className="block space-y-1 sm:col-span-2">
          <span className="font-medium text-[var(--text-secondary)]">全局底部版权与声明文案</span>
          <input
            disabled={!canManage}
            value={branding.copyright_text}
            onChange={(e) => onChange({ ...branding, copyright_text: e.target.value })}
            placeholder="例如：© 2026 OPC工作站 · 全模态 AI 创作平台"
            className="studio-input w-full rounded-xl px-3 py-2 disabled:opacity-60"
          />
        </label>
      </div>

      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-3 text-xs">
        <div className="text-[10px] font-mono uppercase tracking-wider text-[var(--text-muted)]">实时抬头预览</div>
        <div className="mt-1 flex flex-wrap items-baseline gap-2">
          <span className="text-sm font-semibold text-[var(--text-primary)]">{branding.brand_name || 'OPC工作站'}</span>
          <span className="text-[11px] text-[var(--text-secondary)]">{branding.brand_subtitle}</span>
        </div>
        <div className="mt-1 text-[11px] text-[var(--text-muted)]">{branding.copyright_text}</div>
      </div>
    </section>
  );
};
