import React, { useState } from 'react';
import { Check, Copy, Link2 } from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';

interface ChannelCallbackBarProps {
  callbackUrl: string;
  onCopyFailed: () => void;
}

/** 渠道接入顶部公网 HTTPS 回调地址展示与一键复制条 */
export const ChannelCallbackBar: React.FC<ChannelCallbackBarProps> = ({ callbackUrl, onCopyFailed }) => {
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    if (await copyTextToClipboard(callbackUrl)) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } else {
      onCopyFailed();
    }
  };

  return (
    <div className="studio-card rounded-2xl border-[var(--accent-border)] p-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="space-y-1">
          <div className="flex items-center gap-2 text-xs font-semibold text-[var(--accent)]">
            <Link2 className="h-4 w-4" />
            <span>企业微信客服公网 HTTPS 回调地址（免用户 JWT，回调 Token + AES 验签）</span>
          </div>
          <p className="break-all font-mono text-sm font-semibold text-[var(--text-primary)]">{callbackUrl}</p>
        </div>
        <button
          type="button"
          onClick={() => void handleCopy()}
          className="inline-flex shrink-0 items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
        >
          {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
          <span>{copied ? '已复制回调地址' : '一键复制地址'}</span>
        </button>
      </div>
    </div>
  );
};
