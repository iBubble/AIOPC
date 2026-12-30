import React, { useRef, useState } from 'react';
import { Check, FolderOpen, Loader2, PackagePlus, UploadCloud } from 'lucide-react';
import { AssetLibraryPickerModal } from '@/components/common/AssetLibraryPickerModal';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import type { MediaAsset } from '@/types/api';
import { ECOM_TIERS_V2, type EcommerceOrganizedMeta } from './EcommerceConfig';
import { EcommerceCopyBlock, type EcommerceCopyFields } from './EcommerceCopyBlock';
import type { EcommerceTemplate, EcommerceTierId } from './types';

interface EcommerceFormPanelProps {
  templates: EcommerceTemplate[];
  selectedTemplate: string;
  tier: EcommerceTierId;
  masterPreview: string;
  masterFilename: string;
  uploadingMaster: boolean;
  uploadProgress: number;
  copyFields: EcommerceCopyFields;
  organizedMeta?: EcommerceOrganizedMeta | null;
  organizing: boolean;
  submitting: boolean;
  errorMsg: string | null;
  onSelectTemplate: (id: string) => void;
  onSelectTier: (tier: EcommerceTierId) => void;
  onUploadMaster: (file: File) => void;
  onSelectMasterAsset?: (asset: MediaAsset) => void;
  onCopyChange: (patch: Partial<EcommerceCopyFields>) => void;
  onOrganizeCopy: () => void;
  onSubmit: () => void;
}

