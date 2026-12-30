import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertTriangle,
  Brush,
  CheckCircle2,
  Eraser,
  HelpCircle,
  Loader2,
  Sparkles,
  Square as RectIcon,
  Undo2,
  Wand2,
  X,
  ZoomIn,
} from 'lucide-react';
import { ImageCompareLightboxModal } from '@/components/common/ImageCompareLightboxModal';
import { api } from '@/lib/api';
import { useEscapeKey } from '@/lib/useEscapeKey';
import {
  bitmapToPngDataUrl,
  clamp01,
  computeCombinedRegion,
  exportDiagnosticImages,
  exportReviewJpegDataUrl,
  exportSameSizeMaskPng,
  loadSecureImageBitmap,
  normalizeRect,
  paintMaskActions,
  type BrushPoint,
  type MaskAction,
  type NormalizedRegion,
} from './maskCanvasUtils';

export type { NormalizedRegion };

export interface ImageMaskReviewResult {
  decision: 'pass' | 'fail' | 'uncertain';
  reason: string;
  engine?: string;
}

export interface ImageMaskApplyPayload {
  taskId?: string;
  assetId?: string;
  imageUrl: string;
  prompt: string;
  maskDataUrl: string;
  region: NormalizedRegion | null;
  review?: ImageMaskReviewResult | null;
}

export interface ImageMaskCanvasModalProps {
  open: boolean;
  imageUrl: string;
  assetId?: string;
  title?: string;
  subtitle?: string;
  initialPrompt?: string;
  writer?: string;
  channel?: string;
  aspectRatio?: string;
  loraId?: string;
  loraScale?: number;
  autoApplyOnPass?: boolean;
  onClose: () => void;
  onApplied?: (result: ImageMaskApplyPayload) => void | Promise<void>;
  onExportMask?: (payload: {
    maskDataUrl: string;
    annotatedDataUrl: string;
    region: NormalizedRegion | null;
    prompt: string;
  }) => void;
}

type DrawTool = 'brush' | 'rect';

