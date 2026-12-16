import React from 'react';

interface PageHeaderProps {
  eyebrow: string;
  title: string;
  subtitle?: string;
  accentVariant?: 'default' | 'avatar';
  badge?: React.ReactNode;
  actions?: React.ReactNode;
}

/**
 * 统一页面抬头组件：英文眉标 + 页面标题 + 副标题 + 右侧操作槽位
 */
export const PageHeader: React.FC<PageHeaderProps> = ({
  eyebrow,
  title,
  subtitle,
  accentVariant = 'default',
  badge,
  actions,
}) => {
  const eyebrowColor = accentVariant === 'avatar' ? 'text-[var(--avatar-accent)]' : 'text-[var(--accent)]';

  return (
    <div className="mb-6 flex flex-col gap-3 border-b border-[var(--border-subtle)] pb-5 sm:flex-row sm:items-end sm:justify-between">
      <div className="min-w-0">
        <div className="mb-1.5 flex items-center gap-2">
          <span className={`font-mono text-[11px] font-semibold tracking-[0.12em] uppercase ${eyebrowColor}`}>
            {eyebrow}
          </span>
          {badge}
        </div>
        <h1 className="text-xl font-semibold tracking-tight text-[var(--text-primary)] sm:text-2xl">
          {title}
        </h1>
        {subtitle && (
          <p className="mt-1.5 max-w-3xl text-sm leading-relaxed text-[var(--text-secondary)]">
            {subtitle}
          </p>
        )}
      </div>

      {actions && <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>}
    </div>
  );
};
