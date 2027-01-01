import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { BookOpen, Clapperboard } from 'lucide-react';
import type { PickedLibraryAsset, UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import type { PaginatedData } from '@/types/api';
import { DirectorDeskForm, type DirectorDeskFormValues } from './DirectorDeskForm';
import { DirectorStrategyGuide } from './DirectorStrategyGuide';
import { ScriptViewer } from './ScriptViewer';
import type {
  DirectorCatalogData,
  DirectorScript,
  H3ModeValue,
  SegmentKeyframeState,
} from './types';

interface DirectorDeskTabProps {
  catalog: DirectorCatalogData;
  selectedScript: DirectorScript | null;
  onSelectScript: (script: DirectorScript | null) => void;
  onSendToConsole: (script: DirectorScript, keyframes?: Record<string, SegmentKeyframeState>) => void;
  deskPreset?: {
    title?: string;
    templateId?: string;
    briefDraft?: string;
    attachedMedia?: UploadedMediaSlotItem[];
    nonce?: number;
  } | null;
}

export const DirectorDeskTab: React.FC<DirectorDeskTabProps> = ({
  catalog,
  selectedScript,
  onSelectScript,
  onSendToConsole,
  deskPreset,
}) => {
  const firstTpl = catalog.productionTemplates[0];
  const skipAutoSelectRef = useRef(Boolean(deskPreset?.nonce));
  const [values, setValues] = useState<DirectorDeskFormValues>({
    title: '',
    brief: '',
    templateId: firstTpl?.id || 'enterprise-brand-film',
    strategyId: firstTpl?.defaultCreativeProfileId || catalog.adProfiles[0]?.id || 'general-director',
    totalSec: firstTpl?.defaultSpec?.totalDuration || 30,
    segSec: Math.min(10, firstTpl?.defaultSpec?.segmentDuration || 10),
    aspectRatio: firstTpl?.defaultSpec?.aspectRatio || '16:9',
    h3Mode: (firstTpl?.defaultSpec?.mode as H3ModeValue) || 't2va',
    dialogueRule: 'no_dialogue',
    dialogueText: '',
    targetAudience: '',
    coreGoal: firstTpl?.purpose || '',
    styleConstraint: '',
    sourceNotes: '',
    sourceStatus: 'unknown',
  });
  const [attachedMedia, setAttachedMedia] = useState<UploadedMediaSlotItem[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [history, setHistory] = useState<DirectorScript[]>([]);
  const [showGuideOnResult, setShowGuideOnResult] = useState(false);

  const loadHistory = useCallback(() => {
    api
      .get<DirectorScript[] | PaginatedData<DirectorScript>>('/api/v1/director/scripts')
      .then((res) => {
        const items = Array.isArray(res) ? res : res?.items ?? [];
        setHistory(items);
        if (!skipAutoSelectRef.current && !selectedScript && items.length > 0) {
          onSelectScript(items[0]);
        }
      })
      .catch(() => undefined);
  }, [onSelectScript, selectedScript]);

  useEffect(() => {
    loadHistory();
  }, []);

  useAuthRefresh(loadHistory);

  const selectTemplatePreset = useCallback(
    (templateId: string, briefOverride?: string, titleOverride?: string) => {
      const tpl = catalog.productionTemplates.find((t) => t.id === templateId);
      setValues((prev) => ({
        ...prev,
        templateId,
        title: titleOverride !== undefined ? titleOverride : prev.title,
        strategyId: tpl?.defaultCreativeProfileId || prev.strategyId,
        totalSec: tpl?.defaultSpec?.totalDuration || prev.totalSec,
        segSec: Math.min(10, tpl?.defaultSpec?.segmentDuration || prev.segSec),
        aspectRatio: tpl?.defaultSpec?.aspectRatio || prev.aspectRatio,
        h3Mode: (tpl?.defaultSpec?.mode as H3ModeValue) || prev.h3Mode,
        coreGoal: tpl?.purpose || prev.coreGoal,
        brief: briefOverride !== undefined ? briefOverride : prev.brief,
      }));
    },
    [catalog.productionTemplates],
  );

  useEffect(() => {
    if (!deskPreset?.nonce) return;
    skipAutoSelectRef.current = true;
    if (deskPreset.templateId) {
      selectTemplatePreset(deskPreset.templateId, deskPreset.briefDraft, deskPreset.title);
    } else {
      setValues((prev) => ({
        ...prev,
        title: deskPreset.title ?? prev.title,
        brief: deskPreset.briefDraft ?? prev.brief,
      }));
    }
    if (deskPreset.attachedMedia && deskPreset.attachedMedia.length > 0) {
      setAttachedMedia(deskPreset.attachedMedia);
    }
    onSelectScript(null);
  }, [deskPreset, onSelectScript, selectTemplatePreset]);

  const handleAttachMedia = useCallback(
    (picked: PickedLibraryAsset): UploadedMediaSlotItem => {
      const kind = picked.kind || 'image';
      const idx = attachedMedia.filter((item) => item.kind === kind).length;
      const created: UploadedMediaSlotItem = {
        kind,
        index: idx,
        id: picked.id,
        assetId: picked.assetId || picked.id,
        label: picked.label,
        thumbnailUrl: picked.thumbnailUrl,
        url: picked.url,
      };
      setAttachedMedia((prev) => [...prev, { ...created, index: prev.filter((item) => item.kind === kind).length }]);
      return created;
    },
    [attachedMedia],
  );

  const handleRemoveMedia = (idx: number) => {
    setAttachedMedia((prev) => prev.filter((_, i) => i !== idx));
  };

  const handleGenerate = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!values.brief.trim()) {
      setError('请输入影片主题、核心产品或故事创意简报');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const ledger: Array<{ id: string; role: string; origin: string; status: string; allowed_use: string }> = [];
      if (values.sourceNotes.trim()) {
        ledger.push({
          id: 'SRC-01',
          role: '用户素材/资料',
          origin: values.sourceNotes.trim(),
          status: values.sourceStatus,
          allowed_use:
            values.sourceStatus === 'study-only' ? '仅用于抽象方法研究，不进入生成包' : '按用户声明，仅用于本次导演方案',
        });
      }
      attachedMedia.forEach((m, idx) => {
        ledger.push({
          id: `SRC-AT-${idx + 1}`,
          role: `工作区参考${m.kind}`,
          origin: `${m.label} (${m.assetId || m.id || 'library'})`,
          status: 'user-provided',
          allowed_use: '已选择并挂载至本次导演方案参考资产',
        });
      });
      const created = await api.post<DirectorScript>('/api/v1/director/generate', {
        title: values.title.trim() || values.brief.trim().slice(0, 48),
        creative_brief: values.brief.trim(),
        production_template: values.templateId,
        creative_strategy: values.strategyId,
        total_duration_sec: values.totalSec,
        segment_duration_sec: Math.min(10, Math.max(4, values.segSec)),
        aspect_ratio: values.aspectRatio,
        h3_mode: values.h3Mode,
        dialogue_policy: values.dialogueRule,
        dialogue_limit: [values.dialogueRule, values.dialogueText.trim()].filter(Boolean).join('：'),
        target_audience: values.targetAudience.trim() || undefined,
        communication_goal: values.coreGoal.trim() || undefined,
        constraints: values.styleConstraint.trim() || undefined,
        source_ledger: ledger,
      });
      setHistory((prev) => [created, ...prev.filter((i) => i.id !== created.id)]);
      onSelectScript(created);
      setAttachedMedia([]);
      setValues({
        title: '',
        brief: '',
        templateId: firstTpl?.id || 'enterprise-brand-film',
        strategyId: firstTpl?.defaultCreativeProfileId || catalog.adProfiles[0]?.id || 'general-director',
        totalSec: firstTpl?.defaultSpec?.totalDuration || 30,
        segSec: Math.min(10, firstTpl?.defaultSpec?.segmentDuration || 10),
        aspectRatio: firstTpl?.defaultSpec?.aspectRatio || '16:9',
        h3Mode: (firstTpl?.defaultSpec?.mode as H3ModeValue) || 't2va',
        dialogueRule: 'no_dialogue',
        dialogueText: '',
        targetAudience: '',
        coreGoal: firstTpl?.purpose || '',
        styleConstraint: '',
        sourceNotes: '',
        sourceStatus: 'unknown',
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : '生成分镜方案失败，请检查登录状态或模型服务');
    } finally {
      setSubmitting(false);
    }
  };

  const handleDeleteScript = async (item: DirectorScript) => {
    setError(null);
    try {
      await api.delete(`/api/v1/director/scripts/${encodeURIComponent(item.id)}`);
      setHistory((prev) => {
        const next = prev.filter((x) => x.id !== item.id);
        if (selectedScript?.id === item.id) onSelectScript(next[0] ?? null);
        return next;
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除分镜方案失败');
    }
  };

  const activeTemplate = useMemo(
    () => catalog.productionTemplates.find((t) => t.id === values.templateId) ?? catalog.productionTemplates[0],
    [catalog.productionTemplates, values.templateId],
  );
  const activeProfile = useMemo(
    () => catalog.adProfiles.find((p) => p.id === values.strategyId) ?? catalog.adProfiles[0],
    [catalog.adProfiles, values.strategyId],
  );

  return (
    <SplitScrollGrid breakpoint="xl" gap="5">
      <SplitScrollPane className="xl:col-span-4">
        <DirectorDeskForm
          values={values}
          templates={catalog.productionTemplates}
          profiles={catalog.adProfiles}
          attachedMedia={attachedMedia}
          history={history}
          selectedId={selectedScript?.id}
          submitting={submitting}
          error={error}
          onChange={(patch) => setValues((p) => ({ ...p, ...patch }))}
          onSelectTemplate={(id) => selectTemplatePreset(id)}
          onAttachMedia={handleAttachMedia}
          onRemoveMedia={handleRemoveMedia}
          onSubmit={(ev) => void handleGenerate(ev)}
          onSelectHistory={(item) => onSelectScript(item)}
          onDeleteHistory={(item) => void handleDeleteScript(item)}
        />
      </SplitScrollPane>
      <SplitScrollPane className="space-y-4 xl:col-span-8">
        {selectedScript ? (
          <>
            <div className="flex justify-end">
              <button
                type="button"
                onClick={() => setShowGuideOnResult((v) => !v)}
                className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
              >
                <BookOpen className="h-3.5 w-3.5 text-[var(--accent)]" />
                <span>{showGuideOnResult ? '收起母版策略与质检' : '查看母版策略与质检清单'}</span>
              </button>
            </div>
            {showGuideOnResult && <DirectorStrategyGuide template={activeTemplate} profile={activeProfile} />}
            <ScriptViewer key={selectedScript.id} script={selectedScript} onSendToConsole={onSendToConsole} />
          </>
        ) : (
          <div className="space-y-4">
            <DirectorStrategyGuide template={activeTemplate} profile={activeProfile} />
            <div className="studio-card flex min-h-[200px] flex-col items-center justify-center rounded-2xl p-6 text-center">
              <Clapperboard className="h-8 w-8 text-[var(--accent)] opacity-80" />
              <h3 className="mt-2.5 text-sm font-semibold text-[var(--text-primary)]">输入简报生成结构化导演分镜方案</h3>
              <p className="mt-1 max-w-md text-xs leading-relaxed text-[var(--text-secondary)]">
                将按上方选定母版与广告创意策略注入本机 Qwen3.8-27B，并自动执行段内 0.000 覆盖校验与 MiniMax-H3 语法二次自修闭环。
              </p>
            </div>
          </div>
        )}
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
