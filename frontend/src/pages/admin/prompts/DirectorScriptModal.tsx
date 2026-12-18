import React, { useEffect, useState } from 'react';
import { Code2, Loader2, Save } from 'lucide-react';
import type { AdminDirectorScriptItem } from '@/types/adminResources';
import { AdminModal } from '../shared/AdminModal';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage, parseTagsInput } from '../shared/formatUtils';
import { ASPECT_RATIO_OPTIONS, H3_MODE_OPTIONS, SCRIPT_KIND_OPTIONS } from './constants';

interface DirectorScriptModalProps {
  open: boolean;
  editing: AdminDirectorScriptItem | null;
  onClose: () => void;
  onSubmit: (payload: Partial<AdminDirectorScriptItem>, editingId?: string) => Promise<void>;
}

const DEFAULT_SEGMENTS_JSON = JSON.stringify(
  [{ index: 1, duration_s: 10, shot_size: '特写', camera_movement: '缓慢推进', prompt_zh: '描述首段画面与声音' }],
  null,
  2,
);

/** 新增/编辑 AI 影视导演分镜剧本模板弹窗 */
export const DirectorScriptModal: React.FC<DirectorScriptModalProps> = ({ open, editing, onClose, onSubmit }) => {
  const [title, setTitle] = useState('');
  const [scriptKind, setScriptKind] = useState('template');
  const [category, setCategory] = useState('');
  const [aspectRatio, setAspectRatio] = useState('9:16');
  const [h3Mode, setH3Mode] = useState('t2va');
  const [totalSec, setTotalSec] = useState(20);
  const [segSec, setSegSec] = useState(10);
  const [prodTpl, setProdTpl] = useState('');
  const [creativeStrategy, setCreativeStrategy] = useState('');
  const [hookStrategy, setHookStrategy] = useState('');
  const [tagsText, setTagsText] = useState('');
  const [segmentsJson, setSegmentsJson] = useState(DEFAULT_SEGMENTS_JSON);
  const [isPublic, setIsPublic] = useState(true);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);

  useEffect(() => {
    if (!open) return;
    setTitle(editing?.title || '');
    setScriptKind(editing?.script_kind || 'template');
    setCategory(editing?.category || '');
    setAspectRatio(editing?.aspect_ratio || '9:16');
    setH3Mode(editing?.h3_mode || 't2va');
    setTotalSec(editing?.total_duration_sec ?? 20);
    setSegSec(editing?.segment_duration_sec ?? 10);
    setProdTpl(editing?.production_template || '');
    setCreativeStrategy(editing?.creative_strategy || '');
    setHookStrategy(editing?.hook_strategy || '');
    setTagsText(Array.isArray(editing?.tags) ? editing.tags.join(', ') : '');
    setSegmentsJson(editing?.segments ? JSON.stringify(editing.segments, null, 2) : DEFAULT_SEGMENTS_JSON);
    setIsPublic(editing?.is_public ?? true);
    setFeedback(null);
  }, [open, editing]);

  const handleFormatJson = () => {
    try {
      const parsed = JSON.parse(segmentsJson);
      setSegmentsJson(JSON.stringify(parsed, null, 2));
      setFeedback(null);
    } catch {
      setFeedback({ type: 'err', text: '分段 JSON 语法有误，请检查括号与逗号格式。' });
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (saving) return;
    let parsedSegments: Record<string, unknown>[];
    try {
      const raw = JSON.parse(segmentsJson);
      if (!Array.isArray(raw)) throw new Error('分段 JSON 必须是数组');
      parsedSegments = raw as Record<string, unknown>[];
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '分段 JSON 必须是合法的数组') });
      return;
    }

    setSaving(true);
    setFeedback(null);
    try {
      await onSubmit(
        {
          title: title.trim(),
          script_kind: scriptKind,
          category: category.trim(),
          aspect_ratio: aspectRatio,
          h3_mode: h3Mode,
          total_duration_sec: Number(totalSec) || 20,
          segment_duration_sec: Number(segSec) || 10,
          production_template: prodTpl.trim() || undefined,
          creative_strategy: creativeStrategy.trim() || undefined,
          hook_strategy: hookStrategy.trim(),
          segments: parsedSegments,
          tags: parseTagsInput(tagsText),
          is_public: isPublic,
        },
        editing?.id,
      );
      onClose();
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '保存分镜剧本失败') });
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminModal open={open} onClose={onClose} maxWidthClass="max-w-3xl" title={editing ? `编辑分镜模板 · ${editing.title}` : '新建导演分镜模板'}>
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3.5 text-xs">
        <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <label className="block space-y-1 sm:col-span-2">
            <span className="font-medium text-[var(--text-secondary)]">剧本标题 *</span>
            <input required value={title} onChange={(e) => setTitle(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">剧本类型</span>
            <select value={scriptKind} onChange={(e) => setScriptKind(e.target.value)} className="studio-input w-full rounded-lg px-2.5 py-2">
              {SCRIPT_KIND_OPTIONS.filter((o) => o.value !== 'all').map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
            </select>
          </label>
        </div>

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-5">
          <label className="block space-y-1 col-span-2">
            <span className="font-medium text-[var(--text-secondary)]">行业/题材分类</span>
            <input value={category} onChange={(e) => setCategory(e.target.value)} placeholder="如：科技发布 / 美妆" className="studio-input w-full rounded-lg px-3 py-2" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">画幅</span>
            <select value={aspectRatio} onChange={(e) => setAspectRatio(e.target.value)} className="studio-input w-full rounded-lg px-2 py-2">
              {ASPECT_RATIO_OPTIONS.map((r) => <option key={r} value={r}>{r}</option>)}
            </select>
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">H3 模式</span>
            <select value={h3Mode} onChange={(e) => setH3Mode(e.target.value)} className="studio-input w-full rounded-lg px-2 py-2 font-mono">
              {H3_MODE_OPTIONS.map((m) => <option key={m} value={m}>{m}</option>)}
            </select>
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">总时长 / 单段(秒)</span>
            <div className="flex gap-1">
              <input type="number" min={1} value={totalSec} onChange={(e) => setTotalSec(Number(e.target.value))} className="studio-input w-1/2 rounded-lg px-2 py-2 font-mono" />
              <input type="number" min={1} value={segSec} onChange={(e) => setSegSec(Number(e.target.value))} className="studio-input w-1/2 rounded-lg px-2 py-2 font-mono" />
            </div>
          </label>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <input value={prodTpl} onChange={(e) => setProdTpl(e.target.value)} placeholder="生产模板标识（production_template）" className="studio-input rounded-lg px-3 py-2" />
          <input value={creativeStrategy} onChange={(e) => setCreativeStrategy(e.target.value)} placeholder="创意策略（creative_strategy）" className="studio-input rounded-lg px-3 py-2" />
        </div>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">黄金钩子策略（hook_strategy）</span>
          <input value={hookStrategy} onChange={(e) => setHookStrategy(e.target.value)} placeholder="前 3 秒视觉冲击与痛点反转描述..." className="studio-input w-full rounded-lg px-3 py-2" />
        </label>

        <div className="space-y-1">
          <div className="flex items-center justify-between">
            <span className="font-medium text-[var(--text-secondary)]">分镜分段数组（segments JSON） *</span>
            <button type="button" onClick={handleFormatJson} className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--accent)] hover:border-[var(--accent)]">
              <Code2 className="h-3 w-3" /><span>格式化校验</span>
            </button>
          </div>
          <textarea rows={8} value={segmentsJson} onChange={(e) => setSegmentsJson(e.target.value)} className="studio-input w-full rounded-lg p-3 font-mono text-[11px] leading-relaxed" />
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3 sm:items-center">
          <input value={tagsText} onChange={(e) => setTagsText(e.target.value)} placeholder="标签，逗号分隔" className="studio-input rounded-lg px-3 py-2 sm:col-span-2" />
          <label className="inline-flex items-center gap-2"><input type="checkbox" checked={isPublic} onChange={(e) => setIsPublic(e.target.checked)} className="accent-[var(--accent)]" /><span>设为全站公开模板</span></label>
        </div>

        <div className="flex justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={saving} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>{saving ? '保存中...' : '保存剧本'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
