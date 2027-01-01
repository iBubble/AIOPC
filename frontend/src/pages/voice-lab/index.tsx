import React, { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { AudioLines, Cloud, Library, Mic, ShieldCheck, Wrench } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { DialectTtsSection } from './DialectTtsSection';
import { SttTestPanel } from './SttTestPanel';
import { VoiceCloneSection } from './VoiceCloneSection';
import { VoiceConvertPanel } from './VoiceConvertPanel';
import { VoiceLibraryTab } from './VoiceLibraryTab';
import { VoiceSeparatePanel } from './VoiceSeparatePanel';
import { VolcCatalogTab } from './VolcCatalogTab';
import {
  FALLBACK_DIALECTS,
  normalizeDialects,
  normalizeVoiceList,
  type DialectItem,
  type VoiceLabTabId,
  type VoiceProfile,
} from './types';

const VOICE_TABS: Array<{ id: VoiceLabTabId; label: string; icon: React.ComponentType<{ className?: string }> }> = [
  { id: 'voice-library', label: '共享音色库', icon: Library },
  { id: 'voice-clone', label: '声音克隆 & 方言', icon: Mic },
  { id: 'volc-v3', label: '火山云音色 V3', icon: Cloud },
  { id: 'stt-tools', label: 'STT 与音频处理', icon: Wrench },
];

/** 10 语音实验室：共享音色库 + 声音克隆&19方言 + 火山云音色 V3 + 中文 STT/变声/分离 */
const VoiceLabPage: React.FC = () => {
  const [searchParams, setSearchParams] = useSearchParams();
  const urlTab = (searchParams.get('tab') as VoiceLabTabId) || 'voice-library';
  const [activeTab, setActiveTab] = useState<VoiceLabTabId>(
    VOICE_TABS.some((t) => t.id === urlTab) ? urlTab : 'voice-library',
  );

  useEffect(() => {
    const t = searchParams.get('tab') as VoiceLabTabId | null;
    if (t && VOICE_TABS.some((item) => item.id === t)) {
      setActiveTab(t);
    }
  }, [searchParams]);
  const [voices, setVoices] = useState<VoiceProfile[]>([]);
  const [loadingVoices, setLoadingVoices] = useState(true);
  const [dialects, setDialects] = useState<DialectItem[]>(FALLBACK_DIALECTS);
  const [dialectEngineOnline, setDialectEngineOnline] = useState(true);
  const [selectedVoiceId, setSelectedVoiceId] = useState('');
  const [notice, setNotice] = useState('');

  const flashNotice = useCallback((msg: string) => {
    setNotice(msg);
    window.setTimeout(() => setNotice((curr) => (curr === msg ? '' : curr)), 3400);
  }, []);

  const loadVoices = useCallback(async () => {
    setLoadingVoices(true);
    try {
      const raw = await api.get<unknown>('/api/v1/voices');
      const list = normalizeVoiceList(raw);
      setVoices(list);
      setSelectedVoiceId((prev) => (prev && list.some((v) => v.id === prev) ? prev : list[0]?.id || ''));
    } catch {
      // 保留当前缓存，避免离线白屏
    } finally {
      setLoadingVoices(false);
    }
  }, []);

  const loadDialects = useCallback(async () => {
    try {
      const raw = await api.get<unknown>('/api/v1/voices/dialects');
      const parsed = normalizeDialects(raw);
      setDialects(parsed.items);
      setDialectEngineOnline(parsed.engineOnline);
    } catch {
      setDialects(FALLBACK_DIALECTS);
    }
  }, []);

  useEffect(() => {
    void loadVoices();
    void loadDialects();
  }, [loadVoices, loadDialects]);

  useAuthRefresh(() => {
    void loadVoices();
    void loadDialects();
  });

  const switchTab = (tabId: VoiceLabTabId) => {
    setActiveTab(tabId);
    setSearchParams({ tab: tabId }, { replace: true });
  };

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="10 · VOICE & SPEECH LAB"
        title="语音实验室"
        subtitle="共享音色资产管理（与数字人模块实时同步）、3–20s 授权声音克隆与 19 种中文方言合成、火山豆包 V3 云音色及中文 STT / 变声 / 分离工具链。"
        badge={
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--status-ok)]">
              <ShieldCheck className="h-3 w-3" />
              <span>与数字人实时同步</span>
            </span>
            {notice && (
              <span className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                <AudioLines className="h-3 w-3" />
                <span>{notice}</span>
              </span>
            )}
          </div>
        }
      />

      <div role="tablist" aria-label="语音实验室子功能" className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        {VOICE_TABS.map((tab) => {
          const Icon = tab.icon;
          const selected = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={selected}
              onClick={() => switchTab(tab.id)}
              className={`inline-flex items-center gap-1.5 rounded-lg border px-3.5 py-1.5 text-xs font-medium transition-colors ${
                selected
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              <span>{tab.label}</span>
            </button>
          );
        })}
      </div>

      {activeTab === 'voice-library' && (
        <VoiceLibraryTab
          voices={voices}
          loading={loadingVoices}
          onRefresh={() => void loadVoices()}
          onQuickDialectTest={(voice) => {
            setSelectedVoiceId(voice.id);
            switchTab('voice-clone');
          }}
          onGoClone={() => switchTab('voice-clone')}
          onNotify={flashNotice}
        />
      )}

      {activeTab === 'voice-clone' && (
        <SplitScrollGrid breakpoint="lg" gap="5">
          <SplitScrollPane className="lg:col-span-5">
            <VoiceCloneSection
              onCloned={(newId) => {
                void loadVoices();
                if (newId) setSelectedVoiceId(newId);
              }}
              onNotify={flashNotice}
            />
          </SplitScrollPane>
          <SplitScrollPane className="lg:col-span-7">
            <DialectTtsSection
              voices={voices}
              dialects={dialects}
              engineOnline={dialectEngineOnline}
              selectedVoiceId={selectedVoiceId}
              onSelectVoiceId={setSelectedVoiceId}
            />
          </SplitScrollPane>
        </SplitScrollGrid>
      )}

      {activeTab === 'volc-v3' && (
        <VolcCatalogTab onSynced={() => void loadVoices()} onNotify={flashNotice} />
      )}

      {activeTab === 'stt-tools' && (
        <div className="space-y-5">
          <SttTestPanel />
          <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
            <VoiceConvertPanel voices={voices} />
            <VoiceSeparatePanel />
          </div>
        </div>
      )}
    </div>
  );
};

export default VoiceLabPage;
