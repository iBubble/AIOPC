import React, { useRef, useState } from 'react';
import { FolderArchive, Plus, Search, UploadCloud } from 'lucide-react';
import { DirectorPackCard } from './DirectorPackCard';
import type { DirectorPack } from './types';

interface DirectorPacksSectionProps {
  packs: DirectorPack[];
  loading: boolean;
  importing: boolean;
  exportingId: string | null;
  deletingId: string | null;
  onOpenCreate: () => void;
  onImportZip: (file: File) => Promise<void>;
  onSendToDirector: (pack: DirectorPack) => void;
  onExportZip: (pack: DirectorPack) => void;
  onDeletePack: (pack: DirectorPack) => void;
}

export const DirectorPacksSection: React.FC<DirectorPacksSectionProps> = ({
  packs,
  loading,
  importing,
  exportingId,
  deletingId,
  onOpenCreate,
  onImportZip,
  onSendToDirector,
  onExportZip,
  onDeletePack,
}) => {
  const [search, setSearch] = useState('');
  const [dragOver, setDragOver] = useState(false);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const visiblePacks = packs.filter((p) => {
    const q = search.trim().toLowerCase();
    if (!q) return true;
    return `${p.name} ${p.description ?? ''} ${p.workflow_id}`.toLowerCase().includes(q);
  });

  const handleFiles = (files: FileList | null) => {
    const file = files?.[0];
    if (file) void onImportZip(file);
  };

  return (
    <section id="director-packs" className="space-y-4 scroll-mt-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h2 className="text-base font-semibold text-[var(--text-primary)]">
            导演包管理
            <span className="ml-2 font-mono text-xs font-normal text-[var(--text-muted)]">
              ({packs.length})
            </span>
          </h2>
          <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
            沉淀可跨机迁移的导演工作流与分段配置，一键直达全功能导演台复用。
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="relative w-56">
            <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="搜索导演包名称或工作流..."
              className="studio-input w-full rounded-lg py-1.5 pr-3 pl-8 text-xs"
            />
          </div>
          <button
            type="button"
            onClick={onOpenCreate}
            className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3.5 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>新建保存导演包</span>
          </button>
        </div>
      </div>

      {/* 导演包 ZIP 拖拽导入区 */}
      <div
        onDragOver={(e) => {
          e.preventDefault();
          setDragOver(true);
        }}
        onDragLeave={() => setDragOver(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDragOver(false);
          handleFiles(e.dataTransfer.files);
        }}
        onClick={() => fileInputRef.current?.click()}
        role="button"
        tabIndex={0}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            fileInputRef.current?.click();
          }
        }}
        className={`flex cursor-pointer flex-col items-center justify-center rounded-2xl border border-dashed px-5 py-5 text-center transition-colors ${
          dragOver
            ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
            : 'border-[var(--border-strong)] bg-[var(--bg-elevated)] hover:border-[var(--accent)] hover:bg-[var(--bg-hover)]'
        }`}
      >
        <input
          ref={fileInputRef}
          type="file"
          accept=".zip,application/zip"
          className="hidden"
          onChange={(e) => {
            handleFiles(e.target.files);
            e.target.value = '';
          }}
        />
        <div className="flex items-center gap-2 text-xs font-medium text-[var(--text-primary)]">
          <UploadCloud className="h-4 w-4 text-[var(--accent)]" />
          <span>{importing ? '正在上传并解析导演包 ZIP...' : '拖拽导演包 .zip 文件至此，或点击选择文件导入跨机迁移包'}</span>
        </div>
        <p className="mt-1 text-[11px] text-[var(--text-muted)]">
          对接 POST /api/v1/prompt-library/packs/import · 自动还原工作流参数、分镜脚本与关联素材引用
        </p>
      </div>

      {loading ? (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {[1, 2].map((i) => (
            <div key={i} className="studio-card h-44 animate-pulse rounded-2xl p-4" />
          ))}
        </div>
      ) : visiblePacks.length === 0 ? (
        <div className="studio-card flex flex-col items-center rounded-2xl py-10 text-center">
          <FolderArchive className="h-7 w-7 text-[var(--text-muted)]" />
          <p className="mt-2 text-xs font-medium text-[var(--text-primary)]">暂无匹配的导演包</p>
          <p className="mt-1 text-[11px] text-[var(--text-muted)]">点击右上角新建导演包或拖入跨机迁移 ZIP 压缩包。</p>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {visiblePacks.map((pack) => (
            <DirectorPackCard
              key={pack.id}
              pack={pack}
              exportingId={exportingId}
              deletingId={deletingId}
              onSendToDirector={onSendToDirector}
              onExportZip={onExportZip}
              onDeletePack={onDeletePack}
            />
          ))}
        </div>
      )}
    </section>
  );
};
