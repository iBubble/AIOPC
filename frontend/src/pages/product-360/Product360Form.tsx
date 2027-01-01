import React, { useRef, useState } from 'react';
import { FolderOpen, Loader2, Orbit, UploadCloud } from 'lucide-react';
import { AssetLibraryPickerModal } from '@/components/common/AssetLibraryPickerModal';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import type { MediaAsset } from '@/types/api';
import {
  ORBIT_DIRECTIONS,
  ORBIT_LIGHTING_OPTIONS,
  ORBIT_RESOLUTIONS,
  ORBIT_SPEEDS,
  ORBIT_STEP_OPTIONS,
} from './constants';
import type { Product360FormState } from './types';

interface Product360FormProps {
  form: Product360FormState;
  uploading: boolean;
  submitting: boolean;
  errorMsg: string | null;
  onUploadFile: (file: File) => void;
  onSelectAsset?: (asset: MediaAsset) => void;
  onChange: (patch: Partial<Product360FormState>) => void;
  onSubmit: () => void;
}

/** 360度商品展示左侧配置台：单图拖拽上传 + 自动正方形补白去透明预览 + 步数/分辨率/环绕控制 */
export const Product360Form: React.FC<Product360FormProps> = ({
  form,
  uploading,
  submitting,
  errorMsg,
  onUploadFile,
  onSelectAsset,
  onChange,
  onSubmit,
}) => {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const [libraryOpen, setLibraryOpen] = useState(false);
  const needsPad =
    form.naturalWidth > 0 && form.naturalHeight > 0 && form.naturalWidth !== form.naturalHeight;

  return (
    <div className="studio-card space-y-5 rounded-2xl p-5">
      {/* 商品单图上传与正方形补白预览 */}
      <div>
        <div className="mb-2 flex items-center justify-between gap-2 text-xs">
          <span className="font-semibold text-[var(--text-primary)]">1. 上传单商品图（自动去背与展台居中构图）</span>
          <div className="flex items-center gap-2">
            {form.naturalWidth > 0 && (
              <span className="font-mono text-[11px] text-[var(--text-muted)]">
                原图 {form.naturalWidth}×{form.naturalHeight}
              </span>
            )}
            {onSelectAsset && (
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
            if (f) onUploadFile(f);
            e.target.value = '';
          }}
        />
        <div
          onClick={() => inputRef.current?.click()}
          onDragOver={(e) => e.preventDefault()}
          onDrop={(e) => {
            e.preventDefault();
            const f = e.dataTransfer.files?.[0];
            if (f) onUploadFile(f);
          }}
          className="flex cursor-pointer flex-col items-center gap-4 rounded-2xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] p-4 transition-colors hover:border-[var(--accent)] sm:flex-row"
        >
          {form.previewUrl ? (
            <div className="relative flex h-28 w-28 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2">
              <img src={form.previewUrl} alt={form.filename || '商品图'} className="max-h-full max-w-full object-contain" />
              <span className="absolute bottom-1 right-1 rounded bg-[var(--bg-overlay)] px-1 font-mono text-[9px] text-[var(--accent-fg)]">
                1:1 补白
              </span>
            </div>
          ) : (
            <div className="flex h-28 w-28 shrink-0 flex-col items-center justify-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--accent)]">
              <UploadCloud className="h-6 w-6" />
              <span className="font-mono text-[10px]">1:1 居中预览</span>
            </div>
          )}
          <div className="min-w-0 flex-1 text-center sm:text-left">
            <p className="text-xs font-semibold text-[var(--text-primary)]">
              {uploading ? '正在上传商品原图...' : form.filename || '点击或拖拽商品高清正面图'}
            </p>
            <p className="mt-1 text-[11px] leading-relaxed text-[var(--text-secondary)]">
              服务端将自动执行智能去背抠图（兼容透明底与深色实拍背景）、合成所选展台背景并保留居中安全区，确保 360° 水平匀速环绕不倾斜、不裁边。
            </p>
            {needsPad && (
              <span className="mt-1.5 inline-block rounded-md bg-[var(--status-ok-soft)] px-2 py-0.5 text-[10px] font-medium text-[var(--status-ok)]">
                已检测到非方形原图，生成时将自动居中补白为 1:1 画布
              </span>
            )}
          </div>
        </div>
      </div>

      {/* 主体描述 */}
      <label className="block space-y-1.5 text-xs">
        <span className="font-semibold text-[var(--text-primary)]">2. 商品主体与材质描述</span>
        <textarea
          rows={2}
          value={form.subjectDesc}
          onChange={(e) => onChange({ subjectDesc: e.target.value })}
          placeholder="例如：磨砂陶瓷手冲咖啡壶，哑光金属壶嘴与胡桃木手柄，旋转时保持LOGO与表面高光自然连续..."
          className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed"
        />
      </label>

      {/* 背景光影 */}
      <div>
        <div className="mb-2 text-xs font-semibold text-[var(--text-primary)]">3. 背景与展台光影</div>
        <div className="grid grid-cols-2 gap-2">
          {ORBIT_LIGHTING_OPTIONS.map((opt) => (
            <button
              key={opt.id}
              type="button"
              onClick={() => onChange({ lighting: opt.id })}
              className={`rounded-xl border p-2.5 text-left transition-colors ${
                form.lighting === opt.id
                  ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
              }`}
            >
              <div className="text-xs font-semibold text-[var(--text-primary)]">{opt.label}</div>
              <div className="mt-0.5 text-[10px] text-[var(--text-muted)]">{opt.desc}</div>
            </button>
          ))}
        </div>
      </div>

      {/* 步数档位与分辨率 */}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <div className="mb-1.5 text-xs font-semibold text-[var(--text-primary)]">4. 采样步数档位</div>
          <div className="grid grid-cols-3 gap-1.5">
            {ORBIT_STEP_OPTIONS.map((s) => (
              <button
                key={s.value}
                type="button"
                onClick={() => onChange({ steps: s.value })}
                className={`rounded-xl border px-2 py-2 text-center ${
                  form.steps === s.value
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                }`}
              >
                <div className="font-mono text-xs font-bold">{s.label}</div>
                <div className="mt-0.5 text-[10px] opacity-80">{s.badge}</div>
              </button>
            ))}
          </div>
        </div>
        <div>
          <div className="mb-1.5 text-xs font-semibold text-[var(--text-primary)]">5. 输出分辨率</div>
          <div className="grid grid-cols-2 gap-1.5">
            {ORBIT_RESOLUTIONS.map((r) => (
              <button
                key={r.value}
                type="button"
                onClick={() => onChange({ resolution: r.value })}
                className={`rounded-xl border px-2.5 py-2 text-left ${
                  form.resolution === r.value
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                }`}
              >
                <div className="font-mono text-xs font-bold">{r.label}</div>
                <div className="mt-0.5 text-[10px] opacity-80">{r.desc}</div>
              </button>
            ))}
          </div>
        </div>
      </div>

      {/* 旋转方向与速度 */}
      <div className="grid grid-cols-2 gap-2.5 text-xs">
        <label className="space-y-1">
          <span className="font-semibold text-[var(--text-primary)]">旋转方向</span>
          <select
            value={form.direction}
            onChange={(e) => onChange({ direction: e.target.value as Product360FormState['direction'] })}
            className="studio-input w-full rounded-xl px-3 py-2 text-xs"
          >
            {ORBIT_DIRECTIONS.map((d) => <option key={d.value} value={d.value}>{d.label}</option>)}
          </select>
        </label>
        <label className="space-y-1">
          <span className="font-semibold text-[var(--text-primary)]">环绕速度</span>
          <select
            value={form.speed}
            onChange={(e) => onChange({ speed: e.target.value as Product360FormState['speed'] })}
            className="studio-input w-full rounded-xl px-3 py-2 text-xs"
          >
            {ORBIT_SPEEDS.map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
          </select>
        </label>
      </div>

      {errorMsg && <p className="text-xs text-[var(--status-err)]">{errorMsg}</p>}

      <button
        type="button"
        disabled={submitting || uploading || (!form.assetId && !form.previewUrl)}
        onClick={onSubmit}
        className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-sm font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
      >
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Orbit className="h-4 w-4" />}
        <span>生成 360° 环绕展示短片</span>
        <PointsCostBadge pricingKey="orbit_360" variant="on-accent" />
      </button>

      {onSelectAsset && (
        <AssetLibraryPickerModal
          open={libraryOpen}
          title="从素材库选择商品正面图"
          category="image"
          selectedId={form.assetId || null}
          onClose={() => setLibraryOpen(false)}
          onSelect={onSelectAsset}
        />
      )}
    </div>
  );
};
