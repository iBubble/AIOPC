import React, { useEffect, useRef, useState } from 'react';
import { ChevronDown, ChevronRight, Download, Mic, Square, Upload } from 'lucide-react';
import { api } from '@/lib/api';
import { uploadFileDirect } from '@/lib/uploader';
import { stitchAudioBlobsToWav } from './audioMixer';
import type { VoiceItem } from './types';

interface InlineVoiceCloneBoxProps {
  language: string;
  channelChoice: 'local' | 'main' | 'relay';
  onDirectAudio: (file: File) => Promise<void> | void;
  onVoiceCloned: (newId: string) => void;
}

/** 全驱第 2 步内嵌「克隆声音 · 页内直录 20s 样本」（支持原声直用 / 存本地库 / 云端可选） */
export const InlineVoiceCloneBox: React.FC<InlineVoiceCloneBoxProps> = ({
  language,
  channelChoice,
  onDirectAudio,
  onVoiceCloned,
}) => {
  const [open, setOpen] = useState(false);
  const [recording, setRecording] = useState(false);
  const [recordSec, setRecordSec] = useState(0);
  const [sampleFile, setSampleFile] = useState<File | null>(null);
  const [samplePreview, setSamplePreview] = useState<string | null>(null);
  const [cloneName, setCloneName] = useState('我的口播音色');
  const [authorized, setAuthorized] = useState(false);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);
  const recorderRef = useRef<MediaRecorder | null>(null);
  const timerRef = useRef<number | null>(null);

  useEffect(() => () => { if (timerRef.current) window.clearInterval(timerRef.current); }, []);

  useEffect(() => {
    if (!sampleFile) { setSamplePreview(null); return; }
    const u = URL.createObjectURL(sampleFile);
    setSamplePreview(u);
    return () => URL.revokeObjectURL(u);
  }, [sampleFile]);

  const stopRecording = () => {
    if (timerRef.current) window.clearInterval(timerRef.current);
    timerRef.current = null;
    if (recorderRef.current?.state === 'recording') recorderRef.current.stop();
    setRecording(false);
  };

  const startRecording = async () => {
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1 } });
      const chunks: BlobPart[] = [];
      const mr = new MediaRecorder(stream);
      recorderRef.current = mr;
      mr.ondataavailable = (ev) => { if (ev.data.size > 0) chunks.push(ev.data); };
      mr.onstop = async () => {
        stream.getTracks().forEach((t) => t.stop());
        try {
          const wav = await stitchAudioBlobsToWav([new Blob(chunks, { type: mr.mimeType || 'audio/webm' })], '口播录音.wav', 0);
          setSampleFile(wav);
          setMsg('录制完成（已转为标准 WAV），可直接原声使用或保存入库');
        } catch {
          const fallback = new File(chunks, `mic-clone-${Date.now()}.webm`, { type: mr.mimeType || 'audio/webm' });
          setSampleFile(fallback);
        }
      };
      setRecordSec(0);
      setRecording(true);
      setMsg(null);
      mr.start();
      timerRef.current = window.setInterval(() => {
        setRecordSec((prev) => {
          if (prev + 1 >= 20) { stopRecording(); return 20; }
          return prev + 1;
        });
      }, 1000);
    } catch {
      setMsg('无法访问麦克风，请检查浏览器权限或改为导入本地音频');
    }
  };

  const saveLocalClone = async () => {
    if (!sampleFile || !cloneName.trim() || !authorized) return;
    setBusy(true);
    setMsg(null);
    try {
      const uploaded = await uploadFileDirect(sampleFile, 'voice_clone');
      const created = await api.post<VoiceItem>('/api/v1/voices/clone', {
        name: cloneName.trim(),
        audio_asset_id: uploaded.id,
        authorized_confirmed: true,
        authorized: true,
        language: language || 'zh',
      });
      onVoiceCloned(created.id);
      setOpen(false);
      setMsg('已保存到本地语音实验室共享库并选中');
    } catch (e) {
      setMsg(e instanceof Error ? e.message : '保存到本地音色库失败');
    } finally {
      setBusy(false);
    }
  };

  const submitCloudClone = async () => {
    if (!sampleFile || !cloneName.trim()) return;
    if (channelChoice === 'local') {
      setMsg('当前为本地免费引擎模式；如需提交外部云端克隆，请在顶部切换至「云端主通道」或「云端扩展通道」并配置 Key。');
      return;
    }
    setBusy(true);
    setMsg(null);
    try {
      const uploaded = await uploadFileDirect(sampleFile, 'voice_clone');
      const res = await api.post<{ id?: string; voice_id?: string; status?: string }>('/api/v1/digital-human/full-drive/voices/clone', {
        name: cloneName.trim(),
        audio_asset_id: uploaded.id,
        channel_type: channelChoice,
      });
      setMsg(`已创建云端克隆任务（编号：${res.voice_id || res.id || '已受理'}，状态：${res.status || 'queued'}）`);
    } catch (e) {
      setMsg(e instanceof Error ? e.message : '当前通道暂不支持云端克隆，请先使用「保存到本地音色库」');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="overflow-hidden rounded-2xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)]">
      <button type="button" onClick={() => setOpen((v) => !v)} className="flex w-full items-center justify-between px-4 py-3 text-xs font-semibold text-[var(--avatar-accent)]">
        <span className="inline-flex items-center gap-2"><Mic className="h-4 w-4" /><span>克隆声音 · 页内直录 20s 样本或导入</span></span>
        {open ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
      </button>
      {open && (
        <div className="space-y-3 border-t border-[var(--avatar-border)] bg-[var(--bg-surface)] p-4">
          <div className="flex flex-wrap items-center gap-2">
            {recording ? (
              <button type="button" onClick={stopRecording} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--status-err)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)]">
                <Square className="h-3.5 w-3.5 fill-current" /> <span>停止录音 ({recordSec}s / 20s)</span>
              </button>
            ) : (
              <button type="button" disabled={busy} onClick={() => void startRecording()} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--avatar-accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)]">
                <Mic className="h-3.5 w-3.5" /> <span>开始录音（20s 自动停）</span>
              </button>
            )}
            <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-medium text-[var(--text-secondary)]">
              <Upload className="h-3.5 w-3.5" /> <span>导入 WAV/MP3/M4A</span>
              <input type="file" accept=".wav,.mp3,.m4a,audio/*" className="hidden" onChange={(e) => { const f = e.target.files?.[0]; if (f) setSampleFile(f); }} />
            </label>
          </div>
          {samplePreview && (
            <div className="flex items-center gap-2">
              <audio src={samplePreview} controls className="h-8 flex-1" />
              <a href={samplePreview} download={sampleFile?.name || 'sample.wav'} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] px-2.5 py-1 text-[11px] text-[var(--text-primary)]"><Download className="h-3 w-3" /> 另存</a>
            </div>
          )}
          <input type="text" maxLength={60} value={cloneName} onChange={(e) => setCloneName(e.target.value)} placeholder="音色名称（最多 60 字）" className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
          <label className="flex items-center gap-2 text-xs text-[var(--text-secondary)]">
            <input type="checkbox" checked={authorized} onChange={(e) => setAuthorized(e.target.checked)} className="accent-[var(--avatar-accent)]" />
            <span>确认已获得该声纹主体合法授权（3–20s 清晰单人语音）</span>
          </label>
          <div className="flex flex-wrap gap-2">
            {sampleFile && (
              <button type="button" disabled={busy || recording} onClick={() => void onDirectAudio(sampleFile)} className="rounded-xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)] px-3 py-1.5 text-xs font-medium text-[var(--avatar-accent)]">
                直接用原音频口播（不朗读文案）
              </button>
            )}
            <button type="button" disabled={busy || recording || !sampleFile || !cloneName.trim() || !authorized} onClick={() => void saveLocalClone()} className="rounded-xl bg-[var(--avatar-accent)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-45">
              保存到本地音色库
            </button>
            <button type="button" disabled={busy || recording || !sampleFile || !cloneName.trim()} onClick={() => void submitCloudClone()} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] disabled:opacity-45">
              提交云端克隆（可选）
            </button>
          </div>
          {msg && <p className="text-xs text-[var(--avatar-accent)]">{msg}</p>}
        </div>
      )}
    </div>
  );
};
