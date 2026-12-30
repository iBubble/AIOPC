import React from 'react';
import { Loader2, Sparkles } from 'lucide-react';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import type { EcommerceOrganizedMeta } from './EcommerceConfig';
import { EcommerceCopySectionsPanel } from './EcommerceCopySectionsPanel';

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
  organizedMeta?: EcommerceOrganizedMeta | null;
  onChange: (patch: Partial<EcommerceCopyFields>) => void;
  onOrganize: () => void;
}

/** 电商制图商品信息、三段详情文案与 8 节防幻觉整理结构 */
export const EcommerceCopyBlock: React.FC<EcommerceCopyBlockProps> = ({
  value,
  organizing,
  organizedMeta = null,
  onChange,
  onOrganize,
}) => {
  const fieldRows: Array<{
    key: 'copyIntro' | 'copyDetail' | 'copySpecs';
    label: string;
    hint: string;
    placeholder: string;
  }> = [
    { key: 'copyIntro', label: '产品介绍', hint: '定位、用途与核心价值', placeholder: '面向通勤与轻户外场景，也可留空后使用 AI 智能整理...' },
    { key: 'copyDetail', label: '详细说明', hint: '使用步骤、场景与注意事项', placeholder: '逐条填写真实卖点、材质工艺与使用方法；不确定请留空...' },
    { key: 'copySpecs', label: '规格参数', hint: '仅填写已确认尺寸/格式/清单', placeholder: '例如：容量 480ml；包装清单：主机、杯盖、说明书...' },
  ];

  return (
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
        <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h4 className="text-xs font-semibold text-[var(--text-primary)]">商品详情文案（三栏录入 · 八节交付）</h4>
            <p className="text-[11px] text-[var(--text-muted)]">仅依据真实资料整理，未提供的功效、认证与参数绝不虚构</p>
          </div>
          <button
            type="button"
            disabled={organizing || (!value.productName.trim() && !value.coreSellingPoints.trim())}
            onClick={onOrganize}
            className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1.5 text-xs font-semibold text-[var(--accent)] hover:opacity-90 disabled:opacity-45"
          >
            {organizing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
            <span>{organizedMeta ? '重新智能整理' : 'AI 智能整理'}</span>
            <PointsCostBadge pricingKey="ecommerce_copy" variant="pill" />
          </button>
        </div>

        <div className="space-y-2">
          {fieldRows.map((row) => {
            const filled = value[row.key].trim().length > 0;
            return (
              <div key={row.key} className="space-y-1">
                <div className="flex items-center justify-between text-[11px]">
                  <span className="font-medium text-[var(--text-primary)]">
                    {row.label} <span className="font-normal text-[var(--text-muted)]">· {row.hint}</span>
                  </span>
                  <span
                    className={`rounded px-1.5 py-0.5 text-[10px] ${
                      filled ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--bg-input)] text-[var(--text-muted)]'
                    }`}
                  >
                    {filled ? '已填写' : '待补充'}
                  </span>
                </div>
                <textarea
                  rows={2}
                  value={value[row.key]}
                  onChange={(e) => onChange({ [row.key]: e.target.value })}
                  placeholder={row.placeholder}
                  className="studio-input w-full resize-none rounded-lg px-3 py-2 text-xs"
                />
              </div>
            );
          })}
        </div>

        <p className="mt-2 text-[10px] text-[var(--text-muted)]">
          “待补充”只是编辑状态；输入框示例占位字不会写入成品或超长图。
        </p>

        <EcommerceCopySectionsPanel fields={value} meta={organizedMeta} />
      </div>
    </div>
  );
};
