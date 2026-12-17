import React, { useEffect, useState } from 'react';
import { CheckCircle2, CloudDownload, Loader2, Sparkles } from 'lucide-react';
import { api } from '@/lib/api';
import { AudioMiniPlayer } from './AudioMiniPlayer';
import { extractAudioUrlFromJson } from './audioApi';
import type { VolcVoiceItem } from './types';

interface VolcSynthesizePanelProps {
  selected: VolcVoiceItem | null;
  onSynced: () => void;
  onNotify: (msg: string) => void;
}

/** 火山云音色 V3 右侧合成参考音频并入共享音色库面板 */
export const VolcSynthesizePanel: React.FC<VolcSynthesizePanelProps> = ({
  selected,
  onSynced,
  onNotify,
}) => {
  const [aliasName, setAliasName] = useState('');
  const [sampleText, setSampleText] = useState(
    '您好，欢迎体验 OPC工作站火山豆包云音色 V3，本段参考音频将直接沉淀至共享音色库。',
  );
  const [running, setRunning] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  const [audioUrl, setAudioUrl] = useState('');

  useEffect(() => {
    if (selected) {
      setAliasName(`火山·${selected.name}`);
      setAudioUrl(selected.previewUrl || '');
      setErrorMsg('');
    }
  }, [selected]);

  const handleSynthesize = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selected) return;
    if (!sampleText.trim()) {
      setErrorMsg('请输入用于生成参考样本的合成文本');
      return;
    }
    setRunning(true);
    setErrorMsg('');
    try {
      const res = await api.post<Record<string, unknown>>('/api/v1/voices/volc-synthesize', {
        speaker_id: selected.speakerId,
        voice_id: selected.id,
        voice_name: aliasName.trim() || `火山·${selected.name}`,
        name: aliasName.trim() || `火山·${selected.name}`,
        version: selected.version,
        dialect: selected.dialect,
        text: sampleText.trim(),
        save_to_library: true,
      });
      if (res?.needs_config === true || res?.configured === false) {
        setErrorMsg(
          String(res?.message ?? res?.hint ?? '尚未配置火山豆包 V3 密钥，请先前往「14 API 接入」配置 volc_tts 凭据。'),
        );
        return;
      }
      if (typeof res?.error === 'string' && res.error) {
        setErrorMsg(res.error);
        return;
      }
      const url = extractAudioUrlFromJson(res || {});
      if (!url) {
        setErrorMsg(String(res?.message ?? '火山 V3 未返回有效音频，请检查 API 接入配置'));
        return;
      }
      setAudioUrl(url);
      onNotify(`已合成火山 V3 音色「${aliasName.trim() || selected.name}」并入共享音色库`);
      onSynced();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '火山 V3 合成入库失败，请确认已在 API 接入配置火山凭据');
    } finally {
      setRunning(false);
    }
  };

  return (
    <form onSubmit={(e) => void handleSynthesize(e)} className="studio-card space-y-4 rounded-2xl p-5">
      <div className="flex items-center gap-2">
        <CloudDownload className="h-4 w-4 text-[var(--accent)]" />
        <h3 className="text-sm font-semibold text-[var(--text-primary)]">合成参考音频并入共享库</h3>
      </div>

      {!selected ? (
        <p className="rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-10 text-center text-xs text-[var(--text-muted)]">
          请在左侧目录选择任意火山云音色，即可试听或一键合成参考音频并同步至共享音色库（数字人可直接选用）。
        </p>
      ) : (
        <>
          <div className="rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] p-3 text-xs">
            <div className="flex items-center justify-between gap-2">
              <span className="font-semibold text-[var(--text-primary)]">{selected.name}</span>
              <span className="rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] text-[var(--accent)]">
                {selected.version}
              </span>
            </div>
            <p className="mt-1 font-mono text-[11px] text-[var(--text-secondary)]">
              Speaker: {selected.speakerId} · {selected.usage} · {selected.dialect}
            </p>
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">入库音色命名</label>
            <input
              type="text"
              value={aliasName}
              onChange={(e) => setAliasName(e.target.value)}
              className="studio-input w-full rounded-xl px-3 py-2 text-xs"
            />
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">参考合成文本</label>
            <textarea
              rows={4}
              value={sampleText}
              onChange={(e) => setSampleText(e.target.value)}
              className="studio-input w-full resize-none rounded-xl px-3 py-2 text-xs leading-relaxed"
            />
          </div>

          {errorMsg && (
            <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
              {errorMsg}
            </div>
          )}

          <button
            type="submit"
            disabled={running}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            {running ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
            <span>{running ? '正在调用火山 V3 合成并入库...' : '一键合成参考音频并入共享音色库'}</span>
          </button>

          {audioUrl && (
            <AudioMiniPlayer src={audioUrl} label={`参考试听 · ${selected.name}`} downloadName={`${selected.speakerId}.mp3`} />
          )}

          <p className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
            <CheckCircle2 className="h-3.5 w-3.5 text-[var(--status-ok)]" />
            <span>入库后将自动出现在「共享音色库」与「数字人」音色列表中</span>
          </p>
        </>
      )}
    </form>
  );
};
