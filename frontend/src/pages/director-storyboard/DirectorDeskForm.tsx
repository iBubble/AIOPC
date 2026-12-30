import React, { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ChevronDown, ChevronUp, Cpu, History, Loader2, Sparkles, X } from 'lucide-react';
import {
  AtMentionComposer,
  type PickedLibraryAsset,
  type UploadedMediaSlotItem,
} from '@/components/common/AtMentionComposer';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { PromptCraftTriggerButton } from '@/components/common/PromptCraftTriggerButton';
import {
  ASPECT_RATIO_OPTIONS,
  H3_MODE_OPTIONS,
  SOURCE_STATUS_OPTIONS,
  TOTAL_DURATION_OPTIONS,
} from './catalogFallbacks';
import type {
  DirectorAdProfile,
  DirectorProductionTemplate,
  DirectorScript,
  H3ModeValue,
} from './types';

export interface DirectorDeskFormValues {
  title: string;
  brief: string;
  templateId: string;
  strategyId: string;
  totalSec: number;
  segSec: number;
  aspectRatio: string;
  h3Mode: H3ModeValue;
  dialogueRule: 'no_dialogue' | 'narration' | 'dialogue';
  dialogueText: string;
  targetAudience: string;
  coreGoal: string;
  styleConstraint: string;
  sourceNotes: string;
  sourceStatus: string;
}

interface DirectorDeskFormProps {
  values: DirectorDeskFormValues;
  templates: DirectorProductionTemplate[];
  profiles: DirectorAdProfile[];
  attachedMedia: UploadedMediaSlotItem[];
  history: DirectorScript[];
  selectedId?: string;
  submitting: boolean;
  error: string | null;
  onChange: (patch: Partial<DirectorDeskFormValues>) => void;
  onSelectTemplate: (templateId: string) => void;
  onAttachMedia: (picked: PickedLibraryAsset) => UploadedMediaSlotItem;
  onRemoveMedia: (idx: number) => void;
  onSubmit: (ev: React.FormEvent) => void;
  onSelectHistory: (item: DirectorScript) => void;
  onDeleteHistory: (item: DirectorScript) => void;
}