/** 电商制图配置面板：母图上传（≤20MB）、9 大平台模板、8 节防幻觉文案与 3 档位选择 */
export const EcommerceFormPanel: React.FC<EcommerceFormPanelProps> = ({
  templates,
  selectedTemplate,
  tier,
  masterPreview,
  masterFilename,
  uploadingMaster,
  uploadProgress,
  copyFields,
  organizedMeta,
  organizing,
  submitting,
  errorMsg,
  onSelectTemplate,
  onSelectTier,
  onUploadMaster,
  onSelectMasterAsset,
  onCopyChange,
  onOrganizeCopy,
  onSubmit,
}) => {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const [libraryOpen, setLibraryOpen] = useState(false);
  const activeTier = ECOM_TIERS_V2.find((t) => t.id === tier) ?? ECOM_TIERS_V2[1];
  const activePlat = templates.find((t) => t.id === selectedTemplate) ?? templates[0];

  return (
    <div className="studio-card space-y-5 rounded-2xl p-5">
      {/* 母图上传区 */}
      <div>
        <div className="mb-2 flex items-center justify-between gap-2">
          <span className="text-xs font-semibold text-[var(--text-primary)]">1. 上传商品母图（≤20MB）</span>
          <div className="flex items-center gap-2">
            {masterFilename && <span className="max-w-[140px] truncate font-mono text-[11px] text-[var(--text-muted)]">{masterFilename}</span>}
            {onSelectMasterAsset && (
              <button
                type="button"
                onClick={() => setLibraryOpen(true)}
                className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)] hover:border-[var(--accent-border)]"
              >
                <FolderOpen className="h-3 w-3" /> 从素材库选择
              </button>
            )}
          </div>
        </div>
        <input
          ref={inputRef}
          type="file"
          accept="image/png,image/jpeg,image/webp"
          className="hidden"
          onChange={(e) => {
            const f = e.target.files?.[0];
            if (f) onUploadMaster(f);
            e.target.value = '';
          }}
        />
        <div
          onClick={() => inputRef.current?.click()}
          onDragOver={(e) => e.preventDefault()}
          onDrop={(e) => {
            e.preventDefault();
            const f = e.dataTransfer.files?.[0];
            if (f) onUploadMaster(f);
          }}
          className="flex cursor-pointer items-center gap-4 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] p-3.5 transition-colors hover:border-[var(--accent)]"
        >
          {masterPreview ? (
            <img src={masterPreview} alt="商品母图" className="h-20 w-20 shrink-0 rounded-xl border border-[var(--border-subtle)] object-cover" />
          ) : (
            <div className="flex h-20 w-20 shrink-0 items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--accent)]">
              <UploadCloud className="h-6 w-6" />
            </div>
          )}
          <div className="min-w-0 flex-1">
            <p className="text-xs font-semibold text-[var(--text-primary)]">
              {uploadingMaster ? `正在上传母图 ${uploadProgress}%...` : masterPreview ? '点击或拖拽替换商品母图' : '点击或拖拽商品高清白底/实拍图'}
            </p>
            <p className="mt-1 text-[11px] text-[var(--text-muted)]">
              支持 PNG / JPG / WebP，单文件不超过 20MB，大于 10MB 自动启用断点分片上传。
            </p>
          </div>
        </div>
      </div>

      {/* 9 大平台视觉模板 */}
      <div>
        <div className="mb-2 text-xs font-semibold text-[var(--text-primary)]">
          2. 选择目标电商平台模板（{templates.length} 平台 · 含小红书）
        </div>
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
          {templates.map((tpl) => {
            const active = tpl.id === selectedTemplate;
            return (
              <button
                key={tpl.id}
                type="button"
                onClick={() => onSelectTemplate(tpl.id)}
                className={`rounded-xl border p-2.5 text-left transition-colors ${
                  active
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
                }`}
              >
                <div className="flex items-center justify-between gap-1">
                  <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{tpl.name}</span>
                  {active && <Check className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />}
                </div>
                <div className="mt-1 font-mono text-[10px] text-[var(--accent)]">{tpl.badge} · {tpl.ratio}</div>
                <p className="mt-1 line-clamp-2 text-[10px] leading-snug text-[var(--text-muted)]">{tpl.desc}</p>
              </button>
            );
          })}
        </div>
      </div>

      {/* 商品卖点与 8 节防幻觉文案 */}
      <div>
        <div className="mb-2 text-xs font-semibold text-[var(--text-primary)]">3. 商品卖点与详情文案</div>
        <EcommerceCopyBlock
          value={copyFields}
          organizing={organizing}
          organizedMeta={organizedMeta}
          onChange={onCopyChange}
          onOrganize={onOrganizeCopy}
        />
      </div>

      {/* 3 档位选择（11=3+3+3+2, 15=5+5+3+2, 25=9+9+5+2） */}
      <div>
        <div className="mb-2 text-xs font-semibold text-[var(--text-primary)]">4. 选择套图交付档位</div>
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
          {ECOM_TIERS_V2.map((t) => {
            const active = t.id === tier;
            return (
              <button
                key={t.id}
                type="button"
                onClick={() => onSelectTier(t.id)}
                className={`rounded-xl border p-3 text-left transition-colors ${
                  active
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
                }`}
              >
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold text-[var(--text-primary)]">{t.name}</span>
                  <span className="rounded-md bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[11px] font-bold text-[var(--accent)]">
                    {t.count} 张
                  </span>
                </div>
                <p className="mt-1 text-[10px] font-medium text-[var(--text-secondary)]">{t.breakdown}</p>
              </button>
            );
          })}
        </div>
      </div>

      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-[var(--text-muted)]">本次统一交付</span>
          <span className="font-semibold text-[var(--text-primary)]">
            {activePlat?.name ?? selectedTemplate} · {activeTier.name} · {activeTier.count} 张
          </span>
        </div>
        <div className="mt-1 font-mono text-[11px] text-[var(--text-secondary)]">
          主图 {activeTier.counts.main} · 详情 {activeTier.counts.detail} · 买家秀 {activeTier.counts.buyer_show} · 微信/小红书超长图 {activeTier.counts.long_poster}
        </div>
      </div>

      {errorMsg && <p className="text-xs text-[var(--status-err)]">{errorMsg}</p>}

      <button
        type="button"
        disabled={submitting || uploadingMaster || !copyFields.productName.trim()}
        onClick={onSubmit}
        className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
      >
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <PackagePlus className="h-4 w-4" />}
        <span>开始高品质整版出图（{activeTier.count} 张）</span>
        <PointsCostBadge
          pricingKey="ecommerce"
          quantity={activeTier.count}
          variant="on-accent"
        />
      </button>

      {onSelectMasterAsset && (
        <AssetLibraryPickerModal
          open={libraryOpen}
          title="从素材库选择商品母图"
          category="image"
          onClose={() => setLibraryOpen(false)}
          onSelect={onSelectMasterAsset}
        />
      )}
    </div>
  );
};
