import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { isActiveTaskStatus, useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { api } from '@/lib/api';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import { uploadFileChunked, uploadFileDirect } from '@/lib/uploader';
import { ECOM_PLATFORMS_9, type EcommerceOrganizedMeta, type EcommerceProjectEx, type EcommerceSlotEx } from './EcommerceConfig';
import type { EcommerceCopyFields } from './EcommerceCopyBlock';
import { EcommerceFormPanel } from './EcommerceFormPanel';
import { EcommerceProjectList } from './EcommerceProjectList';
import { unwrapList } from './helpers';
import type { EcommerceTemplate, EcommerceTierId } from './types';

const MAX_MASTER_SIZE = 20 * 1024 * 1024; // 20MB 校验上限

interface EcommerceTabProps {
  refreshSignal: number;
}

/** 电商制图全链路工作台：母图上传 + 9 平台模板 + 8 节防幻觉文案 + 四类检查分区与单张重绘 */
export const EcommerceTab: React.FC<EcommerceTabProps> = ({ refreshSignal }) => {
  const [templates, setTemplates] = useState<EcommerceTemplate[]>(ECOM_PLATFORMS_9);
  const [selectedTemplate, setSelectedTemplate] = useState('universal');
  const [tier, setTier] = useState<EcommerceTierId>('v2_standard');
  const [masterAssetId, setMasterAssetId] = useState('');
  const [masterPreview, setMasterPreview] = useState('');
  const [masterFilename, setMasterFilename] = useState('');
  const [uploadingMaster, setUploadingMaster] = useState(false);
  const [uploadProgress, setUploadProgress] = useState(0);
  const [organizing, setOrganizing] = useState(false);
  const [organizedMeta, setOrganizedMeta] = useState<EcommerceOrganizedMeta | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [projects, setProjects] = useState<EcommerceProjectEx[]>([]);
  const [loadingProjects, setLoadingProjects] = useState(false);

  const [copyFields, setCopyFields] = useState<EcommerceCopyFields>({
    productName: '',
    coreSellingPoints: '',
    targetAudience: '',
    styleNotes: '',
    copyIntro: '',
    copyDetail: '',
    copySpecs: '',
  });

  const loadProjects = useCallback(async () => {
    setLoadingProjects(true);
    try {
      const res = await api.get<unknown>('/api/v1/ecommerce/projects');
      setProjects(unwrapList<EcommerceProjectEx>(res));
    } catch {
      // 保留当前列表状态
    } finally {
      setLoadingProjects(false);
    }
  }, []);

  const loadTemplatesAndProjects = useCallback(() => {
    api
      .get<unknown>('/api/v1/ecommerce/templates')
      .then((res) => {
        const list = unwrapList<EcommerceTemplate>(res);
        if (list.length > 0) {
          const hasXhs = list.some((p) => p.id === 'xiaohongshu');
          const xhsFallback = ECOM_PLATFORMS_9.find((p) => p.id === 'xiaohongshu');
          setTemplates(hasXhs || !xhsFallback ? list : [...list, xhsFallback]);
        }
      })
      .catch(() => undefined);
    void loadProjects();
  }, [loadProjects]);

  useEffect(() => {
    loadTemplatesAndProjects();
  }, [loadTemplatesAndProjects, refreshSignal]);

  useAuthRefresh(loadTemplatesAndProjects);

  const hasActiveEcommerce = useMemo(
    () =>
      projects.some(
        (p) =>
          isActiveTaskStatus(p.status) ||
          (Array.isArray(p.slots) && p.slots.some((s) => isActiveTaskStatus(s.status))),
      ),
    [projects],
  );
  useActiveTaskPolling(hasActiveEcommerce, loadProjects, { intervalMs: 2000 });

  const handleUploadMaster = async (file: File) => {
    if (file.size > MAX_MASTER_SIZE) {
      setErrorMsg('母图单文件大小超过 20MB 限制，请压缩后再上传。');
      return;
    }
    setErrorMsg(null);
    setMasterFilename(file.name);
    setMasterPreview(URL.createObjectURL(file));
    setUploadingMaster(true);
    setUploadProgress(0);
    try {
      const asset =
        file.size > 10 * 1024 * 1024
          ? await uploadFileChunked({
              file,
              category: 'ecommerce_master',
              onProgress: (p) => setUploadProgress(p.percent),
            })
          : await uploadFileDirect(file, 'ecommerce_master');
      setMasterAssetId(asset.id);
      if (asset.url) setMasterPreview(asset.url);
      setUploadProgress(100);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '母图上传失败');
    } finally {
      setUploadingMaster(false);
    }
  };

  const handleOrganizeCopy = async () => {
    setOrganizing(true);
    setErrorMsg(null);
    try {
      const res = await api.post<Record<string, unknown>>('/api/v1/ecommerce/organize-copy', {
        product_name: copyFields.productName,
        platform_template: selectedTemplate,
        core_selling_points: copyFields.coreSellingPoints,
        target_audience: copyFields.targetAudience,
        style_notes: copyFields.styleNotes,
        copy_intro: copyFields.copyIntro,
        copy_detail: copyFields.copyDetail,
        copy_specs: copyFields.copySpecs,
        raw_text: [copyFields.productName, copyFields.coreSellingPoints, copyFields.copyIntro].filter(Boolean).join('\n'),
      });
      const str = (v: unknown) => (typeof v === 'string' ? v : undefined);
      setCopyFields((prev) => ({
        ...prev,
        copyIntro: str(res.copy_intro ?? res.intro) ?? prev.copyIntro,
        copyDetail: str(res.copy_detail ?? res.detail ?? res.details) ?? prev.copyDetail,
        copySpecs: str(res.copy_specs ?? res.specs) ?? prev.copySpecs,
      }));
      const rawSections = Array.isArray(res.sections)
        ? res.sections
        : Array.isArray((res.commerce_copy as Record<string, unknown> | undefined)?.sections)
          ? ((res.commerce_copy as Record<string, unknown>).sections as unknown[])
          : [];
      const sections = rawSections
        .filter((s): s is Record<string, unknown> => Boolean(s && typeof s === 'object'))
        .map((s) => ({
          id: String(s.id ?? ''),
          title: String(s.title ?? ''),
          body: String(s.body ?? ''),
          sourceBound: Boolean(s.sourceBound ?? s.source_bound ?? true),
          reviewRequired: Boolean(s.reviewRequired ?? s.review_required ?? false),
        }));
      setOrganizedMeta({
        sections,
        engine: str(res.engine) || (res.used_local_model ? 'Qwen3.8-27B · 原文绑定' : '确定性安全文案整理器'),
        usedLocalModel: Boolean(res.used_local_model ?? res.usedLocalModel),
        fallback: Boolean(res.fallback),
        warnings: Array.isArray(res.warnings) ? res.warnings.map(String) : [],
      });
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'AI 整理文案暂不可用');
    } finally {
      setOrganizing(false);
    }
  };

  const handleSubmit = async () => {
    if (!masterAssetId) {
      setErrorMsg('请先上传一张商品母图，或从素材库中选择商品母图');
      return;
    }
    if (!copyFields.productName.trim()) {
      setErrorMsg('请填写产品名称');
      return;
    }
    setSubmitting(true);
    setErrorMsg(null);
    const reqId = typeof crypto !== 'undefined' && crypto.randomUUID ? crypto.randomUUID() : `req_${Date.now()}`;
    try {
      const created = await api.post<{ project?: EcommerceProjectEx } & Partial<EcommerceProjectEx>>(
        '/api/v1/ecommerce/projects',
        {
          client_request_id: reqId,
          master_asset_id: masterAssetId || undefined,
          product_name: copyFields.productName.trim(),
          platform_template: selectedTemplate,
          delivery_tier: tier,
          core_selling_points: copyFields.coreSellingPoints,
          target_audience: copyFields.targetAudience,
          style_notes: copyFields.styleNotes,
          copy_intro: copyFields.copyIntro,
          copy_detail: copyFields.copyDetail,
          copy_specs: copyFields.copySpecs,
        },
      );
      const proj = created.project ?? (created.id ? (created as EcommerceProjectEx) : null);
      if (proj) setProjects((prev) => [proj, ...prev.filter((p) => p.id !== proj.id)]);
      revokeBlobUrl(masterPreview);
      setMasterAssetId('');
      setMasterPreview('');
      setMasterFilename('');
      setUploadProgress(0);
      setSelectedTemplate('universal');
      setTier('v2_standard');
      setOrganizedMeta(null);
      setCopyFields({
        productName: '',
        coreSellingPoints: '',
        targetAudience: '',
        styleNotes: '',
        copyIntro: '',
        copyDetail: '',
        copySpecs: '',
      });
      void loadProjects();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '创建电商套图项目失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleRegenerateSlot = async (projectId: string, slot: EcommerceSlotEx, customPrompt: string) => {
    const slotKey = String(slot.slot_key || slot.key || slot.id || slot.index || '');
    if (!slotKey) throw new Error('缺少有效槽位标识');
    await api.post(`/api/v1/ecommerce/projects/${encodeURIComponent(projectId)}/slots/${encodeURIComponent(slotKey)}/regenerate`, {
      prompt: customPrompt,
      custom_prompt: customPrompt,
      slot_index: slot.index,
      category: slot.category,
    });
    await loadProjects();
  };

  const handleRetryFailed = async (projectId: string) => {
    await api.post(`/api/v1/ecommerce/projects/${encodeURIComponent(projectId)}/retry-failed`);
    await loadProjects();
  };

  const handleRegenerateProject = async (projectId: string) => {
    await api.post(`/api/v1/ecommerce/projects/${encodeURIComponent(projectId)}/regenerate`);
    await loadProjects();
  };

  const handleDeleteProject = async (projectId: string) => {
    setErrorMsg(null);
    try {
      await api.delete(`/api/v1/ecommerce/projects/${encodeURIComponent(projectId)}`);
      setProjects((prev) => prev.filter((p) => p.id !== projectId));
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '删除电商套图项目失败');
    }
  };

  return (
    <SplitScrollGrid breakpoint="xl" gap="6">
      <SplitScrollPane className="xl:col-span-5">
        <EcommerceFormPanel
          templates={templates}
          selectedTemplate={selectedTemplate}
          tier={tier}
          masterPreview={masterPreview}
          masterFilename={masterFilename}
          uploadingMaster={uploadingMaster}
          uploadProgress={uploadProgress}
          copyFields={copyFields}
          organizedMeta={organizedMeta}
          organizing={organizing}
          submitting={submitting}
          errorMsg={errorMsg}
          onSelectTemplate={setSelectedTemplate}
          onSelectTier={setTier}
          onUploadMaster={(f) => void handleUploadMaster(f)}
          onSelectMasterAsset={(asset) => {
            setErrorMsg(null);
            setMasterAssetId(asset.id);
            setMasterFilename(asset.filename || asset.id);
            setMasterPreview(asset.url || asset.thumbnail_url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`);
          }}
          onCopyChange={(patch) => {
            setOrganizedMeta(null);
            setCopyFields((p) => ({ ...p, ...patch }));
          }}
          onOrganizeCopy={() => void handleOrganizeCopy()}
          onSubmit={() => void handleSubmit()}
        />
      </SplitScrollPane>
      <SplitScrollPane className="xl:col-span-7">
        <EcommerceProjectList
          projects={projects}
          loading={loadingProjects}
          onRefresh={() => void loadProjects()}
          onRetryFailed={handleRetryFailed}
          onRegenerateProject={handleRegenerateProject}
          onDeleteProject={handleDeleteProject}
          onRegenerateSlot={handleRegenerateSlot}
        />
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
