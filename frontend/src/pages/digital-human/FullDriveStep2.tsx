import React, { useEffect, useRef, useState } from 'react';
import { ChevronDown, ChevronRight, Loader2, Mic, Play, Square, Upload, Volume2 } from 'lucide-react';
import { VoiceAuditionButton } from '@/components/common/VoiceAuditionButton';
import { api } from '@/lib/api';
import { uploadFileDirect } from '@/lib/uploader';
import { LANGUAGES_8, type VoiceItem } from './types';

interface FullDriveStep2Props {
  language: string;
  onLanguageChange: (lang: string) => void;
  script: string;
  onScriptChange: (text: string) => void;
  voices: VoiceItem[];
  voiceId: string;
  onVoiceChange: (id: string) => void;
  onVoiceCloned: (newId: string) => void;
}

export const FullDriveStep2: React.FC<FullDriveStep2Props> = ({
  language,
  onLanguageChange,
  script,
  onScriptChange,
  voices,
  voiceId,
  onVoiceChange,
  onVoiceCloned,
}) => {
  const [previewUrl, setPreviewUrl] = useState<string | null>(null);
  const [previewLoading, setPreviewLoading] = useState(false);
  const [cloneOpen, setCloneOpen] = useState(false);
  const [recording, setRecording] = useState(false);
  const [recordSec, setRecordSec] = useState(0);
  const [sampleBlob, setSampleBlob] = useState<File | null>(null);
  const [samplePreview, setSamplePreview] = useState<string | null>(null);
  const [cloneName, setCloneName] = useState('');
  const [authorized, setAuthorized] = useState(false);
  const [cloning, setCloning] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);
  const recorderRef = useRef<MediaRecorder | null>(null);
  const timerRef = useRef<number | null>(null);

  useEffect(() => () => { if (timerRef.current) window.clearInterval(timerRef.current); }, []);

  const currentLang = LANGUAGES_8.find((l) => l.code === language);

  const handlePreviewTts = async () => {
    if (!script.trim()) return setMsg('请先输入口播文案再试听');
    setPreviewLoading(true);
    setMsg(null);
    try {
      const res = await api.post<{ audio_url?: string; url?: string }>('/api/v1/voices/tts', {
        voice_id: voiceId,
        text: script.trim().slice(0, 120),
        language,
        dialect: 'standard',
      });
      setPreviewUrl(res.audio_url || res.url || null);
    } catch (e) {
      setMsg(e instanceof Error ? e.message : '试听合成暂不可用');
    } finally {
      setPreviewLoading(false);
    }
  };

  const stopRecording = () => {
    if (timerRef.current) window.clearInterval(timerRef.current);
    timerRef.current = null;
    recorderRef.current?.stop();
    setRecording(false);
  };

  const startRecording = async () => {
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      const chunks: BlobPart[] = [];
      const mr = new MediaRecorder(stream);
      recorderRef.current = mr;
      mr.ondataavailable = (ev) => { if (ev.data.size > 0) chunks.push(ev.data); };
      mr.onstop = () => {
        stream.getTracks().forEach((t) => t.stop());
        const blob = new Blob(chunks, { type: 'audio/webm' });
        const file = new File([blob], `mic-clone-${Date.now()}.webm`, { type: 'audio/webm' });
        setSampleBlob(file);
        setSamplePreview(URL.createObjectURL(blob));
      };
      setRecordSec(0);
      setRecording(true);
      mr.start();
      timerRef.current = window.setInterval(() => {
        setRecordSec((prev) => {
          if (prev + 1 >= 20) {
            stopRecording();
            return 20;
          }
          return prev + 1;
        });
      }, 1000);
    } catch {
      setMsg('无法访问麦克风，请检查浏览器权限或改为导入本地音频');
    }
  };

  const submitClone = async () => {
    if (!sampleBlob || !cloneName.trim() || !authorized) return;
    setCloning(true);
    setMsg(null);
    try {
      const uploaded = await uploadFileDirect(sampleBlob, 'voice_clone');
      const created = await api.post<VoiceItem>('/api/v1/voices/clone', {
        name: cloneName.trim(),
        audio_asset_id: uploaded.id,
        authorized_confirmed: true,
        authorized: true,
        language,
      });
      onVoiceCloned(created.id);
      setCloneName('');
      setSampleBlob(null);
      setCloneOpen(false);
      setMsg('声音克隆已入库并自动选中');
    } catch (e) {
      setMsg(e instanceof Error ? e.message : '克隆入库失败');
    } finally {
      setCloning(false);
    }
  };

  return (
    <div className="space-y-4">
      <div>
        <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">选择口播语种（8 语种混读支持）</label>
        <div className="flex flex-wrap gap-1.5">
          {LANGUAGES_8.map((lang) => (
            <button
              key={lang.code}
              type="button"
              onClick={() => onLanguageChange(lang.code)}
              className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                language === lang.code
                  ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
              }`}
            >
              {lang.label}
            </button>
          ))}
        </div>
        {currentLang?.hint && (
          <p className="mt-1.5 rounded-lg bg-[var(--avatar-surface)] px-3 py-1.5 text-[11px] text-[var(--avatar-accent)]">
            {currentLang.hint}
          </p>
        )}
      </div>

      <div>
        <div className="mb-1.5 flex items-center justify-between">
          <label className="text-xs font-medium text-[var(--text-secondary)]">口播脚本台词</label>
          <span className="font-mono text-[11px] text-[var(--text-muted)]">{script.length} 字</span>
        </div>
        <textarea
          rows={4}
          value={script}
          onChange={(e) => onScriptChange(e.target.value)}
          placeholder="请输入全驱数字人口播文案，支持中英日韩等多语种自然混读..."
          className="studio-input w-full rounded-xl px-3.5 py-2.5 text-sm leading-relaxed"
        />
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <select value={voiceId} onChange={(e) => onVoiceChange(e.target.value)} className="studio-input min-w-[150px] flex-1 rounded-xl px-3 py-2 text-xs">
          {voices.length === 0 && <option value="default_zh_female">共享默认主播女声</option>}
          {voices.map((v) => (
            <option key={v.id} value={v.id}>
              {v.name}{v.gender ? ` · ${v.gender}` : ''}{v.dialect ? ` · ${v.dialect}` : ''}
            </option>
          ))}
        </select>
        <VoiceAuditionButton
          voice={voices.find((v) => v.id === voiceId) ?? null}
          voiceId={voiceId}
          variant="purple"
        />
        <button
          type="button"
          onClick={() => void handlePreviewTts()}
          disabled={previewLoading}
          className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--avatar-border)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--avatar-accent)] hover:text-[var(--avatar-accent)]"
        >
          {previewLoading ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
          <span>合成台词试听</span>
        </button>
      </div>

      {previewUrl && (
        <div className="flex items-center gap-2 rounded-xl border border-[var(--avatar-border)] bg-[var(--bg-elevated)] px-3 py-2">
          <Volume2 className="h-4 w-4 text-[var(--avatar-accent)]" />
          <audio src={previewUrl} controls className="h-8 flex-1" />
        </div>
      )}

      {/* 折叠 20s 麦克风录音 / 导入极速克隆面板 */}
      <div className="overflow-hidden rounded-2xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)]">
        <button type="button" onClick={() => setCloneOpen((v) => !v)} className="flex w-full items-center justify-between px-4 py-3 text-xs font-semibold text-[var(--avatar-accent)]">
          <span className="inline-flex items-center gap-2">
            <Mic className="h-4 w-4" />
            <span>快速克隆专属音色（支持 20s 麦克风直录或本地导入）</span>
          </span>
          {cloneOpen ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
        </button>

        {cloneOpen && (
          <div className="space-y-3 border-t border-[var(--avatar-border)] bg-[var(--bg-surface)] p-4">
            <div className="flex flex-wrap items-center gap-2">
              {recording ? (
                <button type="button" onClick={stopRecording} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--status-err)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)]">
                  <Square className="h-3.5 w-3.5 fill-current" />
                  <span>停止录制 ({recordSec}s / 20s)</span>
                </button>
              ) : (
                <button type="button" onClick={() => void startRecording()} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--avatar-accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)]">
                  <Mic className="h-3.5 w-3.5" />
                  <span>开始 20s 麦克风录音</span>
                </button>
              )}
              <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
                <Upload className="h-3.5 w-3.5" />
                <span>导入 3–20s 音频</span>
                <input type="file" accept="audio/*" className="hidden" onChange={(e) => {
                  const f = e.target.files?.[0];
                  if (f) { setSampleBlob(f); setSamplePreview(URL.createObjectURL(f)); }
                }} />
              </label>
            </div>
            {samplePreview && <audio src={samplePreview} controls className="h-8 w-full" />}
            <input type="text" value={cloneName} onChange={(e) => setCloneName(e.target.value)} placeholder="新音色名称（将自动同步至共享音色库）" className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
            <label className="flex items-center gap-2 text-xs text-[var(--text-secondary)]">
              <input type="checkbox" checked={authorized} onChange={(e) => setAuthorized(e.target.checked)} className="accent-[var(--avatar-accent)]" />
              <span>我确认已获得该声纹主体的合法授权，仅用于合规内容创作</span>
            </label>
            <button type="button" disabled={cloning || !sampleBlob || !cloneName.trim() || !authorized} onClick={() => void submitClone()} className="rounded-xl bg-[var(--avatar-accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-45">
              {cloning ? '提取声纹入库中...' : '克隆并选中该音色'}
            </button>
          </div>
        )}
      </div>

      {msg && <p className="text-xs text-[var(--avatar-accent)]">{msg}</p>}
    </div>
  );
};
