import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { isActiveTaskStatus, useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { uploadFileChunked, uploadFileDirect } from '@/lib/uploader';
import { FALLBACK_ECOM_TEMPLATES } from './constants';
import type { EcommerceCopyFields } from './EcommerceCopyBlock';
import { EcommerceFormPanel } from './EcommerceFormPanel';
import { EcommerceProjectList } from './EcommerceProjectList';
import { unwrapList } from './helpers';
import type { EcommerceProject, EcommerceTemplate, EcommerceTierId } from './types';

const MAX_MASTER_SIZE = 20 * 1024 * 1024; // 20MB 校验上限

interface EcommerceTabProps {
  refreshSignal: number;
}

/** 电商制图全链路工作台：母图上传 + 8 平台模板 + AI 文案整理 + 四分类套图与 ZIP 下载 */
export const EcommerceTab: React.FC<EcommerceTabProps> = ({ refreshSignal }) => {
  const [templates, setTemplates] = useState<EcommerceTemplate[]>(FALLBACK_ECOM_TEMPLATES);
  const [selectedTemplate, setSelectedTemplate] = useState('universal');
  const [tier, setTier] = useState<EcommerceTierId>('v2_standard');
  const [masterAssetId, setMasterAssetId] = useState('');
  const [masterPreview, setMasterPreview] = useState('');
  const [masterFilename, setMasterFilename] = useState('');
  const [uploadingMaster, setUploadingMaster] = useState(false);
  const [uploadProgress, setUploadProgress] = useState(0);
  const [organizing, setOrganizing] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [projects, setProjects] = useState<EcommerceProject[]>([]);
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
      setProjects(unwrapList<EcommerceProject>(res));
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
        if (list.length > 0) setTemplates(list);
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
      const res = await api.post<Record<string, string>>('/api/v1/ecommerce/organize-copy', {
        product_name: copyFields.productName,
        platform_template: selectedTemplate,
        core_selling_points: copyFields.coreSellingPoints,
        target_audience: copyFields.targetAudience,
        style_notes: copyFields.styleNotes,
        raw_text: [copyFields.productName, copyFields.coreSellingPoints, copyFields.copyIntro].filter(Boolean).join('\n'),
      });
      setCopyFields((prev) => ({
        ...prev,
        copyIntro: res.copy_intro ?? res.intro ?? prev.copyIntro,
        copyDetail: res.copy_detail ?? res.detail ?? prev.copyDetail,
        copySpecs: res.copy_specs ?? res.specs ?? prev.copySpecs,
      }));
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'AI 整理文案暂不可用');
    } finally {
      setOrganizing(false);
    }
  };

  const handleSubmit = async () => {
    if (!copyFields.productName.trim()) {
      setErrorMsg('请填写产品名称');
      return;
    }
    setSubmitting(true);
    setErrorMsg(null);
    try {
      const created = await api.post<{ project?: EcommerceProject } & Partial<EcommerceProject>>(
        '/api/v1/ecommerce/projects',
        {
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
      const proj = created.project ?? (created.id ? (created as EcommerceProject) : null);
      if (proj) setProjects((prev) => [proj, ...prev.filter((p) => p.id !== proj.id)]);
      void loadProjects();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '创建电商套图项目失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleRetryFailed = async (projectId: string) => {
    await api.post(`/api/v1/ecommerce/projects/${encodeURIComponent(projectId)}/retry-failed`);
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
    <div className="grid grid-cols-1 gap-6 xl:grid-cols-12">
      <div className="xl:col-span-5">
        <EcommerceFormPanel
          templates={templates}
          selectedTemplate={selectedTemplate}
          tier={tier}
          masterPreview={masterPreview}
          masterFilename={masterFilename}
          uploadingMaster={uploadingMaster}
          uploadProgress={uploadProgress}
          copyFields={copyFields}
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
          onCopyChange={(patch) => setCopyFields((p) => ({ ...p, ...patch }))}
          onOrganizeCopy={() => void handleOrganizeCopy()}
          onSubmit={() => void handleSubmit()}
        />
      </div>
      <div className="xl:col-span-7">
        <EcommerceProjectList
          projects={projects}
          loading={loadingProjects}
          onRefresh={() => void loadProjects()}
          onRetryFailed={handleRetryFailed}
          onDeleteProject={handleDeleteProject}
        />
      </div>
    </div>
  );
};
