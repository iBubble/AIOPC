import React, { useEffect, useState } from 'react';
import { CheckCircle2, CloudDownload, Loader2, Sparkles } from 'lucide-react';
import { api } from '@/lib/api';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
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
  const [sourceMode, setSourceMode] = useState<'catalog' | 'custom'>('catalog');
  const [customSpeakerId, setCustomSpeakerId] = useState('');
  const [customResourceId, setCustomResourceId] = useState<'seed-tts-2.0' | 'seed-tts-1.0'>('seed-tts-2.0');
  const [customDialect, setCustomDialect] = useState('普通话');
  const [aliasName, setAliasName] = useState('');
  const [sampleText, setSampleText] = useState(
    '您好，欢迎体验 OPC工作站火山豆包云音色 V3，本段参考音频将直接沉淀至共享音色库。',
  );
  const [running, setRunning] = useState(false);
  const [allowFallbackLocal, setAllowFallbackLocal] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  const [audioUrl, setAudioUrl] = useState('');

  useEffect(() => {
    if (selected && sourceMode === 'catalog') {
      setAliasName(`火山·${selected.name}`);
      if (selected.sampleText) setSampleText(selected.sampleText);
      setAudioUrl(selected.previewUrl || '');
      setErrorMsg('');
    }
  }, [selected, sourceMode]);

  const handleSynthesize = async (e: React.FormEvent) => {
    e.preventDefault();
    const targetSpeaker = sourceMode === 'custom' ? customSpeakerId.trim() : selected?.speakerId || '';
    if (!targetSpeaker) {
      setErrorMsg(sourceMode === 'custom' ? '请填写自定义 Speaker ID / VoiceType' : '请先在左侧选择音色');
      return;
    }
    if (!sampleText.trim()) {
      setErrorMsg('请输入用于生成参考样本的合成文本');
      return;
    }
    const ver = sourceMode === 'custom' ? (customResourceId === 'seed-tts-1.0' ? '1.0' : '2.0') : (selected?.version || '2.0').replace(/^TTS\s*/i, '');
    const targetName = aliasName.trim() || (sourceMode === 'custom' ? `火山·${targetSpeaker}` : `火山·${selected?.name || targetSpeaker}`);
    setRunning(true);
    setErrorMsg('');
    try {
      const res = await api.post<Record<string, unknown>>('/api/v1/voices/volc-synthesize', {
        speaker_id: targetSpeaker,
        voice_id: sourceMode === 'catalog' ? selected?.id : targetSpeaker,
        voice_name: targetName,
        name: targetName,
        tts_version: ver,
        version: ver,
        resource_id: sourceMode === 'custom' ? customResourceId : selected?.resourceId,
        dialect: sourceMode === 'custom' ? customDialect.trim() || '普通话' : selected?.dialect || '普通话',
        text: sampleText.trim(),
        save_to_library: true,
        save_to_shared: true,
        fallback_local: allowFallbackLocal,
      });
      if (res?.needs_config === true || res?.configured === false) {
        setErrorMsg(
          String(res?.message ?? res?.hint ?? '尚未配置火山豆包 V3 密钥，请前往「14 API 接入」配置 x-api-key 或 X-Api-App-Id + X-Api-Access-Key。'),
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
      setCustomSpeakerId('');
      setAliasName('');
      setSampleText('');
      onNotify(`已合成火山 V3 音色「${targetName}」并入共享音色库`);
      onSynced();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '火山 V3 合成入库失败，请核对 API 接入中的 x-api-key 或 AppID+AccessKey 配置');
    } finally {
      setRunning(false);
    }
  };

  return (
    <form onSubmit={(e) => void handleSynthesize(e)} className="studio-card space-y-4 rounded-2xl p-5">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <CloudDownload className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">合成参考音频并入共享库</h3>
        </div>
        <div className="flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-0.5 text-[11px]">
          <button type="button" onClick={() => setSourceMode('catalog')} className={`rounded-md px-2 py-0.5 ${sourceMode === 'catalog' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>目录音色</button>
          <button type="button" onClick={() => setSourceMode('custom')} className={`rounded-md px-2 py-0.5 ${sourceMode === 'custom' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>自定义 ID</button>
        </div>
      </div>

      {sourceMode === 'catalog' && !selected ? (
        <p className="rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-10 text-center text-xs text-[var(--text-muted)]">
          请在左侧目录选择任意火山云音色，或切换至「自定义 ID」直接输入 Speaker ID。
        </p>
      ) : (
        <>
          {sourceMode === 'custom' ? (
            <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
              <input
                type="text"
                value={customSpeakerId}
                onChange={(e) => setCustomSpeakerId(e.target.value)}
                placeholder="Speaker ID（如 zh_female_xxx_uranus_bigtts）"
                className="studio-input w-full rounded-lg px-2.5 py-1.5 font-mono text-xs"
              />
              <div className="grid grid-cols-2 gap-2">
                <select value={customResourceId} onChange={(e) => setCustomResourceId(e.target.value as 'seed-tts-2.0' | 'seed-tts-1.0')} className="studio-input rounded-lg px-2 py-1.5 text-xs">
                  <option value="seed-tts-2.0">TTS 2.0 · seed-tts-2.0</option>
                  <option value="seed-tts-1.0">TTS 1.0 · seed-tts-1.0</option>
                </select>
                <input type="text" value={customDialect} onChange={(e) => setCustomDialect(e.target.value)} placeholder="语言/方言" className="studio-input rounded-lg px-2 py-1.5 text-xs" />
              </div>
              <p className="text-[10px] text-[var(--text-muted)]">TTS 1.0 方言音色需火山账号开通 seed-tts-1.0 资源；支持 x-api-key 与 AppID+AccessKey 双鉴权。</p>
            </div>
          ) : selected && (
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
          )}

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

          <label className="flex cursor-pointer items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
            <input
              type="checkbox"
              checked={allowFallbackLocal}
              onChange={(e) => setAllowFallbackLocal(e.target.checked)}
              className="h-3.5 w-3.5 accent-[var(--accent)]"
            />
            <span>未配置火山 V3 密钥时允许使用本地语音引擎降级试听</span>
          </label>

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
            <PointsCostBadge pricingKey="voice_volc_tts" variant="on-accent" />
          </button>

          {audioUrl && (
            <AudioMiniPlayer
              src={audioUrl}
              label={`参考试听 · ${sourceMode === 'custom' ? customSpeakerId || '自定义音色' : selected?.name || ''}`}
              downloadName={`${sourceMode === 'custom' ? customSpeakerId || 'volc-custom' : selected?.speakerId || 'volc'}.mp3`}
            />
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
