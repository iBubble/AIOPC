import React from 'react';
import { createPortal } from 'react-dom';
import { FolderOpen, X } from 'lucide-react';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { AssetLibraryPicker, type AssetLibraryPickerProps } from './AssetLibraryPicker';

interface AssetLibraryPickerModalProps extends AssetLibraryPickerProps {
  open: boolean;
  title?: string;
  onClose: () => void;
}

/** 弹窗版「从素材库选择」：内置缩略图、首帧封面与预览/播放弹窗，Esc 与遮罩点击关闭 */
export const AssetLibraryPickerModal: React.FC<AssetLibraryPickerModalProps> = ({
  open,
  title = '从素材库选择',
  onClose,
  onSelect,
  multiple,
  ...pickerProps
}) => {
  useEscapeKey(open, onClose);
  if (!open || typeof document === 'undefined') return null;

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-label={title}
      className="fixed inset-0 z-[68] flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-xs"
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card flex w-full max-w-2xl flex-col overflow-hidden rounded-2xl shadow-[var(--shadow-popover)]"
      >
        <div className="flex items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-4 py-3">
          <div className="flex min-w-0 items-center gap-2">
            <FolderOpen className="h-4 w-4 shrink-0 text-[var(--accent)]" />
            <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{title}</h3>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭素材库选择弹窗"
            className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="p-4">
          <AssetLibraryPicker
            {...pickerProps}
            multiple={multiple}
            maxHeightClass={pickerProps.maxHeightClass || 'max-h-[55vh]'}
            gridClassName={pickerProps.gridClassName || 'grid-cols-2 sm:grid-cols-3'}
            onSelect={
              !multiple && onSelect
                ? (asset) => {
                    onSelect(asset);
                    onClose();
                  }
                : onSelect
            }
          />
        </div>

        {multiple && (
          <div className="flex justify-end border-t border-[var(--border-subtle)] px-4 py-2.5">
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg bg-[var(--accent)] px-4 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              完成选择
            </button>
          </div>
        )}
      </div>
    </div>,
    document.body,
  );
};
