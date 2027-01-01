import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { Loader2, Mic2, Plus, RefreshCw, Search, Sliders } from 'lucide-react';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import {
  countVoicesByCategory,
  filterVoicesByCategory,
  getVoiceLangBucket,
  isVoiceFemale,
  isVoiceMale,
  normalizeVoiceCatalog,
  type CatalogVoiceItem,
  type VoiceLangBucket,
  type VoiceLibraryCategory,
} from '@/lib/voiceCatalog';
import { VoiceCardItem } from './VoiceCardItem';
import { VoiceQuickCloneModal } from './VoiceQuickCloneModal';

interface VoiceLibraryViewProps {
  onMutated?: () => void;
}

const SHARED_ORIGIN_FILTERS = [
  { id: 'all', label: '全部共享' },
  { id: 'external_shared', label: '外部精选' },
  { id: 'workspace_clone', label: '我的克隆' },
  { id: 'volc_v3', label: '火山 V3' },
] as const;

/** 素材库 → 音色库视图：严格划分为「共享音色库」与「系统预置」两大分类，同步数字人与音乐创作 */
export const VoiceLibraryView: React.FC<VoiceLibraryViewProps> = ({ onMutated }) => {
  const [searchParams, setSearchParams] = useSearchParams();
  const initialCat = searchParams.get('voice_cat') === 'system' ? 'system' : 'shared';
  const [category, setCategory] = useState<VoiceLibraryCategory>(initialCat);
  const [originFilter, setOriginFilter] = useState<string>('all');
  const [genderFilter, setGenderFilter] = useState<'all' | 'female' | 'male'>('all');
  const [langBucket, setLangBucket] = useState<VoiceLangBucket>('all');
  const [keyword, setKeyword] = useState('');
  const [voices, setVoices] = useState<CatalogVoiceItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [cloneOpen, setCloneOpen] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    const paramCat = searchParams.get('voice_cat');
    if (paramCat === 'shared' || paramCat === 'system') {
      setCategory(paramCat);
    }
  }, [searchParams]);

  const loadVoices = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.get<unknown>('/api/v1/voices');
      setVoices(normalizeVoiceCatalog(res));
    } catch {
      setVoices([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void loadVoices(); }, [loadVoices]);
  useAuthRefresh(() => void loadVoices());

  const counts = useMemo(() => countVoicesByCategory(voices), [voices]);

  const filtered = useMemo(() => {
    const byCat = filterVoicesByCategory(voices, category);
    const q = keyword.trim().toLowerCase();
    return byCat.filter((v) => {
      if (category === 'shared' && originFilter !== 'all' && v.origin !== originFilter) return false;
      if (langBucket !== 'all' && getVoiceLangBucket(v) !== langBucket) return false;
      if (genderFilter === 'female' && !isVoiceFemale(v)) return false;
      if (genderFilter === 'male' && !isVoiceMale(v)) return false;
      if (!q) return true;
      return `${v.name} ${v.dialect} ${v.language} ${v.style_tag || ''} ${v.origin_label} ${v.provider_label || ''} ${v.description || ''}`
        .toLowerCase()
        .includes(q);
    });
  }, [voices, category, originFilter, langBucket, genderFilter, keyword]);

  const switchCategory = (next: VoiceLibraryCategory) => {
    setCategory(next);
    setOriginFilter('all');
    const nextParams = new URLSearchParams(searchParams);
    nextParams.set('tab', 'voices');
    nextParams.set('voice_cat', next);
    setSearchParams(nextParams, { replace: true });
  };

  const handleDelete = async (voice: CatalogVoiceItem) => {
    if (!voice.deletable) return;
    setDeletingId(voice.id);
    setNotice(null);
    try {
      await api.delete(`/api/v1/voices/${encodeURIComponent(voice.id)}`);
      setNotice(`已删除音色「${voice.name}」，数字人与音乐创作已同步更新。`);
      await loadVoices();
      onMutated?.();
    } finally {
      setDeletingId(null);
    }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-col gap-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2">
            {([
              ['shared', `共享音色库 (${counts.shared})`],
              ['system', `系统预置 (${counts.system})`],
            ] as const).map(([catId, catLabel]) => (
              <button
                key={catId}
                type="button"
                onClick={() => switchCategory(catId)}
                className={`inline-flex items-center gap-1.5 rounded-xl border px-3.5 py-2 text-xs font-semibold transition-colors ${
                  category === catId
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                <Mic2 className="h-3.5 w-3.5" />
                <span>{catLabel}</span>
              </button>
            ))}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Link
              to="/voice-lab"
              className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            >
              <Sliders className="h-3.5 w-3.5" /> 语音实验室
            </Link>
            <button
              type="button"
              onClick={() => setCloneOpen(true)}
              className="inline-flex items-center gap-1 rounded-xl bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <Plus className="h-3.5 w-3.5" /> 克隆音色入共享库
            </button>
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2.5 border-t border-[var(--border-subtle)] pt-3">
          <div className="flex flex-wrap items-center gap-1.5">
            {category === 'shared' &&
              SHARED_ORIGIN_FILTERS.map((f) => (
                <button
                  key={f.id}
                  type="button"
                  onClick={() => setOriginFilter(f.id)}
                  className={`rounded-full border px-2.5 py-1 text-[11px] font-medium ${
                    originFilter === f.id
                      ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                  }`}
                >
                  {f.label}
                </button>
              ))}
            {(['all', 'female', 'male'] as const).map((g) => (
              <button
                key={g}
                type="button"
                onClick={() => setGenderFilter(g)}
                className={`rounded-full border px-2.5 py-1 text-[11px] font-medium ${
                  genderFilter === g
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                }`}
              >
                {g === 'all' ? '全部性别' : g === 'female' ? '女声' : '男声'}
              </button>
            ))}
            {(
              [
                ['all', '全语种'],
                ['zh', '中文'],
                ['en', '英语'],
                ['ja_ko', '日韩'],
                ['global', '全球多语'],
              ] as const
            ).map(([lid, llabel]) => (
              <button
                key={lid}
                type="button"
                onClick={() => setLangBucket(lid)}
                className={`rounded-full border px-2.5 py-1 text-[11px] font-medium ${
                  langBucket === lid
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                }`}
              >
                {llabel}
              </button>
            ))}
            <span className="ml-1 text-[11px] text-[var(--text-muted)]">共 {filtered.length} 个音色</span>
          </div>
          <div className="flex items-center gap-2">
            <div className="relative w-56">
              <Search className="pointer-events-none absolute top-2 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
              <input
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
                placeholder="搜索音色名、方言或场景..."
                className="studio-input w-full rounded-xl py-1.5 pr-3 pl-8 text-xs"
              />
            </div>
            <button
              type="button"
              onClick={() => void loadVoices()}
              title="刷新音色库"
              className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2 text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            </button>
          </div>
        </div>
      </div>

      {notice && (
        <div className="rounded-xl bg-[var(--status-ok-soft)] px-3.5 py-2 text-xs text-[var(--status-ok)]">{notice}</div>
      )}

      {loading && voices.length === 0 ? (
        <div className="studio-card flex items-center justify-center rounded-2xl py-16 text-xs text-[var(--text-muted)]">
          <Loader2 className="mr-2 h-4 w-4 animate-spin text-[var(--accent)]" /> 加载音色库...
        </div>
      ) : filtered.length === 0 ? (
        <div className="studio-card rounded-2xl py-14 text-center text-xs text-[var(--text-muted)]">
          当前筛选条件下暂无音色，可调整筛选项或点击右上角「克隆音色入共享库」添加。
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-3">
          {filtered.map((voice) => (
            <VoiceCardItem key={voice.id} voice={voice} deleting={deletingId === voice.id} onDelete={handleDelete} />
          ))}
        </div>
      )}

      <VoiceQuickCloneModal
        open={cloneOpen}
        onClose={() => setCloneOpen(false)}
        onCloned={() => {
          setNotice('已克隆并加入共享音色库，数字人与音乐创作已实时同步。');
          switchCategory('shared');
          void loadVoices();
          onMutated?.();
        }}
      />
    </div>
  );
};
