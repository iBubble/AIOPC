import React from 'react';
import { ArrowRight, Check, CheckCircle2, ShieldAlert, Wrench } from 'lucide-react';
import { AtMentionComposer, type UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import type { MentionOption } from '@/types/api';
import type { H3StructuredFields, H3ValidationReport, H3WriteMode, LongWriteSegment } from './types';

interface AiWriteResultPanelProps {
  mode: 'single' | 'long';
  h3Mode: H3WriteMode;
  singleResult: string;
  alignmentLine?: string;
  structuredH3?: H3StructuredFields | null;
  validationReport?: H3ValidationReport | null;
  longSegments: LongWriteSegment[];
  mentionOptions: MentionOption[];
  uploadedMedia?: UploadedMediaSlotItem[];
  onSingleChange: (v: string) => void;
  onLongSegmentChange: (idx: number, prompt: string) => void;
  onApplySingle: () => void;
  onSendLong: () => void;
}

const STRUCTURED_LABELS: Array<[keyof H3StructuredFields, string]> = [
  ['subject_definitions', 'subject_definitions（主体与素材定义）'],
  ['summary', 'summary（任务类型与核心摘要）'],
  ['retention_analysis', 'retention_analysis（留存锚点）'],
  ['detailed_description', 'detailed_description（分镜主描述）'],
  ['integrated_multimodal_description', 'integrated_multimodal_description（分镜音画描述）'],
  ['overall_soundscape', 'overall_soundscape（环境与物理音效）'],
  ['non_diegetic_music', 'non_diegetic_music（配乐）'],
];

/** AI 写作结构化字段、H3 修复校验徽标与单/长段编辑回填区 */
export const AiWriteResultPanel: React.FC<AiWriteResultPanelProps> = ({
  mode,
  h3Mode,
  singleResult,
  alignmentLine,
  structuredH3,
  validationReport,
  longSegments,
  mentionOptions,
  uploadedMedia,
  onSingleChange,
  onLongSegmentChange,
  onApplySingle,
  onSendLong,
}) => {
  const renderReportBadges = (report?: H3ValidationReport | null) => {
    if (!report) return null;
    const notes = [...(report.repair_notes ?? []), ...(report.warnings ?? []), ...(report.errors ?? [])].filter(Boolean);
    return (
      <div className="space-y-1.5">
        <div className="flex flex-wrap items-center gap-1.5 text-[10px]">
          <span
            className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 font-medium ${
              report.valid !== false
                ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
            }`}
          >
            {report.valid !== false ? <CheckCircle2 className="h-3 w-3" /> : <ShieldAlert className="h-3 w-3" />}
            <span>{report.valid !== false ? '官方 H3 字段校验通过' : '存在格式告警'}</span>
          </span>
          {typeof report.shot_count === 'number' && report.shot_count > 0 && (
            <span className="rounded-full bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[var(--text-secondary)]">
              {report.shot_count} 镜{typeof report.duration_sec === 'number' ? ` · ${report.duration_sec}s` : ''}
            </span>
          )}
          {report.repaired && (
            <span className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]">
              <Wrench className="h-3 w-3" />
              <span>已自动自修{report.repair_attempts ? ` (${report.repair_attempts}轮)` : ''}</span>
            </span>
          )}
        </div>
        {notes.length > 0 && (
          <ul className="space-y-0.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px] text-[var(--text-secondary)]">
            {notes.map((n, i) => (
              <li key={i}>• {n}</li>
            ))}
          </ul>
        )}
      </div>
    );
  };

  if (mode === 'single' && singleResult) {
    const entries = STRUCTURED_LABELS.filter(([k]) => Boolean(structuredH3?.[k]));
    return (
      <div className="space-y-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
        <div className="flex items-center justify-between text-[11px]">
          <span className="font-semibold text-[var(--text-primary)]">官方 MiniMax-H3 结构化输出 ({h3Mode.toUpperCase()})</span>
        </div>
        {renderReportBadges(validationReport)}
        {alignmentLine && (
          <div className="rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1.5 font-mono text-[11px] text-[var(--text-primary)]">
            {alignmentLine}
          </div>
        )}
        {entries.length > 0 && (
          <details className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5">
            <summary className="cursor-pointer text-[11px] font-semibold text-[var(--accent)]">
              查看官方结构化字段（{entries.length} 段）
            </summary>
            <div className="mt-2 space-y-2">
              {entries.map(([key, label]) => (
                <div key={key} className="space-y-0.5 text-[11px]">
                  <div className="font-mono font-semibold text-[var(--text-muted)]">{label}</div>
                  <p className="whitespace-pre-wrap text-[var(--text-primary)]">{structuredH3?.[key]}</p>
                </div>
              ))}
            </div>
          </details>
        )}
        <AtMentionComposer
          rows={6}
          value={singleResult}
          options={mentionOptions}
          uploadedMedia={uploadedMedia}
          onChange={onSingleChange}
          placeholder="可直接微调完整 H3 提示词..."
        />
        <button
          type="button"
          onClick={onApplySingle}
          className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)]"
        >
          <Check className="h-3.5 w-3.5" />
          <span>使用此方案并回填</span>
        </button>
      </div>
    );
  }

  if (mode === 'long' && longSegments.length > 0) {
    return (
      <div className="space-y-3">
        {longSegments.map((seg, i) => (
          <div key={i} className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
            <div className="flex items-center justify-between font-mono text-[11px] text-[var(--accent)]">
              <span>第 {seg.index || i + 1} 段 · {seg.shot_size || h3Mode.toUpperCase()}</span>
              <span>{seg.duration_s}s</span>
            </div>
            {renderReportBadges(seg.validation_report)}
            <AtMentionComposer
              rows={4}
              value={seg.prompt}
              options={mentionOptions}
              uploadedMedia={uploadedMedia}
              onChange={(v) => onLongSegmentChange(i, v)}
            />
          </div>
        ))}
        <button
          type="button"
          onClick={onSendLong}
          className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl bg-[var(--status-ok)] py-2.5 text-xs font-semibold text-[var(--accent-fg)]"
        >
          <span>整组送入全功能导演台 ({longSegments.length} 段)</span>
          <ArrowRight className="h-4 w-4" />
        </button>
      </div>
    );
  }

  return null;
};