/** 局部 Mask 涂抹/框选修图弹窗：支持画笔+矩形、笔刷大小、同尺寸 Alpha PNG、AI 诊断与 AI 解剖复审对比 */
export const ImageMaskCanvasModal: React.FC<ImageMaskCanvasModalProps> = ({
  open,
  imageUrl,
  assetId,
  title = '局部遮罩涂抹与框选修图',
  subtitle = '支持画笔涂抹与矩形框选；局部重绘将严格保护遮罩外原图像素并自动执行 AI 解剖对比复审。',
  initialPrompt = '',
  writer = '',
  channel = 'qwen_image_edit',
  aspectRatio,
  loraId,
  loraScale,
  autoApplyOnPass = false,
  onClose,
  onApplied,
  onExportMask,
}) => {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const bitmapRef = useRef<ImageBitmap | null>(null);
  const strokeRef = useRef<BrushPoint[] | null>(null);
  const rectStartRef = useRef<BrushPoint | null>(null);

  const [tool, setTool] = useState<DrawTool>('brush');
  const [brushPx, setBrushPx] = useState<number>(32);
  const [actions, setActions] = useState<MaskAction[]>([]);
  const [draftAction, setDraftAction] = useState<MaskAction | null>(null);
  const [imgSize, setImgSize] = useState<{ w: number; h: number } | null>(null);
  const [loadingImg, setLoadingImg] = useState(false);

  const [prompt, setPrompt] = useState(initialPrompt);
  const [preserveOutside, setPreserveOutside] = useState(true);
  const [featherPx, setFeatherPx] = useState(10);
  const [diagnosing, setDiagnosing] = useState(false);
  const [repairing, setRepairing] = useState(false);
  const [statusText, setStatusText] = useState('');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [lightboxState, setLightboxState] = useState<{ open: boolean; mode: 'orig' | 'compare'; initialCompare: 'split' | 'before' | 'after' }>({
    open: false,
    mode: 'orig',
    initialCompare: 'split',
  });
  const [candidate, setCandidate] = useState<{
    taskId?: string;
    assetId?: string;
    imageUrl: string;
    maskDataUrl: string;
    review: ImageMaskReviewResult | null;
  } | null>(null);

  useEscapeKey(open, () => {
    if (!diagnosing && !repairing) onClose();
  });

  useEffect(() => {
    if (!open) return;
    setActions([]);
    setDraftAction(null);
    setPrompt(initialPrompt);
    setErrorMsg(null);
    setStatusText('');
    setCandidate(null);
  }, [open, imageUrl, initialPrompt]);

  const redrawCanvas = useCallback(
    (curActions: MaskAction[], preview: MaskAction | null) => {
      const canvas = canvasRef.current;
      const bmp = bitmapRef.current;
      if (!canvas || !bmp) return;
      const ctx = canvas.getContext('2d');
      if (!ctx) return;
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      ctx.drawImage(bmp, 0, 0, canvas.width, canvas.height);
      const list = preview ? [...curActions, preview] : curActions;
      if (list.length > 0) {
        paintMaskActions(ctx, canvas.width, canvas.height, list, 'rgba(99, 102, 241, 0.38)', 'fill');
        paintMaskActions(ctx, canvas.width, canvas.height, list, '#ef4444', 'stroke');
      }
    },
    [],
  );

  useEffect(() => {
    if (!open || !imageUrl) return;
    let cancelled = false;
    setLoadingImg(true);
    loadSecureImageBitmap(imageUrl)
      .then(({ bitmap }) => {
        if (cancelled) {
          bitmap.close();
          return;
        }
        bitmapRef.current?.close();
        bitmapRef.current = bitmap;
        setImgSize({ w: bitmap.width, h: bitmap.height });
        const canvas = canvasRef.current;
        if (canvas) {
          const maxView = 900;
          const scale = Math.min(1, maxView / Math.max(bitmap.width, bitmap.height));
          canvas.width = Math.max(1, Math.round(bitmap.width * scale));
          canvas.height = Math.max(1, Math.round(bitmap.height * scale));
          redrawCanvas([], null);
        }
      })
      .catch((err) => {
        if (!cancelled) setErrorMsg(err instanceof Error ? err.message : '加载待修图失败');
      })
      .finally(() => {
        if (!cancelled) setLoadingImg(false);
      });
    return () => {
      cancelled = true;
      bitmapRef.current?.close();
      bitmapRef.current = null;
    };
  }, [open, imageUrl, redrawCanvas]);

  useEffect(() => {
    redrawCanvas(actions, draftAction);
  }, [actions, draftAction, redrawCanvas]);

  const combinedRegion = useMemo(() => computeCombinedRegion(actions), [actions]);

  const getPointerPoint = (ev: React.PointerEvent<HTMLCanvasElement>): BrushPoint => {
    const rect = ev.currentTarget.getBoundingClientRect();
    return {
      x: clamp01((ev.clientX - rect.left) / Math.max(1, rect.width)),
      y: clamp01((ev.clientY - rect.top) / Math.max(1, rect.height)),
    };
  };

  const handlePointerDown = (ev: React.PointerEvent<HTMLCanvasElement>) => {
    if (diagnosing || repairing || !bitmapRef.current) return;
    ev.currentTarget.setPointerCapture(ev.pointerId);
    const pt = getPointerPoint(ev);
    if (tool === 'rect') {
      rectStartRef.current = pt;
      setDraftAction(null);
      return;
    }
    const shortView = Math.max(1, Math.min(ev.currentTarget.clientWidth, ev.currentTarget.clientHeight));
    const radiusRatio = Math.max(0.008, (brushPx * 0.5) / shortView);
    strokeRef.current = [pt];
    setDraftAction({ type: 'brush', points: [pt], radiusRatio });
  };

  const handlePointerMove = (ev: React.PointerEvent<HTMLCanvasElement>) => {
    if (tool === 'rect' && rectStartRef.current) {
      const r = normalizeRect(rectStartRef.current, getPointerPoint(ev));
      setDraftAction(r ? { type: 'rect', region: r } : null);
      return;
    }
    if (tool === 'brush' && strokeRef.current) {
      const pt = getPointerPoint(ev);
      strokeRef.current = [...strokeRef.current, pt];
      const shortView = Math.max(1, Math.min(ev.currentTarget.clientWidth, ev.currentTarget.clientHeight));
      const radiusRatio = Math.max(0.008, (brushPx * 0.5) / shortView);
      setDraftAction({ type: 'brush', points: strokeRef.current, radiusRatio });
    }
  };

  const handlePointerUp = () => {
    if (tool === 'rect' && rectStartRef.current) {
      if (draftAction) setActions((prev) => [...prev, draftAction]);
      rectStartRef.current = null;
      setDraftAction(null);
      return;
    }
    if (tool === 'brush' && strokeRef.current) {
      if (draftAction) setActions((prev) => [...prev, draftAction]);
      strokeRef.current = null;
      setDraftAction(null);
    }
  };

  const handleDiagnose = async () => {
    const bmp = bitmapRef.current;
    if (!bmp) return;
    setDiagnosing(true);
    setErrorMsg(null);
    setStatusText('正在调用本地 Qwen3.8 视觉模型诊断缺陷与框选区域...');
    try {
      const { origDataUrl, annotatedDataUrl } = exportDiagnosticImages(bmp, actions);
      const res = await api.post<{ instruction?: string; engine?: string }>('/api/v1/director/image-repair-plan', {
        images: actions.length > 0 ? [origDataUrl, annotatedDataUrl] : [origDataUrl],
        region: combinedRegion ?? undefined,
        instruction: prompt.trim(),
        writer: writer || undefined,
      });
      const outInst = (res?.instruction || '').trim();
      if (!outInst) throw new Error('AI 未返回有效诊断指令，请手动输入修改要求');
      setPrompt(outInst);
      setStatusText('已完成 AI 智能缺陷诊断并补全修复指令（可按需微调后提交重绘）。');
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'AI 智能诊断失败');
      setStatusText('');
    } finally {
      setDiagnosing(false);
    }
  };

  const handleSubmitRepair = async () => {
    const bmp = bitmapRef.current;
    if (!bmp) return;
    if (actions.length === 0) {
      setErrorMsg('请先使用画笔涂抹或矩形框选需要局部重绘的区域');
      return;
    }
    if (!prompt.trim()) {
      setErrorMsg('请填写修改要求，或点击「AI 智能诊断缺陷」自动生成');
      return;
    }
    setErrorMsg(null);
    const maskDataUrl = exportSameSizeMaskPng(bmp.width, bmp.height, actions);

    if (onExportMask) {
      const { annotatedDataUrl } = exportDiagnosticImages(bmp, actions);
      onExportMask({ maskDataUrl, annotatedDataUrl, region: combinedRegion, prompt: prompt.trim() });
      return;
    }

    setRepairing(true);
    setCandidate(null);
    setStatusText('正在生成同尺寸 Alpha 遮罩并执行局部重绘与羽化融合...');
    try {
      const isCloudChannel = Boolean(channel && channel !== 'qwen_image_edit' && channel !== 'local' && channel !== 'srvor_local');
      const editBody: Record<string, unknown> = {
        prompt: prompt.trim(),
        channel: channel || 'qwen_image_edit',
        mask: maskDataUrl,
        preserve_outside: preserveOutside,
        feather_px: featherPx,
        n: 1,
        aspect_ratio: isCloudChannel ? aspectRatio || undefined : undefined,
        lora_id: loraId || undefined,
        lora_scale: loraId ? loraScale : undefined,
        sync: true,
      };
      if (assetId && !assetId.startsWith('local_')) {
        editBody.reference_asset_ids = [assetId];
      } else {
        editBody.images_base64 = [bitmapToPngDataUrl(bmp)];
      }
      const res = await api.post<{
        task_id?: string;
        assets?: Array<{ id?: string; asset_id?: string; url?: string }>;
      }>('/api/v1/images/edit', editBody);

      const firstAsset = res?.assets?.[0];
      const repairedAssetId = firstAsset?.id || firstAsset?.asset_id || '';
      const repairedUrl =
        firstAsset?.url ||
        (repairedAssetId ? `/api/v1/assets/${encodeURIComponent(repairedAssetId)}/download?inline=1` : '');
      if (!repairedUrl) throw new Error('局部重绘已完成但未返回有效成片地址');

      setStatusText('局部重绘完成，正在调用 AI 解剖结构对比复审修复前后画面...');
      let review: ImageMaskReviewResult = { decision: 'uncertain', reason: '未收到有效复审反馈' };
      try {
        const [beforeJpg, afterJpg] = await Promise.all([
          exportReviewJpegDataUrl(imageUrl, 768),
          exportReviewJpegDataUrl(repairedUrl, 768),
        ]);
        const revRes = await api.post<ImageMaskReviewResult>('/api/v1/director/image-repair-review', {
          images: [beforeJpg, afterJpg],
          instruction: prompt.trim(),
          writer: writer || undefined,
        });
        if (revRes && ['pass', 'fail', 'uncertain'].includes(revRes.decision)) {
          review = revRes;
        }
      } catch (revErr) {
        review = {
          decision: 'uncertain',
          reason: revErr instanceof Error ? revErr.message : 'AI 复审服务暂不可用，请人工比对结果',
        };
      }

      if (review.decision === 'pass' && autoApplyOnPass && onApplied) {
        await onApplied({
          taskId: res?.task_id,
          assetId: repairedAssetId || undefined,
          imageUrl: repairedUrl,
          prompt: prompt.trim(),
          maskDataUrl,
          region: combinedRegion,
          review,
        });
        onClose();
        return;
      }

      setCandidate({
        taskId: res?.task_id,
        assetId: repairedAssetId || undefined,
        imageUrl: repairedUrl,
        maskDataUrl,
        review,
      });
      setStatusText(
        review.decision === 'pass'
          ? 'AI 复审通过（pass）：可点击「确认采用修复结果」回填，或继续微调。'
          : `AI 复审结论（${review.decision}）：尚未自动回填，请核对对比图后决定是否采用或重试。`,
      );
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '局部遮罩重绘失败');
      setStatusText('');
    } finally {
      setRepairing(false);
    }
  };

  if (!open) return null;

  const busy = diagnosing || repairing;
  const authPreviewUrl = (u: string) => {
    if (!u || !u.startsWith('/api/v1/assets/') || u.includes('token=')) return u;
    try {
      const tok = window.localStorage.getItem('opc-auth-token');
      return tok ? `${u}${u.includes('?') ? '&' : '?'}token=${encodeURIComponent(tok)}` : u;
    } catch {
      return u;
    }
  };

  const handleConfirmApply = async () => {
    if (!candidate || !onApplied) return;
    await onApplied({
      taskId: candidate.taskId,
      assetId: candidate.assetId,
      imageUrl: candidate.imageUrl,
      prompt: prompt.trim(),
      maskDataUrl: candidate.maskDataUrl,
      region: combinedRegion,
      review: candidate.review,
    });
    onClose();
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={title}
      className="fixed inset-0 z-[72] flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm"
      onClick={() => !busy && onClose()}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card flex max-h-[92vh] w-full max-w-5xl flex-col overflow-hidden rounded-2xl shadow-[var(--shadow-popover)]"
      >
        <div className="flex items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div>
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">{title}</h3>
            <p className="mt-0.5 text-[11px] text-[var(--text-muted)]">{subtitle}</p>
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            aria-label="关闭局部遮罩修图弹窗"
            className="rounded-lg p-1.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-40"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="grid flex-1 grid-cols-1 gap-4 overflow-y-auto p-5 lg:grid-cols-12">
          <div className="space-y-3 lg:col-span-7">
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2">
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => setTool('brush')}
                  className={`inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-xs font-medium ${
                    tool === 'brush'
                      ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                      : 'bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  <Brush className="h-3.5 w-3.5" />
                  <span>画笔涂抹</span>
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => setTool('rect')}
                  className={`inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-xs font-medium ${
                    tool === 'rect'
                      ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                      : 'bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  <RectIcon className="h-3.5 w-3.5" />
                  <span>矩形框选</span>
                </button>
              </div>

              {tool === 'brush' && (
                <label className="flex items-center gap-2 text-xs text-[var(--text-secondary)]">
                  <span>笔刷 {brushPx}px</span>
                  <input
                    type="range"
                    min={8}
                    max={120}
                    step={2}
                    value={brushPx}
                    disabled={busy}
                    onChange={(e) => setBrushPx(Number(e.target.value))}
                    className="w-24 accent-[var(--accent)]"
                  />
                </label>
              )}

              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  disabled={busy || actions.length === 0}
                  onClick={() => setActions((prev) => prev.slice(0, -1))}
                  className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-40"
                >
                  <Undo2 className="h-3.5 w-3.5" />
                  <span>撤销</span>
                </button>
                <button
                  type="button"
                  disabled={!imgSize}
                  onClick={() => setLightboxState({ open: true, mode: 'orig', initialCompare: 'before' })}
                  className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-40"
                >
                  <ZoomIn className="h-3.5 w-3.5" />
                  <span>放大原图</span>
                </button>
                <button
                  type="button"
                  disabled={busy || actions.length === 0}
                  onClick={() => setActions([])}
                  className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--status-err)] disabled:opacity-40"
                >
                  <Eraser className="h-3.5 w-3.5" />
                  <span>清除</span>
                </button>
              </div>
            </div>
            <div className="relative flex min-h-[260px] items-center justify-center overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-2">
              {loadingImg && (
                <div className="flex items-center gap-2 text-xs text-[var(--text-muted)]">
                  <Loader2 className="h-4 w-4 animate-spin text-[var(--accent)]" /> 加载原图画布...
                </div>
              )}
              <canvas
                ref={canvasRef}
                onPointerDown={handlePointerDown}
                onPointerMove={handlePointerMove}
                onPointerUp={handlePointerUp}
                onPointerCancel={handlePointerUp}
                style={{ touchAction: 'none' }}
                className={`max-h-[52vh] max-w-full cursor-crosshair rounded-lg object-contain ${loadingImg ? 'hidden' : 'block'}`}
              />
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--text-muted)]">
              <span>
                原图尺寸：{imgSize ? `${imgSize.w} × ${imgSize.h}px` : '读取中'}
              </span>
              <span className="font-mono">
                {combinedRegion
                  ? `region {x:${Math.round(combinedRegion.x * 100)}%, y:${Math.round(combinedRegion.y * 100)}%, w:${Math.round(combinedRegion.width * 100)}%, h:${Math.round(combinedRegion.height * 100)}%}`
                  : '尚未涂抹或框选局部区域'}
              </span>
            </div>
          </div>

          <div className="flex flex-col justify-between space-y-3 lg:col-span-5">
            <div className="space-y-3">
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-semibold text-[var(--text-primary)]">局部修改指令</span>
                <button
                  type="button"
                  disabled={busy || !imgSize}
                  onClick={() => void handleDiagnose()}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent)] hover:opacity-90 disabled:opacity-45"
                >
                  {diagnosing ? <Loader2 className="h-3 w-3 animate-spin" /> : <Sparkles className="h-3 w-3" />}
                  <span>AI 智能诊断缺陷</span>
                </button>
              </div>

              <textarea
                rows={4}
                maxLength={2000}
                disabled={busy}
                value={prompt}
                onChange={(e) => setPrompt(e.target.value)}
                placeholder="描述框选/涂抹区域要修改的内容，如：删除多余手指、修正手部自然握持姿态、替换为金属质感纽扣..."
                className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed"
              />

              <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
                <label className="flex cursor-pointer items-center justify-between gap-2">
                  <span className="text-[var(--text-primary)]">合成时 100% 保留遮罩外原图像素</span>
                  <input
                    type="checkbox"
                    checked={preserveOutside}
                    disabled={busy}
                    onChange={(e) => setPreserveOutside(e.target.checked)}
                    className="accent-[var(--accent)]"
                  />
                </label>
                {preserveOutside && (
                  <label className="flex items-center justify-between gap-2 text-[11px] text-[var(--text-secondary)]">
                    <span>边缘羽化半径 ({featherPx}px)</span>
                    <input
                      type="range"
                      min={0}
                      max={24}
                      step={1}
                      value={featherPx}
                      disabled={busy}
                      onChange={(e) => setFeatherPx(Number(e.target.value))}
                      className="w-28 accent-[var(--accent)]"
                    />
                  </label>
                )}
              </div>
              {candidate && (
                <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="text-xs font-semibold text-[var(--text-primary)]">AI 复审对比结果</span>
                    {candidate.review && (
                      <span
                        className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 font-mono text-[10px] font-semibold ${
                          candidate.review.decision === 'pass'
                            ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                            : candidate.review.decision === 'fail'
                              ? 'bg-[var(--status-err-soft)] text-[var(--status-err)]'
                              : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
                        }`}
                      >
                        {candidate.review.decision === 'pass' ? (
                          <CheckCircle2 className="h-3 w-3" />
                        ) : candidate.review.decision === 'fail' ? (
                          <AlertTriangle className="h-3 w-3" />
                        ) : (
                          <HelpCircle className="h-3 w-3" />
                        )}
                        <span>{candidate.review.decision.toUpperCase()}</span>
                      </span>
                    )}
                  </div>

                  {candidate.review?.reason && (
                    <p className="text-[11px] leading-relaxed text-[var(--text-secondary)]">
                      {candidate.review.reason}
                    </p>
                  )}

                  <div className="grid grid-cols-2 gap-2">
                    <figure className="space-y-1">
                      <button
                        type="button"
                        onClick={() => setLightboxState({ open: true, mode: 'compare', initialCompare: 'before' })}
                        className="group relative block w-full overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)]"
                      >
                        <img
                          src={authPreviewUrl(imageUrl)}
                          alt="修复前"
                          className="max-h-44 w-full object-contain"
                        />
                        <span className="absolute right-1.5 top-1.5 hidden items-center gap-1 rounded bg-black/70 px-1.5 py-0.5 text-[10px] text-white group-hover:inline-flex">
                          <ZoomIn className="h-3 w-3" /> 放大对比
                        </span>
                      </button>
                      <figcaption className="text-center text-[10px] text-[var(--text-muted)]">修复前原图（点击放大）</figcaption>
                    </figure>
                    <figure className="space-y-1">
                      <button
                        type="button"
                        onClick={() => setLightboxState({ open: true, mode: 'compare', initialCompare: 'split' })}
                        className="group relative block w-full overflow-hidden rounded-lg border border-[var(--accent-border)] bg-[var(--bg-input)]"
                      >
                        <img
                          src={authPreviewUrl(candidate.imageUrl)}
                          alt="局部重绘结果"
                          className="max-h-44 w-full object-contain"
                        />
                        <span className="absolute right-1.5 top-1.5 hidden items-center gap-1 rounded bg-black/70 px-1.5 py-0.5 text-[10px] text-white group-hover:inline-flex">
                          <ZoomIn className="h-3 w-3" /> 放大对比
                        </span>
                      </button>
                      <figcaption className="text-center text-[10px] text-[var(--accent)]">局部重绘结果（点击放大）</figcaption>
                    </figure>
                  </div>
                </div>
              )}

              {statusText && (
                <div role="status" className="rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-[11px] text-[var(--text-primary)]">
                  {statusText}
                </div>
              )}
              {errorMsg && (
                <div role="alert" className="rounded-lg border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-[11px] text-[var(--status-err)]">
                  {errorMsg}
                </div>
              )}
            </div>

            <div className="flex flex-wrap items-center justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
              <button
                type="button"
                disabled={busy}
                onClick={onClose}
                className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3.5 py-2 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-45"
              >
                取消
              </button>
              <button
                type="button"
                disabled={busy || actions.length === 0 || !prompt.trim()}
                onClick={() => void handleSubmitRepair()}
                className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-45"
              >
                {repairing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Wand2 className="h-3.5 w-3.5" />}
                <span>{onExportMask ? '确认遮罩并继续' : '提交局部重绘'}</span>
              </button>
              {candidate && onApplied && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void handleConfirmApply()}
                  className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--status-ok)] bg-[var(--status-ok-soft)] px-3.5 py-2 text-xs font-semibold text-[var(--status-ok)] hover:opacity-90 disabled:opacity-45"
                >
                  <CheckCircle2 className="h-3.5 w-3.5" />
                  <span>确认采用此结果</span>
                </button>
              )}
            </div>
          </div>
        </div>
      </div>
      <ImageCompareLightboxModal
        open={lightboxState.open}
        title={lightboxState.mode === 'compare' && candidate ? '局部修图前后高清对比' : '修复原图高清预览'}
        items={lightboxState.mode === 'orig' ? [{ url: imageUrl, label: '修复前原图' }] : []}
        comparePair={
          lightboxState.mode === 'compare' && candidate
            ? {
                beforeUrl: imageUrl,
                beforeLabel: '修复前原图',
                afterUrl: candidate.imageUrl,
                afterLabel: '局部重绘结果',
              }
            : null
        }
        initialCompareMode={lightboxState.initialCompare}
        onClose={() => setLightboxState((prev) => ({ ...prev, open: false }))}
      />
    </div>
  );
};


