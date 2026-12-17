import React, { useCallback, useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { BookMarked, Clapperboard, RefreshCw } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { CreatePackModal } from './CreatePackModal';
import { DirectorPacksSection } from './DirectorPacksSection';
import { MasterPromptsSection } from './MasterPromptsSection';
import { exportDirectorPackZip, fetchPromptLibraryData } from './packActions';
import { MODALITY_META, type DirectorPack, type MasterPromptItem, type PromptModality } from './types';

const PromptLibraryPage: React.FC = () => {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const activeAnchor = searchParams.get('tab') === 'master-prompts' ? 'master-prompts' : 'director-packs';

  const [packs, setPacks] = useState<DirectorPack[]>([]);
  const [prompts, setPrompts] = useState<MasterPromptItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [usingFallback, setUsingFallback] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [creating, setCreating] = useState(false);
  const [importing, setImporting] = useState(false);
  const [exportingId, setExportingId] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ tone: 'ok' | 'warn' | 'err'; text: string } | null>(null);

  const loadAll = useCallback(async () => {
    setLoading(true);
    const res = await fetchPromptLibraryData();
    setPacks(res.packs);
    setPrompts(res.prompts);
    setUsingFallback(res.usingFallback);
    setLoading(false);
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  useAuthRefresh(() => void loadAll());

  useEffect(() => {
    const tab = searchParams.get('tab');
    if (tab === 'director-packs' || tab === 'master-prompts') {
      document.getElementById(tab)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  }, [searchParams]);

  const jumpTo = (id: 'director-packs' | 'master-prompts') => {
    setSearchParams({ tab: id }, { replace: true });
    document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  };

  const handleCreatePack = async (payload: Omit<DirectorPack, 'id' | 'created_at' | 'updated_at'>) => {
    setCreating(true);
    try {
      const created = await api.post<DirectorPack>('/api/v1/prompt-library/packs', payload);
      if (!created?.id) throw new Error('服务端暂未返回完整导演包对象');
      setPacks((prev) => [created, ...prev]);
      setCreateOpen(false);
      setNotice({ tone: 'ok', text: `导演包「${created.name}」已保存。` });
    } catch (err) {
      const localPack: DirectorPack = { ...payload, id: `pack_local_${Date.now().toString(36)}` };
      setPacks((prev) => [localPack, ...prev]);
      setCreateOpen(false);
      setNotice({
        tone: 'warn',
        text: `${err instanceof Error ? err.message : '服务端暂未就绪'}，已暂存至本地会话列表。`,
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
      const imported = await api.post<DirectorPack>('/api/v1/prompt-library/packs/import', form);
      if (imported?.id) {
        setPacks((prev) => [imported, ...prev]);
        setNotice({ tone: 'ok', text: `已导入跨机导演包「${imported.name}」。` });
      } else {
        setNotice({ tone: 'warn', text: `已提交 ${file.name}，等待后端解析完成。` });
      }
    } catch (err) {
      setNotice({ tone: 'err', text: `导入 ${file.name} 失败：${err instanceof Error ? err.message : '请检查服务连接'}` });
    } finally {
      setImporting(false);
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
    try {
      window.sessionStorage.setItem('opc-selected-prompt', JSON.stringify(item));
    } catch {
      // 忽略存储限制
    }
    navigate(MODALITY_META[key].route, { state: { masterPrompt: item } });
  };

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="18 · PROMPT & DIRECTOR PACKS"
        title="提示词库"
        subtitle="垂直聚合导演包跨机资产与 80+ 多模态大师提示词库，支持一键送入全功能导演台、ZIP 导入导出与全链路复用。"
        badge={
          usingFallback ? (
            <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--status-warn-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--status-warn)]">
              含内置精选回退库
            </span>
          ) : undefined
        }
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
              <span>80+ 大师提示词库</span>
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
        onOpenCreate={() => setCreateOpen(true)}
        onImportZip={handleImportZip}
        onSendToDirector={handleSendToDirector}
        onExportZip={(p) => void handleExportZip(p)}
      />

      <MasterPromptsSection prompts={prompts} loading={loading} onUsePrompt={handleUsePrompt} />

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
