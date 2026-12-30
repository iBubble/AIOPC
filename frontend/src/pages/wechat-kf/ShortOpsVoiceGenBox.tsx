import React, { useEffect, useState } from 'react';
import { Loader2, Sparkles, Volume2 } from 'lucide-react';
import { api } from '@/lib/api';

interface VoiceItemLite {
  id: string;
  name?: string;
  display_name?: string;
  provider?: string;
}

interface ShortOpsVoiceGenBoxProps {
  title: string;
  subtitleText: string;
  onVoiceGenerated: (assetId: string, filename: string) => void;
  onError: (msg: string) => void;
}

/** 制作台智能配音合成入库微组件（POST /api/v1/ops/voices/generate） */
export const ShortOpsVoiceGenBox: React.FC<ShortOpsVoiceGenBoxProps> = ({
  title,
  subtitleText,
  onVoiceGenerated,
  onError,
}) => {
  const [open, setOpen] = useState(false);
  const [voices, setVoices] = useState<VoiceItemLite[]>([]);
  const [voiceId, setVoiceId] = useState('');
  const [voiceText, setVoiceText] = useState('');
  const [generating, setGenerating] = useState(false);

  useEffect(() => {
    if (!open || voices.length > 0) return;
    api
      .get<{ items?: VoiceItemLite[] } | VoiceItemLite[]>('/api/v1/voices')
      .then((res) => {
        const list = Array.isArray(res) ? res : res?.items ?? [];
        setVoices(list);
        if (list[0]?.id) setVoiceId(list[0].id);
      })
      .catch(() => undefined);
  }, [open, voices.length]);

  const handleGenerate = async () => {
    if (!voiceText.trim() && !subtitleText.trim() && !title.trim()) {
      onError('请填写配音文案，或先填写字幕 / 短视频主题');
      return;
    }
    setGenerating(true);
    try {
      const res = await api.post<{ asset_id?: string; id?: string; filename?: string }>('/api/v1/ops/voices/generate', {
        voice_id: voiceId || undefined,
        voice_text: voiceText.trim() || undefined,
        subtitle_text: subtitleText.trim() || undefined,
        title: title.trim() || undefined,
      });
      const aid = res.asset_id || res.id || '';
      if (!aid) throw new Error('未能生成配音资产');
      onVoiceGenerated(aid, res.filename || `配音_${aid}.mp3`);
      setOpen(false);
    } catch (err) {
      onError(err instanceof Error ? err.message : '生成配音失败');
    } finally {
      setGenerating(false);
    }
  };

  return (
    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
      <div className="flex items-center justify-between gap-2">
        <span className="inline-flex items-center gap-1.5 text-xs font-medium text-[var(--text-primary)]">
          <Volume2 className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span>智能配音（文案留空时自动取字幕或主题）</span>
        </span>
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          className="text-[11px] font-medium text-[var(--accent)] hover:underline"
        >
          {open ? '收起' : '展开配音合成'}
        </button>
      </div>

      {open && (
        <div className="mt-2.5 space-y-2 border-t border-[var(--border-subtle)] pt-2.5">
          <select
            value={voiceId}
            onChange={(e) => setVoiceId(e.target.value)}
            className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs"
          >
            <option value="">默认本地声音克隆 / 音色库</option>
            {voices.map((v) => (
              <option key={v.id} value={v.id}>
                {v.display_name || v.name || v.id}
              </option>
            ))}
          </select>
          <textarea
            rows={2}
            value={voiceText}
            onChange={(e) => setVoiceText(e.target.value)}
            placeholder="输入配音文案；留空时将自动使用下方字幕或主题生成配音..."
            className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs"
          />
          <button
            type="button"
            disabled={generating}
            onClick={() => void handleGenerate()}
            className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            {generating ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
            <span>{generating ? '合成中...' : '生成配音并加入素材库'}</span>
          </button>
        </div>
      )}
    </div>
  );
};
