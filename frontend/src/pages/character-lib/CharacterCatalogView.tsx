import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Loader2 } from 'lucide-react';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { CharacterCard } from './CharacterCard';
import { CharacterDetailModal } from './CharacterDetailModal';
import { CharacterFilterBar } from './CharacterFilterBar';
import { CreateCharacterModal } from './CreateCharacterModal';
import { normalizeCharacters, type CharacterItem, type CharacterKind } from './types';

interface CharacterCatalogViewProps {
  kind: CharacterKind;
}

/** 姿态库 / 服饰库 / 人像库 多维检索、预览与新增管理视图 */
export const CharacterCatalogView: React.FC<CharacterCatalogViewProps> = ({ kind }) => {
  const navigate = useNavigate();
  const [items, setItems] = useState<CharacterItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [keyword, setKeyword] = useState('');
  const [primaryFilter, setPrimaryFilter] = useState('全部');
  const [secondaryFilter, setSecondaryFilter] = useState('全部');
  const [genderFilter, setGenderFilter] = useState('全部');
  const [previewItem, setPreviewItem] = useState<CharacterItem | null>(null);
  const [createOpen, setCreateOpen] = useState(false);

  useEffect(() => {
    setPrimaryFilter('全部');
    setSecondaryFilter('全部');
    setGenderFilter('全部');
    setKeyword('');
  }, [kind]);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.get<unknown>('/api/v1/characters', { query: { kind, page_size: 100 } });
      setItems(normalizeCharacters(res, kind));
    } catch {
      setItems([]);
    } finally {
      setLoading(false);
    }
  }, [kind]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  useAuthRefresh(() => void loadData());

  const filtered = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    return items.filter((it) => {
      if (kw && ![it.name, it.code, it.promptZh, it.category, it.skeletonSummary].join(' ').toLowerCase().includes(kw)) return false;
      if (kind === 'pose' && primaryFilter !== '全部' && it.view_angle !== primaryFilter) return false;
      if (kind === 'outfit') {
        if (primaryFilter !== '全部' && it.category !== primaryFilter) return false;
        if (secondaryFilter !== '全部' && it.color_tone !== secondaryFilter) return false;
      }
      if (kind === 'portrait') {
        if (primaryFilter !== '全部' && it.region !== primaryFilter) return false;
        if (secondaryFilter !== '全部' && it.hairstyle !== secondaryFilter) return false;
        if (genderFilter !== '全部' && it.gender !== genderFilter) return false;
      }
      return true;
    });
  }, [items, keyword, kind, primaryFilter, secondaryFilter, genderFilter]);

  const handleUseInImageGen = (item: CharacterItem) => {
    navigate('/image-gen', {
      state: { refAsset: { id: item.id, name: item.name, imageUrl: item.imageUrl, type: 'character', prompt: item.promptZh } },
    });
  };

  const handleDelete = async (item: CharacterItem) => {
    await api.delete(`/api/v1/characters/${encodeURIComponent(item.id)}`).catch(() => undefined);
    setItems((prev) => prev.filter((x) => x.id !== item.id));
  };

  return (
    <div className="space-y-4">
      <CharacterFilterBar
        kind={kind}
        keyword={keyword}
        onKeywordChange={setKeyword}
        primaryFilter={primaryFilter}
        onPrimaryChange={setPrimaryFilter}
        secondaryFilter={secondaryFilter}
        onSecondaryChange={setSecondaryFilter}
        genderFilter={genderFilter}
        onGenderChange={setGenderFilter}
        onOpenCreate={() => setCreateOpen(true)}
      />

      {loading ? (
        <div className="flex items-center justify-center py-16 text-xs text-[var(--text-muted)]">
          <Loader2 className="mr-2 h-4 w-4 animate-spin" /> 加载资产库中...
        </div>
      ) : filtered.length === 0 ? (
        <div className="studio-card rounded-2xl py-16 text-center text-xs text-[var(--text-muted)]">
          当前筛选条件下暂无资产，可切换筛选条件或新增私有资产。
        </div>
      ) : (
        <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
          {filtered.map((item) => (
            <CharacterCard
              key={item.id}
              item={item}
              onPreview={setPreviewItem}
              onUseInImageGen={handleUseInImageGen}
              onDelete={handleDelete}
            />
          ))}
        </div>
      )}

      <CharacterDetailModal item={previewItem} onClose={() => setPreviewItem(null)} onUseInImageGen={handleUseInImageGen} />
      <CreateCharacterModal kind={kind} open={createOpen} onClose={() => setCreateOpen(false)} onCreated={() => void loadData()} />
    </div>
  );
};
