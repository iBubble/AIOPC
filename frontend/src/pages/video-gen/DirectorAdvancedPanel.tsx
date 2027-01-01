import React from 'react';
import { Sliders } from 'lucide-react';
import {
  CONTEXT_FRAME_OPTIONS,
  SAMPLER_OPTIONS,
  SCHEDULER_OPTIONS,
  SEMANTIC_BRIDGE_MODES,
  SHORT_EDGE_OPTIONS,
} from './constants';
import type { DirectorAdvancedParams, DirectorEnhancements, DirectorMode } from './types';

interface DirectorAdvancedPanelProps {
  open: boolean;
  mode: DirectorMode;
  enhancements: DirectorEnhancements;
  advanced: DirectorAdvancedParams;
  onToggleOpen: () => void;
  onEnhancementsChange: (patch: Partial<DirectorEnhancements>) => void;
  onAdvancedChange: (patch: Partial<DirectorAdvancedParams>) => void;
}

/** 节点参数与新版导演台增强面板：SelfLift / Semantic Bridge(按模式防呆+0~1) / FaceRefine / 预览画布/Shift/CFG/清显存 */
export const DirectorAdvancedPanel: React.FC<DirectorAdvancedPanelProps> = ({
  open,
  mode,
  enhancements,
  advanced,
  onToggleOpen,
  onEnhancementsChange,
  onAdvancedChange,
}) => {
  const semanticAllowed = SEMANTIC_BRIDGE_MODES.includes(mode);

  return (
    <div className="border-t border-[var(--border-subtle)] pt-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <button
          type="button"
          onClick={onToggleOpen}
          className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--accent)] hover:underline"
        >
          <Sliders className="h-3.5 w-3.5" />
          <span>{open ? '收起节点参数与新版导演台增强' : '展开节点参数与新版导演台增强'}</span>
        </button>
        <div className="flex flex-wrap items-center gap-2 text-[11px]">
          <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-0.5">
            <input type="checkbox" checked={enhancements.runSelectEnabled} onChange={(e) => onEnhancementsChange({ runSelectEnabled: e.target.checked })} className="accent-[var(--accent)]" />
            <span className="font-medium text-[var(--text-primary)]">选择运行段落（局部重跑）</span>
          </label>
          <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-0.5">
            <input type="checkbox" checked={enhancements.cleanVram} onChange={(e) => onEnhancementsChange({ cleanVram: e.target.checked })} className="accent-[var(--accent)]" />
            <span className="text-[var(--text-secondary)]">段间清理显存</span>
          </label>
          <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-0.5">
            <input type="checkbox" checked={enhancements.livePreview} onChange={(e) => onEnhancementsChange({ livePreview: e.target.checked })} className="accent-[var(--accent)]" />
            <span className="text-[var(--text-secondary)]">预览画布实时渲染</span>
          </label>
        </div>
      </div>

      {open && (
        <div className="mt-3 space-y-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
          <div className="grid grid-cols-1 gap-2.5 md:grid-cols-3">
            <label className="flex items-start gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5 text-xs">
              <input type="checkbox" checked={enhancements.selfLift} onChange={(e) => onEnhancementsChange({ selfLift: e.target.checked })} className="mt-0.5 accent-[var(--accent)]" />
              <div>
                <div className="font-semibold text-[var(--text-primary)]">SelfLift 渐进采样</div>
                <div className="text-[10px] text-[var(--text-muted)]">低清起步、3D 放大后高清收尾，启用 Euler 精修纹理</div>
              </div>
            </label>

            <div className={`rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5 text-xs ${!semanticAllowed ? 'opacity-55' : ''}`}>
              <label className="flex items-start gap-2">
                <input
                  type="checkbox"
                  disabled={!semanticAllowed}
                  checked={semanticAllowed && enhancements.semanticBridge}
                  onChange={(e) => onEnhancementsChange({ semanticBridge: e.target.checked })}
                  className="mt-0.5 accent-[var(--accent)]"
                />
                <div>
                  <div className="font-semibold text-[var(--text-primary)]">Semantic Bridge 语义桥</div>
                  <div className="text-[10px] text-[var(--text-muted)]">
                    {semanticAllowed ? '强化多主体与道具关系（0–1 强度）' : '按模式防呆：仅限 T2V / I2V / FL2V'}
                  </div>
                </div>
              </label>
              {semanticAllowed && enhancements.semanticBridge && (
                <div className="mt-2 flex items-center gap-2">
                  <input type="range" min={0} max={1} step={0.05} value={enhancements.semanticBridgeStrength} onChange={(e) => onEnhancementsChange({ semanticBridgeStrength: Number(e.target.value) })} className="h-1.5 flex-1 accent-[var(--accent)]" />
                  <span className="w-9 text-right font-mono text-[11px] text-[var(--accent)]">{enhancements.semanticBridgeStrength.toFixed(2)}</span>
                </div>
              )}
            </div>

            <label className="flex items-start gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5 text-xs">
              <input type="checkbox" checked={enhancements.faceRefine} onChange={(e) => onEnhancementsChange({ faceRefine: e.target.checked })} className="mt-0.5 accent-[var(--accent)]" />
              <div>
                <div className="font-semibold text-[var(--text-primary)]">FaceRefine 人脸精修</div>
                <div className="text-[10px] text-[var(--text-muted)]">五官区域二次精修贴回，小脸镜头推荐开启</div>
              </div>
            </label>
          </div>

          <div className="grid grid-cols-2 gap-2.5 text-xs sm:grid-cols-3 lg:grid-cols-5">
            <label className="space-y-1">
              <span className="text-[10px] text-[var(--text-secondary)]">内部预览画布</span>
              <select value={advanced.shortEdge} onChange={(e) => onAdvancedChange({ shortEdge: Number(e.target.value) })} className="studio-input w-full rounded-lg px-2 py-1 text-[11px]">
                {SHORT_EDGE_OPTIONS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
              </select>
            </label>
            <label className="space-y-1">
              <span className="text-[10px] text-[var(--text-secondary)]">帧率 (fps)</span>
              <input type="number" min={12} max={60} value={advanced.fps} onChange={(e) => onAdvancedChange({ fps: Number(e.target.value) || 24 })} className="studio-input w-full rounded-lg px-2 py-1 font-mono text-[11px]" />
            </label>
            <label className="space-y-1">
              <span className="text-[10px] text-[var(--text-secondary)]">CFG</span>
              <input type="number" min={0.5} max={20} step={0.1} value={advanced.cfg} onChange={(e) => onAdvancedChange({ cfg: Number(e.target.value) })} className="studio-input w-full rounded-lg px-2 py-1 font-mono text-[11px]" />
            </label>
            <label className="space-y-1">
              <span className="text-[10px] text-[var(--text-secondary)]">采样步数 (Steps)</span>
              <input type="number" min={1} max={50} value={advanced.steps} onChange={(e) => onAdvancedChange({ steps: Number(e.target.value) || 9 })} className="studio-input w-full rounded-lg px-2 py-1 font-mono text-[11px]" />
            </label>
            <label className="space-y-1">
              <span className="text-[10px] text-[var(--text-secondary)]">声音策略</span>
              <select value={advanced.soundMode} onChange={(e) => onAdvancedChange({ soundMode: e.target.value as DirectorAdvancedParams['soundMode'] })} className="studio-input w-full rounded-lg px-2 py-1 text-[11px]">
                <option value="ambient">仅环境拟音·禁乱码人声与杂音 (推荐)</option>
                <option value="generate">生成原生声音 (含人声对白时选)</option>
                <option value="original">保留源视频原声</option>
                <option value="mute">静音输出</option>
              </select>
            </label>
            <label className="space-y-1">
              <span className="text-[10px] text-[var(--text-secondary)]">反液化防畸变</span>
              <select value={advanced.antiLiquify} onChange={(e) => onAdvancedChange({ antiLiquify: e.target.value as DirectorAdvancedParams['antiLiquify'] })} className="studio-input w-full rounded-lg px-2 py-1 text-[11px]">
                <option value="balanced">balanced · 均衡防液化 (推荐)</option>
                <option value="max">max · 强力锁五官肢体结构</option>
                <option value="off">off · 关闭 (极速优先)</option>
              </select>
            </label>
            <label className="space-y-1">
              <span className="text-[10px] text-[var(--text-secondary)]">采样器 (Sampler)</span>
              <select value={advanced.samplerMode} onChange={(e) => onAdvancedChange({ samplerMode: e.target.value })} className="studio-input w-full rounded-lg px-2 py-1 font-mono text-[11px]">
                {SAMPLER_OPTIONS.map((s) => <option key={s} value={s}>{s}</option>)}
              </select>
            </label>
            <label className="space-y-1">
              <span className="text-[10px] text-[var(--text-secondary)]">调度器 (Scheduler)</span>
              <select value={advanced.scheduler} onChange={(e) => onAdvancedChange({ scheduler: e.target.value })} className="studio-input w-full rounded-lg px-2 py-1 font-mono text-[11px]">
                {SCHEDULER_OPTIONS.map((s) => <option key={s} value={s}>{s}</option>)}
              </select>
            </label>
            <label className="space-y-1">
              <span className="text-[10px] text-[var(--text-secondary)]">Video Shift</span>
              <input type="number" min={0.1} max={50} step={0.1} value={advanced.flowShift} onChange={(e) => onAdvancedChange({ flowShift: Number(e.target.value) })} className="studio-input w-full rounded-lg px-2 py-1 font-mono text-[11px]" />
            </label>
            <label className="space-y-1">
              <span className="text-[10px] text-[var(--text-secondary)]">Audio Shift</span>
              <input type="number" min={0.1} max={50} step={0.1} value={advanced.audioFlowShift} onChange={(e) => onAdvancedChange({ audioFlowShift: Number(e.target.value) })} className="studio-input w-full rounded-lg px-2 py-1 font-mono text-[11px]" />
            </label>
            <label className="space-y-1">
              <span className="text-[10px] text-[var(--text-secondary)]">引导上下文</span>
              <select value={advanced.contextFrames} onChange={(e) => onAdvancedChange({ contextFrames: Number(e.target.value) as 5 | 22 | 39 | 56 })} className="studio-input w-full rounded-lg px-2 py-1 font-mono text-[11px]">
                {CONTEXT_FRAME_OPTIONS.map((f) => <option key={f} value={f}>{f} 帧</option>)}
              </select>
            </label>
            <label className="space-y-1">
              <span className="text-[10px] text-[var(--text-secondary)]">参考图比例适配</span>
              <select value={advanced.referenceFitMode} onChange={(e) => onAdvancedChange({ referenceFitMode: e.target.value as DirectorAdvancedParams['referenceFitMode'] })} className="studio-input w-full rounded-lg px-2 py-1 text-[11px]">
                <option value="auto">智能自动（扩图 / 裁剪防压扁）</option>
                <option value="outpaint">AI 智能扩图（补全背景保主体）</option>
                <option value="smart_crop">主体智能裁剪（VLM 避头裁切）</option>
                <option value="none">保持原图直传</option>
              </select>
            </label>
          </div>
        </div>
      )}
    </div>
  );
};
