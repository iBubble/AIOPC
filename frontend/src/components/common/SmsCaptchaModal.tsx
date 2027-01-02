import React, { useCallback, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Loader2, RefreshCw, ShieldCheck, X } from 'lucide-react';
import type { SmsScene } from '@/contexts/AuthContext';
import { api } from '@/lib/api';

interface SmsCaptchaModalProps {
  open: boolean;
  phone: string;
  scene?: SmsScene;
  variant?: 'page' | 'modal';
  onClose: () => void;
  onConfirm: (captchaId: string, captchaCode: string) => Promise<void>;
}

interface CaptchaData {
  captcha_id: string;
  image_data_url: string;
  expires_in: number;
}

/** 获取短信验证码前的轻量级防人机图形验证弹窗 */
export const SmsCaptchaModal: React.FC<SmsCaptchaModalProps> = ({
  open,
  phone,
  scene = 'register',
  variant = 'page',
  onClose,
  onConfirm,
}) => {
  const [captchaId, setCaptchaId] = useState('');
  const [imageUrl, setImageUrl] = useState('');
  const [code, setCode] = useState('');
  const [loadingImg, setLoadingImg] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const inputRef = useRef<HTMLInputElement | null>(null);

  const loadCaptcha = useCallback(async (preserveError = false) => {
    setLoadingImg(true);
    if (!preserveError) setError('');
    try {
      const data = await api.get<CaptchaData>(`/api/v1/auth/sms/captcha?scene=${encodeURIComponent(scene)}`, { skipAuth: true });
      setCaptchaId(data.captcha_id);
      setImageUrl(data.image_data_url);
      setCode('');
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载安全验证图失败，请点击重试');
    } finally {
      setLoadingImg(false);
      window.setTimeout(() => inputRef.current?.focus(), 20);
    }
  }, [scene]);

  useEffect(() => {
    if (!open) return undefined;
    void loadCaptcha(false);
    const onKeyDown = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape' && !submitting) {
        ev.stopPropagation();
        onClose();
      }
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [open, loadCaptcha, onClose, submitting]);

  if (!open || typeof document === 'undefined') return null;

  const isPage = variant === 'page';
  const maskedPhone = phone.length === 11 ? `${phone.slice(0, 3)}****${phone.slice(7)}` : phone;

  const handleSubmit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    const cleaned = code.trim().toUpperCase();
    if (!captchaId) {
      setError('请先等待图形验证码加载完成');
      return;
    }
    if (cleaned.length < 4) {
      setError('请输入图中 4 位字母或数字');
      return;
    }
    setSubmitting(true);
    setError('');
    try {
      await onConfirm(captchaId, cleaned);
    } catch (err) {
      setError(err instanceof Error ? err.message : '人机验证未通过，请重试');
      await loadCaptcha(true);
    } finally {
      setSubmitting(false);
    }
  };

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-label="人机安全验证"
      className="fixed inset-0 z-[60] flex items-center justify-center bg-slate-950/45 px-4 backdrop-blur-[2px]"
      onMouseDown={(ev) => {
        if (ev.target === ev.currentTarget && !submitting) onClose();
      }}
    >
      <div className={`w-full max-w-sm rounded-2xl border p-5 shadow-2xl ${isPage ? 'border-[#DCE1F4] bg-white text-[#0F172A]' : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-primary)]'}`}>
        <div className="flex items-start justify-between gap-2">
          <div className="flex items-center gap-2">
            <ShieldCheck className={`h-4 w-4 ${isPage ? 'text-[#4F46E5]' : 'text-[var(--accent)]'}`} />
            <h3 className="text-sm font-semibold">人机安全验证</h3>
          </div>
          <button type="button" disabled={submitting} onClick={onClose} aria-label="关闭人机验证弹窗" className="rounded-lg p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-600 disabled:opacity-40">
            <X className="h-4 w-4" />
          </button>
        </div>
        <p className={`mt-1.5 text-xs ${isPage ? 'text-[#64748B]' : 'text-[var(--text-secondary)]'}`}>
          发送短信至 <span className="font-mono font-medium">{maskedPhone}</span> 前，请输入图中字符：
        </p>

        <form onSubmit={(e) => void handleSubmit(e)} autoComplete="off" className="mt-3.5 space-y-3">
          <div className="flex items-center gap-2">
            <button type="button" onClick={() => void loadCaptcha(false)} disabled={loadingImg || submitting} title="点击刷新验证码" className={`relative flex h-14 w-[180px] shrink-0 items-center justify-center overflow-hidden rounded-xl border ${isPage ? 'border-[#DCE1F4] bg-[#EEF2FF]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)]'}`}>
              {imageUrl ? <img src={imageUrl} alt="人机图形验证码" className="h-full w-full select-none object-cover" /> : <Loader2 className="h-4 w-4 animate-spin text-indigo-500" />}
            </button>
            <button type="button" onClick={() => void loadCaptcha(false)} disabled={loadingImg || submitting} className={`inline-flex h-14 flex-1 items-center justify-center gap-1 rounded-xl border text-xs font-medium transition-colors disabled:opacity-50 ${isPage ? 'border-[#DCE1F4] bg-[#F6F7FD] text-[#475569] hover:bg-[#EEF2FF]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}>
              <RefreshCw className={`h-3.5 w-3.5 ${loadingImg ? 'animate-spin' : ''}`} />
              <span>换一张</span>
            </button>
          </div>
          <input ref={inputRef} type="text" name="sms_captcha_code" autoComplete="off" data-lpignore="true" data-1p-ignore="true" data-bwignore="true" data-form-type="other" maxLength={4} value={code} onChange={(e) => setCode(e.target.value.replace(/[^a-zA-Z0-9]/g, '').toUpperCase().slice(0, 4))} placeholder="请输入 4 位字符" className={`w-full rounded-xl border px-3.5 py-2.5 text-center font-mono text-base font-semibold tracking-[0.35em] uppercase ${isPage ? 'border-[#DCE1F4] bg-[#F6F7FD] text-[#0F172A] focus:border-[#4F46E5] focus:bg-white focus:outline-none focus:ring-4 focus:ring-[#4F46E5]/10' : 'studio-input'}`} />
          {error && <div className="rounded-xl border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-600">{error}</div>}
          <div className="flex items-center justify-end gap-2 pt-1">
            <button type="button" disabled={submitting} onClick={onClose} className={`rounded-xl border px-3.5 py-2 text-xs font-medium ${isPage ? 'border-[#DCE1F4] text-[#475569] hover:bg-slate-50' : 'border-[var(--border-subtle)] text-[var(--text-secondary)]'}`}>取消</button>
            <button type="submit" disabled={submitting || loadingImg} className="inline-flex items-center gap-1.5 rounded-xl bg-gradient-to-r from-[#5B6CF9] to-[#4F46E5] px-4 py-2 text-xs font-semibold text-white shadow-sm hover:from-[#4F46E5] hover:to-[#4338CA] disabled:opacity-60">
              {submitting && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
              <span>确认并发送</span>
            </button>
          </div>
        </form>
      </div>
    </div>,
    document.body,
  );
};