export const DirectorDeskForm: React.FC<DirectorDeskFormProps> = ({
  values,
  templates,
  profiles,
  attachedMedia,
  history,
  selectedId,
  submitting,
  error,
  onChange,
  onSelectTemplate,
  onAttachMedia,
  onRemoveMedia,
  onSubmit,
  onSelectHistory,
  onDeleteHistory,
}) => {
  const navigate = useNavigate();
  const [showEngineHint, setShowEngineHint] = useState(false);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const activeProfile = profiles.find((p) => p.id === values.strategyId) ?? profiles[0];
  const segDurationChoices = [4, 5, 6, 8, 10].filter(
    (s) => s <= values.totalSec && (values.totalSec % s === 0 || s === 8 || s === 10),
  );

  return (
    <form onSubmit={onSubmit} className="studio-card space-y-3.5 rounded-2xl p-4 sm:p-5">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-sm font-semibold text-[var(--text-primary)]">AI 导演分镜策划台</h2>
        <button
          type="button"
          onClick={() => setShowEngineHint((v) => !v)}
          className="inline-flex items-center gap-1 rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-medium text-[var(--accent)] hover:opacity-90"
        >
          <Cpu className="h-3 w-3" />
          <span>本地 Qwen3.8 / M4</span>
          {showEngineHint ? <ChevronUp className="h-3 w-3" /> : <ChevronDown className="h-3 w-3" />}
        </button>
      </div>

      {showEngineHint && (
        <div className="space-y-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--bg-elevated)] p-3 text-xs">
          <div className="flex items-center justify-between gap-2">
            <span className="font-medium text-[var(--text-primary)]">Local-First 默认走本机 Qwen3.8-27B</span>
            <button
              type="button"
              onClick={() => navigate('/api-config')}
              className="text-[11px] font-medium text-[var(--accent)] hover:underline"
            >
              配置可选 MiniMax-M4 →
            </button>
          </div>
          <p className="text-[11px] text-[var(--text-muted)]">
            默认零延迟调用本地 NPU Qwen3.8-27B（关闭思考链并自动触发 H3 校验与二次自修），无需外部密钥即可完整生成。
          </p>
        </div>
      )}

      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
        <label className="block space-y-1">
          <span className="text-xs font-medium text-[var(--text-secondary)]">生产母版 ({templates.length} 套)</span>
          <select
            value={values.templateId}
            onChange={(e) => onSelectTemplate(e.target.value)}
            className="studio-input w-full rounded-xl px-2.5 py-2 text-xs"
          >
            {templates.map((t) => (
              <option key={t.id} value={t.id}>
                {t.category} · {t.title}
              </option>
            ))}
          </select>
        </label>
        <label className="block space-y-1">
          <span className="text-xs font-medium text-[var(--text-secondary)]">广告创意策略 ({profiles.length} 套)</span>
          <select
            value={values.strategyId}
            onChange={(e) => onChange({ strategyId: e.target.value })}
            className="studio-input w-full rounded-xl px-2.5 py-2 text-xs"
          >
            {profiles.map((p) => (
              <option key={p.id} value={p.id}>
                {p.category} · {p.title}
              </option>
            ))}
          </select>
        </label>
      </div>

      {activeProfile && (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
          <span className="font-semibold text-[var(--accent)]">{activeProfile.title}：</span>
          {activeProfile.summary}
        </div>
      )}

      <label className="block space-y-1">
        <span className="text-xs font-medium text-[var(--text-secondary)]">项目名称（可选）</span>
        <input
          type="text"
          value={values.title}
          onChange={(e) => onChange({ title: e.target.value })}
          placeholder="例如：山茶花精华 20 秒竖屏广告片"
          className="studio-input w-full rounded-xl px-3 py-1.5 text-xs"
        />
      </label>

      <div className="space-y-1.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-xs font-medium text-[var(--text-secondary)]">
            创意简报 / 产品卖点（支持 @ 引入角色与六大资产库）
          </span>
          <PromptCraftTriggerButton
            label="表演/运镜技法"
            defaultDomain="emotion_arc"
            moduleFilter="director-storyboard"
            onInsert={(txt) => onChange({ brief: values.brief.trim() ? `${values.brief.trim()}\n${txt}` : txt })}
          />
        </div>
        <AtMentionComposer
          value={values.brief}
          onChange={(next) => onChange({ brief: next })}
          uploadedMedia={attachedMedia}
          onAttachMedia={onAttachMedia}
          placeholder="写清楚主角、产品卖点、面对的阻力、期望观众看完后的行动，输入 @ 可直接插入角色/姿态/服饰/人像/白模/素材芯片..."
          rows={4}
          ariaLabel="创意简报与资产引用编辑器"
        />
        {attachedMedia.length > 0 && (
          <div className="flex flex-wrap gap-1.5 pt-1">
            {attachedMedia.map((m, idx) => (
              <span
                key={`${m.kind}-${m.id || idx}`}
                className="inline-flex items-center gap-1 rounded-full border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] text-[var(--text-primary)]"
              >
                {m.thumbnailUrl && (
                  <img src={m.thumbnailUrl} alt="" className="h-3.5 w-3.5 rounded object-cover" />
                )}
                <span className="max-w-[120px] truncate">{m.label}</span>
                <button
                  type="button"
                  onClick={() => onRemoveMedia(idx)}
                  title="移除此参考资产"
                  className="text-[var(--text-muted)] hover:text-[var(--status-err)]"
                >
                  <X className="h-3 w-3" />
                </button>
              </span>
            ))}
          </div>
        )}
      </div>

      <div className="grid grid-cols-2 gap-2.5">
        <label className="space-y-1">
          <span className="text-[11px] text-[var(--text-secondary)]">传播 / 戏剧目标</span>
          <input
            type="text"
            value={values.coreGoal}
            onChange={(e) => onChange({ coreGoal: e.target.value })}
            placeholder="如：让观众预约体验"
            className="studio-input w-full rounded-xl px-2.5 py-1.5 text-xs"
          />
        </label>
        <label className="space-y-1">
          <span className="text-[11px] text-[var(--text-secondary)]">目标受众</span>
          <input
            type="text"
            value={values.targetAudience}
            onChange={(e) => onChange({ targetAudience: e.target.value })}
            placeholder="如：首次创业者"
            className="studio-input w-full rounded-xl px-2.5 py-1.5 text-xs"
          />
        </label>
      </div>

      <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
        <label className="space-y-1">
          <span className="text-[11px] text-[var(--text-secondary)]">总时长</span>
          <select
            value={values.totalSec}
            onChange={(e) => {
              const nextTotal = Number(e.target.value);
              const divisors = [4, 5, 6, 8, 10].filter((s) => s <= nextTotal && nextTotal % s === 0);
              const nextSeg = divisors.includes(values.segSec) ? values.segSec : divisors[divisors.length - 1] || 10;
              onChange({ totalSec: nextTotal, segSec: nextSeg });
            }}
            className="studio-input w-full rounded-lg px-2 py-1.5 font-mono text-xs"
          >
            {TOTAL_DURATION_OPTIONS.map((sec) => (
              <option key={sec} value={sec}>{sec} 秒</option>
            ))}
          </select>
        </label>
        <label className="space-y-1">
          <span className="text-[11px] text-[var(--text-secondary)]">单段时长</span>
          <select
            value={values.segSec}
            onChange={(e) => onChange({ segSec: Number(e.target.value) })}
            className="studio-input w-full rounded-lg px-2 py-1.5 font-mono text-xs"
          >
            {(segDurationChoices.length ? segDurationChoices : [8, 10]).map((s) => (
              <option key={s} value={s}>{s} 秒</option>
            ))}
          </select>
        </label>
        <label className="space-y-1">
          <span className="text-[11px] text-[var(--text-secondary)]">画幅</span>
          <select
            value={values.aspectRatio}
            onChange={(e) => onChange({ aspectRatio: e.target.value })}
            className="studio-input w-full rounded-lg px-2 py-1.5 font-mono text-xs"
          >
            {ASPECT_RATIO_OPTIONS.map((r) => (
              <option key={r} value={r}>{r}</option>
            ))}
          </select>
        </label>
        <label className="space-y-1">
          <span className="text-[11px] text-[var(--text-secondary)]">H3 模式</span>
          <select
            value={values.h3Mode}
            onChange={(e) => onChange({ h3Mode: e.target.value as H3ModeValue })}
            className="studio-input w-full rounded-lg px-2 py-1.5 font-mono text-xs"
          >
            {H3_MODE_OPTIONS.map((m) => (
              <option key={m.value} value={m.value}>{m.label}</option>
            ))}
          </select>
        </label>
      </div>

      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
        <button
          type="button"
          onClick={() => setShowAdvanced((v) => !v)}
          className="flex w-full items-center justify-between font-medium text-[var(--text-primary)]"
        >
          <span>对白、限制与来源授权</span>
          {showAdvanced ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
        </button>
        {showAdvanced && (
          <div className="mt-3 space-y-2.5">
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <label className="space-y-1">
                <span className="text-[11px] text-[var(--text-secondary)]">对白策略</span>
                <select
                  value={values.dialogueRule}
                  onChange={(e) => onChange({ dialogueRule: e.target.value as DirectorDeskFormValues['dialogueRule'] })}
                  className="studio-input w-full rounded-lg px-2 py-1 text-xs"
                >
                  <option value="no_dialogue">纯画面+环境拟音（无对白）</option>
                  <option value="narration">精简旁白解说</option>
                  <option value="dialogue">含人物对白台词</option>
                </select>
              </label>
              <label className="space-y-1">
                <span className="text-[11px] text-[var(--text-secondary)]">来源状态</span>
                <select
                  value={values.sourceStatus}
                  onChange={(e) => onChange({ sourceStatus: e.target.value })}
                  className="studio-input w-full rounded-lg px-2 py-1 text-xs"
                >
                  {SOURCE_STATUS_OPTIONS.map((opt) => (
                    <option key={opt.value} value={opt.value}>{opt.label}</option>
                  ))}
                </select>
              </label>
            </div>
            <label className="block space-y-1">
              <span className="text-[11px] text-[var(--text-secondary)]">必须保留的对白 / 旁白原文</span>
              <textarea
                rows={2}
                value={values.dialogueText}
                onChange={(e) => onChange({ dialogueText: e.target.value })}
                placeholder="原文会按 H3 规范保留，没有可留空"
                className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs"
              />
            </label>
            <label className="block space-y-1">
              <span className="text-[11px] text-[var(--text-secondary)]">不可违背的限制与来源说明</span>
              <input
                type="text"
                value={values.styleConstraint}
                onChange={(e) => onChange({ styleConstraint: e.target.value })}
                placeholder="如：禁夸大词、保持自然光、Logo 留到后期"
                className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs"
              />
            </label>
            <label className="block space-y-1">
              <span className="text-[11px] text-[var(--text-secondary)]">素材 / 资料来源说明</span>
              <input
                type="text"
                value={values.sourceNotes}
                onChange={(e) => onChange({ sourceNotes: e.target.value })}
                placeholder="例如：自拍产品实图与官方品牌手册"
                className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs"
              />
            </label>
          </div>
        )}
      </div>

      {error && <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}

      <button
        type="submit"
        disabled={submitting}
        className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
      >
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>{submitting ? 'AI 导演编排并执行 H3 校验...' : '生成结构化导演分镜方案'}</span>
        <PointsCostBadge pricingKey="director" variant="on-accent" />
      </button>

      {history.length > 0 && (
        <div className="border-t border-[var(--border-subtle)] pt-3">
          <div className="mb-2 flex items-center gap-1.5 text-xs font-semibold text-[var(--text-secondary)]">
            <History className="h-3.5 w-3.5" />
            <span>已生成方案 ({history.length})</span>
          </div>
          <div className="max-h-40 space-y-1 overflow-y-auto">
            {history.map((item) => {
              const canDelete =
                item.script_kind !== 'template' &&
                (Boolean(item.workspace_id) || item.script_kind === 'generated' || !item.id.startsWith('tpl'));
              return (
                <div
                  key={item.id}
                  role="button"
                  tabIndex={0}
                  onClick={() => onSelectHistory(item)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      onSelectHistory(item);
                    }
                  }}
                  className={`flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs ${
                    selectedId === item.id
                      ? 'bg-[var(--accent-soft)] font-medium text-[var(--accent)]'
                      : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]'
                  }`}
                >
                  <span className="min-w-0 flex-1 truncate">{item.title}</span>
                  <div className="flex shrink-0 items-center gap-1.5">
                    <span className="font-mono text-[10px]">{item.segments?.length ?? 0}镜</span>
                    {canDelete && (
                      <InlineDeleteConfirm
                        compact
                        title="删除该分镜方案"
                        confirmLabel="删"
                        onConfirm={() => onDeleteHistory(item)}
                      />
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}
    </form>
  );
};
