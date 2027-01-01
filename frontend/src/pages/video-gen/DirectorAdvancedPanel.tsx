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

/** 节点参数与新版导演台增强面板：FaceRefine / 动态尾片惯性接力 / 预览画布/Shift/清显存，二期参数折叠置灰 */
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
          <div className="grid grid-cols-1 gap-2.5 md:grid-cols-2">
            <label className="flex items-start gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5 text-xs">
              <input type="checkbox" checked={enhancements.faceRefine} onChange={(e) => onEnhancementsChange({ faceRefine: e.target.checked })} className="mt-0.5 accent-[var(--accent)]" />
              <div>
                <div className="font-semibold text-[var(--text-primary)]">FaceRefine 人脸精修</div>
                <div className="text-[10px] text-[var(--text-muted)]">人物写实与皮肤发丝纹理强化，中近景镜头推荐开启</div>
              </div>
            </label>

            <label className="flex items-start gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5 text-xs">
              <input
                type="checkbox"
                checked={Boolean(enhancements.tailClipInertia)}
                onChange={(e) => onEnhancementsChange({ tailClipInertia: e.target.checked })}
                className="mt-0.5 accent-[var(--accent)]"
              />
              <div>
                <div className="font-semibold text-[var(--text-primary)]">动态尾片惯性接力（实验）</div>
                <div className="text-[10px] text-[var(--text-muted)]">多段续写时附加前段末尾动态视频片段，延续运镜与动作速度</div>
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
              <span className="text-[10px] text-[var(--text-secondary)]">采样步数 (Steps)</span>
              <input type="number" min={1} max={50} value={advanced.steps} onChange={(e) => onAdvancedChange({ steps: Number(e.target.value) || 21 })} className="studio-input w-full rounded-lg px-2 py-1 font-mono text-[11px]" />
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
                <option value="max">max · 强力锁五官肢体结构 (推荐)</option>
                <option value="balanced">balanced · 均衡防液化</option>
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
              <span className="text-[10px] text-[var(--text-secondary)]">参考图比例适配</span>
              <select value={advanced.referenceFitMode} onChange={(e) => onAdvancedChange({ referenceFitMode: e.target.value as DirectorAdvancedParams['referenceFitMode'] })} className="studio-input w-full rounded-lg px-2 py-1 text-[11px]">
                <option value="auto">智能自动（扩图 / 裁剪防压扁）</option>
                <option value="outpaint">AI 智能扩图（补全背景保主体）</option>
                <option value="smart_crop">主体智能裁剪（VLM 避头裁切）</option>
                <option value="none">保持原图直传</option>
              </select>
            </label>
          </div>

          {/* 推理引擎二期支持参数默认收起并置灰，避免误导用户以为已接入当前 SRVOR 管线 */}
          <details className="rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-2 text-xs">
            <summary className="cursor-pointer select-none text-[11px] font-medium text-[var(--text-muted)]">
              推理引擎二期支持（CFG / SelfLift / Semantic Bridge / ContextFrames · 当前引擎暂未接入）
            </summary>
            <div className="mt-2.5 grid grid-cols-1 gap-2 opacity-55 md:grid-cols-2 xl:grid-cols-4">
              <label className="space-y-1 rounded-lg border border-[var(--border-subtle)] p-2">
                <span className="text-[10px] font-semibold text-[var(--text-secondary)]">CFG 引导系数 · 推理引擎二期支持</span>
                <input type="number" disabled value={advanced.cfg} className="studio-input w-full cursor-not-allowed rounded-lg px-2 py-1 font-mono text-[11px]" />
              </label>
              <label className="flex cursor-not-allowed items-start gap-2 rounded-lg border border-[var(--border-subtle)] p-2">
                <input type="checkbox" disabled checked={false} className="mt-0.5" />
                <div>
                  <div className="font-semibold text-[var(--text-secondary)]">SelfLift 渐进采样 · 推理引擎二期支持</div>
                  <div className="text-[10px] text-[var(--text-muted)]">需推理引擎二期集成潜空间残差升频，当前不可用</div>
                </div>
              </label>
              <label className="flex cursor-not-allowed items-start gap-2 rounded-lg border border-[var(--border-subtle)] p-2">
                <input type="checkbox" disabled checked={false} className="mt-0.5" />
                <div>
                  <div className="font-semibold text-[var(--text-secondary)]">Semantic Bridge · 推理引擎二期支持</div>
                  <div className="text-[10px] text-[var(--text-muted)]">
                    {semanticAllowed ? '需推理引擎二期开放语义桥接适配器' : '仅限 T2V/I2V/FL2V 且需二期支持'}
                  </div>
                </div>
              </label>
              <label className="space-y-1 rounded-lg border border-[var(--border-subtle)] p-2">
                <span className="text-[10px] font-semibold text-[var(--text-secondary)]">引导上下文 · 推理引擎二期支持</span>
                <select disabled value={advanced.contextFrames} className="studio-input w-full cursor-not-allowed rounded-lg px-2 py-1 font-mono text-[11px]">
                  {CONTEXT_FRAME_OPTIONS.map((f) => <option key={f} value={f}>{f} 帧（二期支持）</option>)}
                </select>
              </label>
            </div>
          </details>
        </div>
      )}
    </div>
  );
};
