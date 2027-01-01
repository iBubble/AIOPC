import React, { useEffect, useState } from 'react';
import { Globe2, Loader2, Radio, Sparkles } from 'lucide-react';
import { VoiceAuditionButton } from '@/components/common/VoiceAuditionButton';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { AudioMiniPlayer } from './AudioMiniPlayer';
import { postAudioEndpoint } from './audioApi';
import type { DialectItem, VoiceProfile } from './types';
import { VoiceHistoryList } from './VoiceHistoryList';

interface DialectTtsSectionProps {
  voices: VoiceProfile[];
  dialects: DialectItem[];
  engineOnline: boolean;
  selectedVoiceId: string;
  onSelectVoiceId: (id: string) => void;
}

const SAMPLE_SCRIPTS: Array<{ label: string; text: string }> = [
  { label: '品牌口播', text: '欢迎来到 OPC工作站，只需一段人声样本，即可一键驱动多语种与十九种中文方言高质量口播。' },
  { label: '生活闲聊', text: '今天天气巴适得很，下班以后约上几个老朋友去江边吹吹风，顺便聊聊新项目的创意。' },
];

/** 右栏：克隆 TTS & 19 种中文方言试听合成台 */
export const DialectTtsSection: React.FC<DialectTtsSectionProps> = ({
  voices,
  dialects,
  engineOnline,
  selectedVoiceId,
  onSelectVoiceId,
}) => {
  const [dialect, setDialect] = useState('standard');
  const [speed, setSpeed] = useState(1.0);
  const [text, setText] = useState(SAMPLE_SCRIPTS[0].text);
  const [running, setRunning] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  const [audioUrl, setAudioUrl] = useState('');
  const [audioIsBlob, setAudioIsBlob] = useState(false);
  const [historyRefresh, setHistoryRefresh] = useState(0);

  useEffect(() => {
    return () => {
      if (audioIsBlob && audioUrl) URL.revokeObjectURL(audioUrl);
    };
  }, [audioIsBlob, audioUrl]);

  useEffect(() => {
    if (!selectedVoiceId && voices.length > 0) {
      onSelectVoiceId(voices[0].id);
    }
  }, [selectedVoiceId, voices, onSelectVoiceId]);

  const speedPct = Math.round((speed - 1) * 100);
  const rateStr = `${speedPct >= 0 ? '+' : ''}${speedPct}%`;
  const activeDialect = dialects.find((d) => d.code === dialect);

  const handleSynthesize = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedVoiceId) {
      setErrorMsg('请先选择一个音色');
      return;
    }
    if (!text.trim()) {
      setErrorMsg('请输入待合成试听的文本内容');
      return;
    }
    setRunning(true);
    setErrorMsg('');
    try {
      const res = await postAudioEndpoint('/api/v1/voices/tts', {
        voice_id: selectedVoiceId,
        dialect,
        tts_dialect: dialect,
        speed,
        rate: rateStr,
        tts_rate: rateStr,
        text: text.trim(),
        output_format: 'mp3',
      });
      if (!res.url) throw new Error('合成完成但未返回音频地址');
      setAudioIsBlob(res.isBlobUrl);
      setAudioUrl(res.url);
      setText('');
      setDialect('standard');
      setSpeed(1.0);
      setHistoryRefresh((n) => n + 1);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '克隆 TTS 方言合成失败');
    } finally {
      setRunning(false);
    }
  };

  return (
    <form onSubmit={(e) => void handleSynthesize(e)} className="studio-card space-y-4 rounded-2xl p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Globe2 className="h-4 w-4 text-[var(--accent)]" />
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">克隆 TTS & 19 种中文方言试听</h2>
        </div>
        <span
          className="inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium"
          style={{
            color: engineOnline ? 'var(--status-ok)' : 'var(--status-warn)',
            backgroundColor: engineOnline ? 'var(--status-ok-soft)' : 'var(--status-warn-soft)',
          }}
        >
          <Radio className="h-3 w-3" />
          <span>{engineOnline ? `CosyVoice3 · ${dialects.length} 方言就绪` : '方言服务探测中'}</span>
        </span>
      </div>

      {/* 音色选择 + 语速滑块 */}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">目标音色（共享库）</label>
          <div className="flex items-center gap-2">
            <select
              value={selectedVoiceId}
              onChange={(e) => onSelectVoiceId(e.target.value)}
              className="studio-input min-w-0 flex-1 rounded-xl px-3 py-2 text-xs"
            >
              {voices.length === 0 && <option value="">暂无可用音色</option>}
              {voices.map((v) => (
                <option key={v.id} value={v.id}>
                  {v.name}（{v.isSystem ? '系统' : '自定义'}）
                </option>
              ))}
            </select>
            <VoiceAuditionButton
              voice={voices.find((v) => v.id === selectedVoiceId) ?? null}
              voiceId={selectedVoiceId}
            />
          </div>
        </div>

        <div>
          <div className="mb-1.5 flex items-center justify-between text-xs">
            <span className="font-medium text-[var(--text-secondary)]">语速调节</span>
            <span className="font-mono font-semibold text-[var(--accent)]">
              {speed.toFixed(1)}x ({rateStr})
            </span>
          </div>
          <input
            type="range"
            min={0.6}
            max={1.5}
            step={0.1}
            value={speed}
            onChange={(e) => setSpeed(Number(e.target.value))}
            className="mt-2 h-1.5 w-full cursor-pointer accent-[var(--accent)]"
          />
        </div>
      </div>

      {/* 19 种中文普通话与方言快捷矩阵 */}
      <div>
        <div className="mb-1.5 flex items-center justify-between text-xs">
          <span className="font-medium text-[var(--text-secondary)]">
            选择方言通道（共 {dialects.length} 种）
          </span>
          <span className="font-mono text-[11px] text-[var(--accent)]">{activeDialect?.label || dialect}</span>
        </div>
        <div className="grid grid-cols-3 gap-1.5 sm:grid-cols-4 lg:grid-cols-5">
          {dialects.map((d) => {
            const active = d.code === dialect;
            return (
              <button
                key={d.code}
                type="button"
                onClick={() => setDialect(d.code)}
                className={`rounded-lg border px-2 py-1.5 text-center text-xs transition-colors ${
                  active
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] font-semibold text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {d.label}
              </button>
            );
          })}
        </div>
      </div>

      {/* 试听文本 */}
      <div>
        <div className="mb-1.5 flex items-center justify-between gap-2">
          <label className="text-xs font-medium text-[var(--text-secondary)]">合成试听台词</label>
          <div className="flex gap-1.5">
            {SAMPLE_SCRIPTS.map((s) => (
              <button
                key={s.label}
                type="button"
                onClick={() => setText(s.text)}
                className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--text-muted)] hover:text-[var(--text-primary)]"
              >
                示例·{s.label}
              </button>
            ))}
          </div>
        </div>
        <textarea
          rows={3}
          value={text}
          onChange={(e) => setText(e.target.value)}
          placeholder="输入需要通过所选音色与方言朗读的中文文本..."
          className="studio-input w-full resize-none rounded-xl px-3.5 py-2.5 text-xs leading-relaxed"
        />
      </div>

      {errorMsg && (
        <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
          {errorMsg}
        </div>
      )}

      <button
        type="submit"
        disabled={running || !selectedVoiceId}
        className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
      >
        {running ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>{running ? '正在合成方言试听音频...' : '合成并试听方言音频'}</span>
        <PointsCostBadge pricingKey="voice_tts" variant="on-accent" />
      </button>

      {audioUrl && (
        <AudioMiniPlayer
          src={audioUrl}
          label={`合成结果 · ${activeDialect?.label || dialect} (${speed.toFixed(1)}x)`}
          downloadName={`tts-${dialect}.mp3`}
          autoPlay
        />
      )}

      <VoiceHistoryList mode="tts" title="近期方言/克隆合成成品" refreshKey={historyRefresh} />
    </form>
  );
};
