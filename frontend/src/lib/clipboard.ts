/**
 * 统一剪贴板写入工具：优先使用异步 Clipboard API，
 * 在非 HTTPS 非安全上下文或浏览器权限受限时静默回退至 document.execCommand('copy')。
 */
function fallbackCopyWithExecCommand(text: string): boolean {
  if (typeof document === 'undefined' || !document.body) return false;
  const textarea = document.createElement('textarea');
  textarea.value = text;
  textarea.setAttribute('readonly', 'true');
  textarea.style.position = 'fixed';
  textarea.style.top = '-9999px';
  textarea.style.left = '-9999px';
  textarea.style.opacity = '0';
  document.body.appendChild(textarea);

  const prevFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  let copied = false;
  try {
    textarea.focus({ preventScroll: true });
    textarea.select();
    textarea.setSelectionRange(0, text.length);
    copied = document.execCommand('copy');
  } catch {
    copied = false;
  } finally {
    document.body.removeChild(textarea);
    if (prevFocus && typeof prevFocus.focus === 'function') {
      try {
        prevFocus.focus({ preventScroll: true });
      } catch {
        // 忽略还原焦点异常
      }
    }
  }
  return copied;
}

/** 异步复制纯文本到系统剪贴板，自动兼容非 HTTPS 环境兜底 */
export async function copyTextToClipboard(text: string): Promise<boolean> {
  const value = String(text ?? '');
  if (!value) return false;
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(value);
      return true;
    } catch {
      // Clipboard API 不可用或被拦截时静默降级到 execCommand
    }
  }
  return fallbackCopyWithExecCommand(value);
}

/** 同步风格复制封装，复制完成后触发回调（兼容既有组件调用） */
export function copyPlainText(text: string, onCopied?: () => void): void {
  const value = String(text ?? '');
  if (!value) return;
  void copyTextToClipboard(value).then((ok) => {
    if (ok) onCopied?.();
  });
}
