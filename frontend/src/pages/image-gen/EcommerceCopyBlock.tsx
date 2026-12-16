import React from 'react';
import { Loader2, Sparkles } from 'lucide-react';

export interface EcommerceCopyFields {
  productName: string;
  coreSellingPoints: string;
  targetAudience: string;
  styleNotes: string;
  copyIntro: string;
  copyDetail: string;
  copySpecs: string;
}

interface EcommerceCopyBlockProps {
  value: EcommerceCopyFields;
  organizing: boolean;
  onChange: (patch: Partial<EcommerceCopyFields>) => void;
  onOrganize: () => void;
}

/** 电商制图商品信息与三段详情文案表单（配 AI 智能整理一键填充） */
export const EcommerceCopyBlock: React.FC<EcommerceCopyBlockProps> = ({
  value,
  organizing,
  onChange,
  onOrganize,
}) => (
  <div className="space-y-3">
    <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
      <label className="space-y-1 text-xs">
        <span className="font-medium text-[var(--text-secondary)]">产品名称 *</span>
        <input
          value={value.productName}
          onChange={(e) => onChange({ productName: e.target.value })}
          placeholder="如：云雾钛合金保温杯 480ml"
          className="studio-input w-full rounded-xl px-3 py-2 text-xs"
        />
      </label>
      <label className="space-y-1 text-xs">
        <span className="font-medium text-[var(--text-secondary)]">目标人群</span>
        <input
          value={value.targetAudience}
          onChange={(e) => onChange({ targetAudience: e.target.value })}
          placeholder="如：25-38岁都市白领与轻户外群体"
          className="studio-input w-full rounded-xl px-3 py-2 text-xs"
        />
      </label>
      <label className="space-y-1 text-xs">
        <span className="font-medium text-[var(--text-secondary)]">核心卖点</span>
        <input
          value={value.coreSellingPoints}
          onChange={(e) => onChange({ coreSellingPoints: e.target.value })}
          placeholder="如：纯钛抗菌保鲜、12小时锁温、185g超轻便携"
          className="studio-input w-full rounded-xl px-3 py-2 text-xs"
        />
      </label>
      <label className="space-y-1 text-xs">
        <span className="font-medium text-[var(--text-secondary)]">视觉风格备注</span>
        <input
          value={value.styleNotes}
          onChange={(e) => onChange({ styleNotes: e.target.value })}
          placeholder="如：北欧极简棚拍、高级莫兰迪灰背景、自然窗光"
          className="studio-input w-full rounded-xl px-3 py-2 text-xs"
        />
      </label>
    </div>

    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
      <div className="mb-2.5 flex items-center justify-between gap-2">
        <div>
          <h4 className="text-xs font-semibold text-[var(--text-primary)]">三段详情文案结构</h4>
          <p className="text-[11px] text-[var(--text-muted)]">产品介绍 · 详细说明 · 规格参数，用于套图自动排布</p>
        </div>
        <button
          type="button"
          disabled={organizing || (!value.productName.trim() && !value.coreSellingPoints.trim())}
          onClick={onOrganize}
          className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1.5 text-xs font-semibold text-[var(--accent)] hover:opacity-90 disabled:opacity-45"
        >
          {organizing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
          <span>AI 智能整理</span>
        </button>
      </div>

      <div className="space-y-2">
        <textarea
          rows={2}
          value={value.copyIntro}
          onChange={(e) => onChange({ copyIntro: e.target.value })}
          placeholder="1. 产品介绍：首屏核心钩子与定位描述..."
          className="studio-input w-full resize-none rounded-lg px-3 py-2 text-xs"
        />
        <textarea
          rows={2}
          value={value.copyDetail}
          onChange={(e) => onChange({ copyDetail: e.target.value })}
          placeholder="2. 详细说明：工艺材质、使用场景与差异化优势..."
          className="studio-input w-full resize-none rounded-lg px-3 py-2 text-xs"
        />
        <textarea
          rows={2}
          value={value.copySpecs}
          onChange={(e) => onChange({ copySpecs: e.target.value })}
          placeholder="3. 规格参数：尺寸 / 材质 / 重量 / 包装清单..."
          className="studio-input w-full resize-none rounded-lg px-3 py-2 text-xs"
        />
      </div>
    </div>
  </div>
);
