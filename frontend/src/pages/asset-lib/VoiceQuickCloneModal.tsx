import React, { useRef, useState } from 'react';
import { Loader2, Mic2, Upload, X } from 'lucide-react';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { api } from '@/lib/api';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { FALLBACK_DIALECTS } from '@/pages/voice-lab/types';

interface VoiceQuickCloneModalProps {
  open: boolean;
  onClose: () => void;
  onCloned: () => void;
}

/** 素材库 → 音色库快捷克隆弹窗（3–20s 授权人声上传直入共享音色库） */
export const VoiceQuickCloneModal: React.FC<VoiceQuickCloneModalProps> = ({ open, onClose, onCloned }) => {
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [name, setName] = useState('');
  const [dialect, setDialect] = useState('standard');
  const [file, setFile] = useState<File | null>(null);
  const [authorized, setAuthorized] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');

  useEscapeKey(open && !submitting, onClose);

  if (!open) return null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return setErrorMsg('请填写音色名称');
    if (!file) return setErrorMsg('请上传 3–20 秒清晰人声音频文件');
    if (!authorized) return setErrorMsg('请确认拥有该声音的合法使用授权');
    setSubmitting(true);
    setErrorMsg('');
    try {
      const form = new FormData();
      form.append('name', name.trim());
      form.append('dialect', dialect);
      form.append('language', 'zh');
      form.append('authorized', 'true');
      form.append('authorized_confirmed', 'true');
      form.append('audio', file, file.name);
      await api.post('/api/v1/voices/clone', form);
      setName('');
      setDialect('standard');
      setFile(null);
      setAuthorized(false);
      onCloned();
      onClose();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '克隆音色失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-xs"
      onClick={() => !submitting && onClose()}
    >
      <form
        onSubmit={(e) => void handleSubmit(e)}
        onClick={(e) => e.stopPropagation()}
        className="studio-card w-full max-w-md space-y-4 rounded-2xl p-5"
        style={{ boxShadow: 'var(--shadow-popover)' }}
      >
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--accent-soft)] text-[var(--accent)]">
              <Mic2 className="h-4 w-4" />
            </span>
            <div>
              <h3 className="text-sm font-semibold text-[var(--text-primary)]">克隆新音色到共享音色库</h3>
              <p className="text-[11px] text-[var(--text-muted)]">上传 3–20 秒无背景噪声人声，自动同步数字人与音乐创作</p>
            </div>
          </div>
          <button type="button" disabled={submitting} onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div>
          <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">音色名称</label>
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={60}
            placeholder="例如：我的主理人女声 / 品牌定制男声"
            className="studio-input w-full rounded-xl px-3 py-2 text-xs"
          />
        </div>

        <div>
          <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">主要方言通道</label>
          <select value={dialect} onChange={(e) => setDialect(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
            {FALLBACK_DIALECTS.map((d) => (
              <option key={d.code} value={d.code}>{d.label}</option>
            ))}
          </select>
        </div>

        <div>
          <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">参考人声样本（3–20s MP3/WAV/M4A）</label>
          <input
            ref={fileRef}
            type="file"
            accept=".mp3,.wav,.m4a,.flac,audio/*"
            className="hidden"
            onChange={(e) => { setFile(e.target.files?.[0] ?? null); setErrorMsg(''); }}
          />
          <button
            type="button"
            onClick={() => fileRef.current?.click()}
            className="flex w-full items-center justify-between rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] px-3 py-2.5 text-xs hover:border-[var(--accent)]"
          >
            <span className="flex items-center gap-2 truncate text-[var(--text-primary)]">
              <Upload className="h-4 w-4 shrink-0 text-[var(--accent)]" />
              <span className="truncate">{file ? file.name : '点击选择音频文件（≤32MB）'}</span>
            </span>
          </button>
        </div>

        <label className="flex cursor-pointer items-start gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--text-secondary)]">
          <input type="checkbox" checked={authorized} onChange={(e) => setAuthorized(e.target.checked)} className="mt-0.5 accent-[var(--accent)]" />
          <span>本人已获得说话人明确授权，确认合规用于音色克隆与数字内容创作。</span>
        </label>

        {errorMsg && (
          <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{errorMsg}</div>
        )}

        <div className="flex items-center justify-end gap-2 pt-1">
          <button type="button" disabled={submitting} onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs text-[var(--text-secondary)]">
            取消
          </button>
          <button type="submit" disabled={submitting} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {submitting && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            <span>克隆并入共享音色库</span>
            <PointsCostBadge pricingKey="voice_clone" variant="on-accent" />
          </button>
        </div>
      </form>
    </div>
  );
};
