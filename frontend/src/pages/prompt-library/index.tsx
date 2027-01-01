import React, { useCallback, useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { BookMarked, Clapperboard, RefreshCw, Sparkles } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import type { PromptCraftItem } from '@/lib/promptCraftApi';
import { CraftLibrarySection } from './CraftLibrarySection';
import { CreatePackModal } from './CreatePackModal';
import { DirectorPacksSection } from './DirectorPacksSection';
import { MasterPromptsSection } from './MasterPromptsSection';
import { deleteDirectorPack, exportDirectorPackZip, fetchPromptLibraryData } from './packActions';
import { MODALITY_META, type DirectorPack, type MasterPromptItem, type PromptModality } from './types';

const PromptLibraryPage: React.FC = () => {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const rawTab = searchParams.get('tab');
  const activeAnchor =
    rawTab === 'master-prompts' || rawTab === 'craft-library' ? rawTab : 'director-packs';

  const [packs, setPacks] = useState<DirectorPack[]>([]);
  const [prompts, setPrompts] = useState<MasterPromptItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [createOpen, setCreateOpen] = useState(false);
  const [creating, setCreating] = useState(false);
  const [importing, setImporting] = useState(false);
  const [exportingId, setExportingId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ tone: 'ok' | 'warn' | 'err'; text: string } | null>(null);

  const loadAll = useCallback(async () => {
    setLoading(true);
    const res = await fetchPromptLibraryData();
    setPacks(res.packs);
    setPrompts(res.prompts);
    if (res.error) setNotice({ tone: 'err', text: res.error });
    setLoading(false);
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  useAuthRefresh(() => void loadAll());

  useEffect(() => {
    const tab = searchParams.get('tab');
    if (tab === 'director-packs' || tab === 'master-prompts' || tab === 'craft-library') {
      document.getElementById(tab)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  }, [searchParams]);

  const jumpTo = (id: 'director-packs' | 'master-prompts' | 'craft-library') => {
    setSearchParams({ tab: id }, { replace: true });
    document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  };

  const handleCreatePack = async (payload: Omit<DirectorPack, 'id' | 'created_at' | 'updated_at'>) => {
    setCreating(true);
    try {
      const created = await api.post<Partial<DirectorPack>>('/api/v1/prompt-library/packs', payload);
      if (!created?.id) throw new Error('服务端未返回新建导演包 ID');
      const merged: DirectorPack = {
        ...payload,
        ...created,
        id: created.id,
        name: created.name || payload.name,
        description: created.description ?? payload.description,
        workflow_id: created.workflow_id || payload.workflow_id,
        segments: Array.isArray(created.segments) && created.segments.length > 0 ? created.segments : payload.segments,
        common_params: created.common_params ?? payload.common_params,
      };
      setPacks((prev) => [merged, ...prev.filter((p) => p.id !== merged.id)]);
      setCreateOpen(false);
      setNotice({ tone: 'ok', text: `导演包「${merged.name}」已保存。` });
    } catch (err) {
      setNotice({
        tone: 'err',
        text: `保存导演包失败：${err instanceof Error ? err.message : '请检查登录状态或稍后重试'}`,
      });
    } finally {
      setCreating(false);
    }
  };

  const handleImportZip = async (file: File) => {
    setImporting(true);
    try {
      const form = new FormData();
      form.append('file', file);
      const res = await api.post<
        DirectorPack | { pack?: DirectorPack; remapped_assets?: number; asset_id_map?: Record<string, string> }
      >('/api/v1/prompt-library/packs/import', form);
      const importedPack =
        res && typeof res === 'object' && 'pack' in res && res.pack ? res.pack : (res as DirectorPack);
      if (importedPack?.id) {
        const remappedCount =
          res && typeof res === 'object' && 'remapped_assets' in res && typeof res.remapped_assets === 'number'
            ? res.remapped_assets
            : res && typeof res === 'object' && 'asset_id_map' in res && res.asset_id_map
              ? Object.keys(res.asset_id_map).length
              : 0;
        setPacks((prev) => [importedPack, ...prev.filter((p) => p.id !== importedPack.id)]);
        setNotice({
          tone: 'ok',
          text: `已导入跨机导演包「${importedPack.name}」${remappedCount > 0 ? `（重映射 ${remappedCount} 个关联素材）` : ''}。`,
        });
      } else {
        await loadAll();
        setNotice({ tone: 'ok', text: `已导入 ${file.name} 并刷新导演包列表。` });
      }
    } catch (err) {
      setNotice({ tone: 'err', text: `导入 ${file.name} 失败：${err instanceof Error ? err.message : '请检查文件格式与服务连接'}` });
    } finally {
      setImporting(false);
    }
  };

  const handleDeletePack = async (pack: DirectorPack) => {
    setDeletingId(pack.id);
    try {
      await deleteDirectorPack(pack.id);
      setPacks((prev) => prev.filter((p) => p.id !== pack.id));
      setNotice({ tone: 'ok', text: `已删除导演包「${pack.name}」。` });
    } catch (err) {
      setNotice({ tone: 'err', text: err instanceof Error ? err.message : '删除导演包失败' });
    } finally {
      setDeletingId(null);
    }
  };

  const handleExportZip = async (pack: DirectorPack) => {
    setExportingId(pack.id);
    const res = await exportDirectorPackZip(pack);
    setNotice({ tone: res.tone, text: res.message });
    setExportingId(null);
  };

  const handleSendToDirector = (pack: DirectorPack) => {
    try {
      window.sessionStorage.setItem('opc-director-pack-payload', JSON.stringify(pack));
    } catch {
      // 忽略存储限制
    }
    navigate(`/video-gen?tab=director-console&pack=${encodeURIComponent(pack.id)}`, {
      state: { directorPack: pack },
    });
  };

  const handleUsePrompt = (item: MasterPromptItem) => {
    const key = (item.modality in MODALITY_META ? item.modality : 't2i') as Exclude<PromptModality, 'all'>;
    const payload: MasterPromptItem =
      key === 'music'
        ? {
            ...item,
            title: item.title,
            style: item.style || item.prompt_en || '',
            lyrics: item.lyrics || item.prompt_zh || '',
            duration_preset: item.duration_preset,
            prompt_en: item.prompt_en || item.style || '',
            prompt_zh: item.prompt_zh || item.lyrics || item.style || '',
          }
        : item;
    try {
      window.sessionStorage.setItem('opc-selected-prompt', JSON.stringify(payload));
    } catch {
      // 忽略存储限制
    }
    navigate(MODALITY_META[key].route, { state: { masterPrompt: payload } });
  };

  const handleSendCraftToStudio = (item: PromptCraftItem, route: string) => {
    const isDirectorConsole = route.includes('director-console');
    const isDirectorStoryboard = route.includes('director-storyboard');
    const payload = {
      id: item.id,
      domain: item.domain,
      modality: route.includes('image-gen') ? 't2i' : isDirectorConsole ? 'director' : 'video',
      title: item.title,
      category: item.category,
      prompt_zh: item.prompt_zh,
      prompt_en: item.prompt_en,
      negative_prompt: item.negative_prompt,
    };
    try {
      // 仅对依赖 sessionStorage 兜底的模块写入，防止污染导演台/导演分镜
      if (!isDirectorConsole && !isDirectorStoryboard) {
        window.sessionStorage.setItem('opc-selected-prompt', JSON.stringify(payload));
      } else {
        window.sessionStorage.removeItem('opc-selected-prompt');
      }
    } catch {
      // 忽略存储限制
    }
    navigate(route, {
      state: {
        tab: isDirectorConsole ? 'director-console' : isDirectorStoryboard ? 'director-desk' : undefined,
        masterPrompt: payload,
        craftItem: item,
        brief: item.prompt_zh || item.prompt_en,
        title: item.title,
      },
    });
  };

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="18 · PROMPT & DIRECTOR PACKS"
        title="提示词库"
        subtitle="垂直聚合导演包跨机资产、140+ 多模态大师提示词库及 845 条表演与运镜技法库，支持一键送入创作台与全链路复用。"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => jumpTo('director-packs')}
              className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium ${
                activeAnchor === 'director-packs'
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
              }`}
            >
              <Clapperboard className="h-3.5 w-3.5" />
              <span>导演包管理</span>
            </button>
            <button
              type="button"
              onClick={() => jumpTo('master-prompts')}
              className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium ${
                activeAnchor === 'master-prompts'
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
              }`}
            >
              <BookMarked className="h-3.5 w-3.5" />
              <span>大师提示词库 ({prompts.length || 143})</span>
            </button>
            <button
              type="button"
              onClick={() => jumpTo('craft-library')}
              className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium ${
                activeAnchor === 'craft-library'
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
              }`}
            >
              <Sparkles className="h-3.5 w-3.5" />
              <span>表演与运镜技法库</span>
            </button>
            <button
              type="button"
              onClick={() => void loadAll()}
              aria-label="刷新提示词库"
              className="inline-flex items-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs text-[var(--text-primary)]"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            </button>
          </div>
        }
      />

      {notice && (
        <div
          className={`flex items-center justify-between rounded-xl border border-[var(--border-subtle)] px-4 py-2.5 text-xs ${
            notice.tone === 'ok'
              ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
              : notice.tone === 'warn'
                ? 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
                : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'
          }`}
        >
          <span>{notice.text}</span>
          <button type="button" onClick={() => setNotice(null)} className="ml-4 underline">
            关闭
          </button>
        </div>
      )}

      <DirectorPacksSection
        packs={packs}
        loading={loading}
        importing={importing}
        exportingId={exportingId}
        deletingId={deletingId}
        onOpenCreate={() => setCreateOpen(true)}
        onImportZip={handleImportZip}
        onSendToDirector={handleSendToDirector}
        onExportZip={(p) => void handleExportZip(p)}
        onDeletePack={(p) => void handleDeletePack(p)}
      />

      <MasterPromptsSection prompts={prompts} loading={loading} onUsePrompt={handleUsePrompt} />

      <CraftLibrarySection onSendToStudio={handleSendCraftToStudio} />

      <CreatePackModal
        open={createOpen}
        submitting={creating}
        onClose={() => setCreateOpen(false)}
        onSubmit={handleCreatePack}
      />
    </div>
  );
};

export default PromptLibraryPage;
