// 管理后台通用格式化工具与状态字典（Obsidian & Alabaster Studio 语义色值）

/** 字节数格式化为人类可读容量 */
export function formatBytes(bytes?: number | null): string {
  const val = Number(bytes ?? 0);
  if (!Number.isFinite(val) || val <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let idx = 0;
  let num = val;
  while (num >= 1024 && idx < units.length - 1) {
    num /= 1024;
    idx += 1;
  }
  return `${num >= 100 || idx === 0 ? num.toFixed(0) : num.toFixed(2)} ${units[idx]}`;
}

/** ISO 时间字符串格式化为本地年月日时分秒 */
export function formatDateTime(iso?: string | null): string {
  if (!iso) return '--';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

/** 日期格式化为短标签（MM-DD） */
export function formatShortDate(dateStr?: string | null): string {
  if (!dateStr) return '--';
  return dateStr.length >= 10 ? dateStr.slice(5, 10) : dateStr;
}

export const TIER_LABEL_MAP: Record<string, string> = {
  free: '免费版 Free',
  pro: '专业版 Pro',
  studio: '工作室 Studio',
  enterprise: '企业版 Enterprise',
};

export function getTierLabel(tier?: string | null): string {
  const key = (tier || 'free').toLowerCase();
  return TIER_LABEL_MAP[key] ?? (tier || 'Free');
}

export interface StatusBadgeMeta {
  label: string;
  className: string;
}

export function getUserStatusMeta(status?: string | null): StatusBadgeMeta {
  const s = (status || 'active').toLowerCase();
  if (s === 'active') {
    return {
      label: '正常启用',
      className: 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]',
    };
  }
  if (s === 'suspended') {
    return {
      label: '已冻结',
      className: 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]',
    };
  }
  return {
    label: '已停用',
    className: 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]',
  };
}

export function getCardStatusMeta(status?: string | null): StatusBadgeMeta {
  const s = (status || '').toLowerCase();
  if (s === 'unused') {
    return {
      label: '未使用',
      className: 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]',
    };
  }
  if (s === 'redeemed') {
    return {
      label: '已核销',
      className: 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]',
    };
  }
  if (s === 'revoked' || s === 'disabled') {
    return {
      label: '已作废',
      className: 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]',
    };
  }
  return {
    label: status || '未知',
    className: 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-muted)]',
  };
}

export const LEDGER_TYPE_OPTIONS = [
  { value: '', label: '全部变动类型' },
  { value: 'admin_adjust', label: '管理员调账' },
  { value: 'redeem_code', label: '卡密核销' },
  { value: 'task_charge', label: '任务扣费' },
  { value: 'sync_charge', label: '功能扣费' },
  { value: 'task_refund', label: '失败全退' },
  { value: 'task_partial_refund', label: '部分退还' },
  { value: 'register_bonus', label: '注册赠送' },
];

export function getLedgerTypeMeta(changeType?: string | null): StatusBadgeMeta {
  switch (changeType) {
    case 'admin_adjust':
      return {
        label: '管理员调账',
        className: 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]',
      };
    case 'redeem_code':
      return {
        label: '卡密核销',
        className: 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]',
      };
    case 'task_charge':
      return {
        label: '任务预扣',
        className: 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]',
      };
    case 'sync_charge':
      return {
        label: '功能扣费',
        className: 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]',
      };
    case 'task_refund':
      return {
        label: '失败退还',
        className: 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]',
      };
    case 'task_partial_refund':
      return {
        label: '部分退还',
        className: 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]',
      };
    case 'register_bonus':
      return {
        label: '注册赠送',
        className: 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]',
      };
    default:
      return {
        label: changeType || '其他',
        className: 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]',
      };
  }
}
