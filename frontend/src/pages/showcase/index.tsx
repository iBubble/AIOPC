import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Lock, RefreshCw } from 'lucide-react';
import { ImageLightboxModal, type LightboxImageItem } from '@/components/common/ImageLightboxModal';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuth } from '@/contexts/AuthContext';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { ApiError, api } from '@/lib/api';
import { downloadBlobWithAuth } from '@/pages/asset-lib/downloadUtils';
import { getShowcaseMeta, matchShowcaseKind } from './catalogMeta';
import { ShowcaseCard } from './ShowcaseCard';
import { ShowcaseDetailModal } from './ShowcaseDetailModal';
import { ShowcaseFilterBar } from './ShowcaseFilterBar';
import {
  appendTokenIfShowcase,
  type ShowcaseKindFilter,
  type ShowcaseManifest,
  type ShowcaseMediaFile,
  type ShowcaseWaveKey,
} from './types';

const ShowcasePage: React.FC = () => {
  const { user, openAuthModal } = useAuth();
  const [manifest, setManifest] = useState<ShowcaseManifest | null>(null);
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [needAuth, setNeedAuth] = useState(false);

  const [activeWave, setActiveWave] = useState<ShowcaseWaveKey>('all');
  const [activeKind, setActiveKind] = useState<ShowcaseKindFilter>('all');
  const [keyword, setKeyword] = useState('');

  const [detailFile, setDetailFile] = useState<{ file: ShowcaseMediaFile; title: string } | null>(null);
  const [lightboxIdx, setLightboxIdx] = useState<number | null>(null);

  const loadManifest = useCallback(async () => {
    setLoading(true);
    setErrorMsg(null);
    setNeedAuth(false);
    try {
      const res = await api.get<ShowcaseManifest>('/api/v1/showcase/manifest');
      setManifest(res);
    } catch (err) {
      setManifest(null);
      if (err instanceof ApiError && err.status === 401) {
        setNeedAuth(true);
      } else {
        setErrorMsg(err instanceof Error ? err.message : '加载 v2.0 成品验收展厅失败');
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadManifest();
  }, [loadManifest]);

  useAuthRefresh(() => {
    void loadManifest();
  });

  const filteredArtifacts = useMemo(() => {
    const items = manifest?.artifacts ?? [];
    const q = keyword.trim().toLowerCase();
    return items.filter((item) => {
      if (activeWave !== 'all' && item.wave !== activeWave) return false;
      if (!matchShowcaseKind(item, activeKind)) return false;
      if (!q) return true;
      const meta = getShowcaseMeta(item);
      const fileText = (item.media_files ?? []).map((f) => f.filename).join(' ');
      return `${meta.title} ${meta.moduleLabel} ${meta.highlight} ${item.id} ${item.endpoint ?? ''} ${fileText}`
        .toLowerCase()
        .includes(q);
    });
  }, [manifest, activeWave, activeKind, keyword]);

  const lightboxItems = useMemo<LightboxImageItem[]>(() => {
    const list: LightboxImageItem[] = [];
    for (const item of filteredArtifacts) {
      const meta = getShowcaseMeta(item);
      for (const f of item.media_files ?? []) {
        if (f.kind === 'image') {
          list.push({
            id: `${item.id}:${f.rel_path}`,
            url: appendTokenIfShowcase(f.url),
            title: `${meta.title} · ${f.filename}`,
            category: meta.moduleLabel,
            subtitle: meta.highlight,
            downloadName: f.filename,
          });
        }
      }
    }
    return list;
  }, [filteredArtifacts]);

  const handleOpenImage = (file: ShowcaseMediaFile) => {
    const idx = lightboxItems.findIndex((it) => it.id.endsWith(`:${file.rel_path}`));
    if (idx >= 0) setLightboxIdx(idx);
  };

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="v2.0 真实端到端成品验收"
        title="v2.0 成品验收展厅"
        subtitle="集中在线浏览、播放与下载 Wave A / Wave B / Wave C 全本地算力生成的 32 项真实端到端验证成品。"
        badge={
          <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--status-ok-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--status-ok)]">
            {manifest ? `${manifest.total_artifacts ?? manifest.artifacts.length} 项 / ${manifest.total_files ?? 48} 文件` : '全本地算力'}
          </span>
        }
        actions={
          <button
            type="button"
            onClick={() => void loadManifest()}
            className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            <span>刷新展厅</span>
          </button>
        }
      />

      {needAuth || !user ? (
        <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] py-16 text-center">
          <Lock className="h-9 w-9 text-[var(--accent)]" />
          <div className="text-sm font-semibold text-[var(--text-primary)]">请先登录后查看 32 项真实成品展厅</div>
          <p className="max-w-md text-xs text-[var(--text-muted)]">展厅接口受账号鉴权保护，登录后可直接在网页播放视频/音频、灯箱看高清大图并下载剪映工程与分析报告。</p>
          <button
            type="button"
            onClick={() => openAuthModal()}
            className="mt-1 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:opacity-90"
          >
            立即登录查看全部 32 项成品
          </button>
        </div>
      ) : errorMsg ? (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--status-err-soft)] px-4 py-3 text-xs text-[var(--status-err)]">
          {errorMsg}
        </div>
      ) : (
        <>
          <ShowcaseFilterBar
            waves={manifest?.waves ?? {}}
            activeWave={activeWave}
            activeKind={activeKind}
            keyword={keyword}
            matchedCount={filteredArtifacts.length}
            onWaveChange={setActiveWave}
            onKindChange={setActiveKind}
            onKeywordChange={setKeyword}
          />
          {loading ? (
            <div className="py-12 text-center text-xs text-[var(--text-muted)]">正在加载成品展厅清单...</div>
          ) : (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
              {filteredArtifacts.map((item) => (
                <ShowcaseCard
                  key={item.id}
                  item={item}
                  onPreviewFile={(file, title) => setDetailFile({ file, title })}
                  onPreviewImage={handleOpenImage}
                />
              ))}
            </div>
          )}
        </>
      )}

      <ShowcaseDetailModal file={detailFile?.file ?? null} title={detailFile?.title} onClose={() => setDetailFile(null)} />
      <ImageLightboxModal
        items={lightboxItems}
        index={lightboxIdx}
        onIndexChange={setLightboxIdx}
        onClose={() => setLightboxIdx(null)}
        onDownload={(item) => void downloadBlobWithAuth(`${item.url.split('?')[0]}?download=1`, item.downloadName || 'showcase.png')}
      />
    </div>
  );
};

export default ShowcasePage;
