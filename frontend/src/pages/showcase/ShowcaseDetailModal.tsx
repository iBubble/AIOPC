import React, { useEffect, useState } from 'react';
import { Check, Copy, Download, FileCode2, FileText, Package, X } from 'lucide-react';
import { getAuthToken } from '@/lib/api';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { downloadBlobWithAuth, formatBytes } from '@/pages/asset-lib/downloadUtils';
import { appendTokenIfShowcase, type ShowcaseMediaFile } from './types';

interface ShowcaseDetailModalProps {
  file: ShowcaseMediaFile | null;
  title?: string;
  onClose: () => void;
}

export const ShowcaseDetailModal: React.FC<ShowcaseDetailModalProps> = ({ file, title, onClose }) => {
  const [textContent, setTextContent] = useState<string>('');
  const [loadingText, setLoadingText] = useState(false);
  const [textError, setTextError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  useEscapeKey(Boolean(file), onClose);

  useEffect(() => {
    if (!file || (file.kind !== 'json' && file.kind !== 'text')) {
      setTextContent('');
      setTextError(null);
      return;
    }
    let aborted = false;
    setLoadingText(true);
    setTextError(null);

    const token = getAuthToken();
    const headers = new Headers();
    if (token) headers.set('Authorization', `Bearer ${token}`);

    fetch(file.url, { headers })
      .then(async (resp) => {
        if (!resp.ok) throw new Error(`加载内容失败（HTTP ${resp.status}）`);
        return resp.text();
      })
      .then((raw) => {
        if (aborted) return;
        let formatted = raw;
        if (file.kind === 'json') {
          try {
            formatted = JSON.stringify(JSON.parse(raw), null, 2);
          } catch {
            // 保留原始文本
          }
        }
        if (formatted.length > 60000) {
          formatted = `${formatted.slice(0, 60000)}\n\n...（文件较大，以上仅展示前 60,000 字符，请点击右上角下载完整原文件）`;
        }
        setTextContent(formatted);
      })
      .catch((err) => {
        if (!aborted) setTextError(err instanceof Error ? err.message : '读取文件失败');
      })
      .finally(() => {
        if (!aborted) setLoadingText(false);
      });

    return () => {
      aborted = true;
    };
  }, [file]);

  if (!file) return null;

  const handleCopy = async () => {
    if (!textContent) return;
    try {
      await navigator.clipboard.writeText(textContent);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      // 忽略剪贴板权限异常
    }
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="成品文件详细预览"
      className="fixed inset-0 z-[65] flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="flex max-h-[88vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]"
      >
        <div className="flex items-center justify-between gap-3 border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div className="min-w-0">
            <div className="truncate text-sm font-semibold text-[var(--text-primary)]">{title || file.filename}</div>
            <div className="truncate font-mono text-[11px] text-[var(--text-muted)]">
              {file.rel_path} · {formatBytes(file.size_bytes)}
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            {(file.kind === 'json' || file.kind === 'text') && textContent && (
              <button
                type="button"
                onClick={() => void handleCopy()}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs text-[var(--text-primary)] hover:border-[var(--border-strong)]"
              >
                {copied ? <Check className="h-3.5 w-3.5 text-[var(--status-ok)]" /> : <Copy className="h-3.5 w-3.5" />}
                <span>{copied ? '已复制' : '复制内容'}</span>
              </button>
            )}
            <button
              type="button"
              onClick={() => void downloadBlobWithAuth(file.download_url, file.filename)}
              className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:opacity-90"
            >
              <Download className="h-3.5 w-3.5" />
              <span>下载原文件</span>
            </button>
            <button
              type="button"
              onClick={onClose}
              aria-label="关闭预览弹窗"
              className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-subtle)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        </div>

        <div className="flex-1 overflow-y-auto p-5">
          {file.kind === 'video' && (
            <video controls autoPlay playsInline className="mx-auto max-h-[68vh] w-full rounded-xl bg-[var(--bg-canvas)]" src={appendTokenIfShowcase(file.url)} />
          )}
          {file.kind === 'audio' && (
            <div className="flex flex-col items-center gap-4 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-8">
              <div className="text-sm font-medium text-[var(--text-primary)]">{file.filename}</div>
              <audio controls autoPlay className="w-full max-w-xl" src={appendTokenIfShowcase(file.url)} />
            </div>
          )}
          {(file.kind === 'json' || file.kind === 'text') && (
            loadingText ? (
              <div className="py-12 text-center text-xs text-[var(--text-muted)]">正在加载报告文本...</div>
            ) : textError ? (
              <div className="rounded-xl bg-[var(--status-err-soft)] p-4 text-xs text-[var(--status-err)]">{textError}</div>
            ) : (
              <pre className="overflow-x-auto rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] p-4 font-mono text-xs leading-relaxed text-[var(--text-primary)]">
                {textContent}
              </pre>
            )
          )}
          {(file.kind === 'archive' || file.kind === 'other') && (
            <div className="flex flex-col items-center gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] py-10 text-center">
              {file.kind === 'archive' ? <Package className="h-10 w-10 text-[var(--accent)]" /> : file.filename.endsWith('.json') ? <FileCode2 className="h-10 w-10 text-[var(--accent)]" /> : <FileText className="h-10 w-10 text-[var(--accent)]" />}
              <div className="text-sm font-medium text-[var(--text-primary)]">{file.filename}</div>
              <div className="text-xs text-[var(--text-muted)]">压缩包或二进制工程文件（{formatBytes(file.size_bytes)}），请下载后导入剪映等软件验收。</div>
              <button
                type="button"
                onClick={() => void downloadBlobWithAuth(file.download_url, file.filename)}
                className="mt-2 inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:opacity-90"
              >
                <Download className="h-3.5 w-3.5" />
                <span>立即下载</span>
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
