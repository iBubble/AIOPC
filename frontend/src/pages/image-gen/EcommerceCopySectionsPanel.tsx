import React, { useState } from 'react';
import { ChevronDown, ChevronUp, ShieldCheck } from 'lucide-react';
import {
  ECOM_SECTION_TITLES,
  type EcommerceCopySection,
  type EcommerceOrganizedMeta,
} from './EcommerceConfig';

export interface EcommerceCopyFieldsLike {
  productName: string;
  coreSellingPoints: string;
  targetAudience: string;
  copyIntro: string;
  copyDetail: string;
  copySpecs: string;
}

/** 构造前端兜底 8 节原文绑定文案结构（与后端 8 节严格一致，防幻觉不补写未提供参数） */
export function buildGroundedCopySections(
  fields: EcommerceCopyFieldsLike,
  meta?: EcommerceOrganizedMeta | null,
): EcommerceCopySection[] {
  if (meta?.sections && meta.sections.length === 8) {
    return meta.sections;
  }
  const firstPoint = fields.coreSellingPoints
    .split(/[\n；;。]+/)
    .map((s) => s.trim())
    .find(Boolean);
  const bodyById: Record<string, string> = {
    hero: `${fields.productName.trim() || '未命名商品'}${firstPoint ? `\n${firstPoint}` : ''}`,
    'product-introduction': fields.copyIntro.trim(),
    'core-selling-points': fields.coreSellingPoints.trim(),
    'detailed-description': fields.copyDetail.trim(),
    specifications: fields.copySpecs.trim(),
    audience: fields.targetAudience.trim(),
    'visual-matrix': '使用本项目已生成的差异化主图与独立详情模块展示商品；商品外观以用户上传原图为唯一事实来源。',
    review: '发布前请人工复核商品名称、文字、规格、功效、认证、价格、包装清单和平台规则。',
  };
  return ECOM_SECTION_TITLES.map((sec) => ({
    id: sec.id,
    title: sec.title,
    body: bodyById[sec.id] ?? '',
    sourceBound: sec.sourceBound,
    reviewRequired: sec.reviewRequired || (sec.id === 'specifications' && !fields.copySpecs.trim()),
  }));
}

interface EcommerceCopySectionsPanelProps {
  fields: EcommerceCopyFieldsLike;
  meta: EcommerceOrganizedMeta | null;
}

/** 8 节防幻觉整理文案结构实时核验面板 */
export const EcommerceCopySectionsPanel: React.FC<EcommerceCopySectionsPanelProps> = ({ fields, meta }) => {
  const [expanded, setExpanded] = useState(true);
  const sections = buildGroundedCopySections(fields, meta);
  const filledCount = sections.filter((s) => s.body.trim().length > 0).length;

  return (
    <div className="mt-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3">
      <button
        type="button"
        onClick={() => setExpanded((v) => !v)}
        className="flex w-full items-center justify-between gap-2 text-left"
      >
        <div className="flex items-center gap-1.5">
          <ShieldCheck className="h-3.5 w-3.5 text-[var(--status-ok)]" />
          <span className="text-xs font-semibold text-[var(--text-primary)]">
            8 节防幻觉详情文案结构（已备 {filledCount}/8 节）
          </span>
          {meta?.engine && (
            <span className="rounded bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--accent)]">
              {meta.engine}
            </span>
          )}
        </div>
        {expanded ? <ChevronUp className="h-3.5 w-3.5 text-[var(--text-muted)]" /> : <ChevronDown className="h-3.5 w-3.5 text-[var(--text-muted)]" />}
      </button>

      {meta?.warnings && meta.warnings.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-1.5">
          {meta.warnings.map((w) => (
            <span
              key={w}
              className="rounded-md bg-[var(--status-warn-soft)] px-2 py-0.5 text-[10px] text-[var(--status-warn)]"
            >
              {w}
            </span>
          ))}
        </div>
      )}

      {expanded && (
        <div className="mt-2.5 grid grid-cols-1 gap-2 sm:grid-cols-2">
          {sections.map((sec, idx) => {
            const hasBody = sec.body.trim().length > 0;
            return (
              <div
                key={sec.id}
                className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5 text-[11px]"
              >
                <div className="flex items-center justify-between gap-1.5">
                  <span className="font-semibold text-[var(--text-primary)]">
                    0{idx + 1}. {sec.title}
                  </span>
                  <span
                    className={`rounded px-1.5 py-0.5 text-[9px] font-medium ${
                      sec.reviewRequired
                        ? 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
                        : hasBody
                          ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                          : 'bg-[var(--bg-input)] text-[var(--text-muted)]'
                    }`}
                  >
                    {sec.reviewRequired ? '需人工复核' : sec.sourceBound ? (hasBody ? '原文绑定' : '留空不虚构') : '结构约定'}
                  </span>
                </div>
                <p className="mt-1 line-clamp-3 whitespace-pre-wrap leading-relaxed text-[var(--text-secondary)]">
                  {hasBody ? sec.body : '尚未填写：超长图与详情将省略此栏，绝不自行补写。'}
                </p>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
