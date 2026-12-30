import React, { useEffect, useState } from 'react';
import { ChevronDown, ChevronUp, Sliders, Sparkles } from 'lucide-react';
import { fetchPromptCraftList, type PromptCraftItem } from '@/lib/promptCraftApi';

export interface ThreeAxisState {
  pressure: number;
  amplitude: number;
  control: number;
}

interface AiWriteCraftPanelProps {
  emotionArcId: string;
  cameraCraftId: string;
  threeAxis: ThreeAxisState;
  enabled: boolean;
  onEnabledChange: (v: boolean) => void;
  onEmotionArcChange: (id: string) => void;
  onCameraCraftChange: (id: string) => void;
  onThreeAxisChange: (next: ThreeAxisState) => void;
}

/** 可折叠的表演与运镜技法增强区：32组情绪弧线 + 运镜蓝本 + FACS 三轴滑块 */
export const AiWriteCraftPanel: React.FC<AiWriteCraftPanelProps> = ({
  emotionArcId,
  cameraCraftId,
  threeAxis,
  enabled,
  onEnabledChange,
  onEmotionArcChange,
  onCameraCraftChange,
  onThreeAxisChange,
}) => {
  const [open, setOpen] = useState(false);
  const [arcs, setArcs] = useState<PromptCraftItem[]>([]);
  const [cams, setCams] = useState<PromptCraftItem[]>([]);

  useEffect(() => {
    if (!open || (arcs.length > 0 && cams.length > 0)) return;
    fetchPromptCraftList({ domain: 'emotion_arc', page: 1, page_size: 40 })
      .then((res) => setArcs(res.items))
      .catch(() => undefined);
    fetchPromptCraftList({ domain: 'camera_movement', page: 1, page_size: 60 })
      .then((res) => setCams(res.items))
      .catch(() => undefined);
  }, [open, arcs.length, cams.length]);

  const gap = threeAxis.pressure - threeAxis.amplitude;
  const gapHint =
    gap >= 2 && threeAxis.control >= 4
      ? '高内在压力 + 高克制：AI 将注入微表情泄漏（眼神闪烁/抿唇/吞咽/呼吸顿挫）'
      : threeAxis.amplitude >= 4
        ? '强外放表达：AI 将强化肢体动作与表情顶点释放'
        : '自然平衡表演节奏';

  return (
    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-xs">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="flex w-full items-center justify-between px-3 py-2 text-left"
      >
        <span className="inline-flex items-center gap-1.5 font-medium text-[var(--text-primary)]">
          <Sliders className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span>真人感表演与运镜增强（32 组情绪弧线 · 三轴控制）</span>
          {enabled && (
            <span className="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 text-[10px] text-[var(--accent)]">
              已启用
            </span>
          )}
        </span>
        {open ? <ChevronUp className="h-3.5 w-3.5 text-[var(--text-muted)]" /> : <ChevronDown className="h-3.5 w-3.5 text-[var(--text-muted)]" />}
      </button>

      {open && (
        <div className="space-y-3 border-t border-[var(--border-subtle)] p-3">
          <label className="flex cursor-pointer items-center gap-2">
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => onEnabledChange(e.target.checked)}
              className="accent-[var(--accent)]"
            />
            <span className="text-[11px] font-medium text-[var(--text-primary)]">
              向 AI 写作注入选定的情绪弧线、运镜模板与 FACS 三轴表演控制
            </span>
          </label>

          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <label className="space-y-1">
              <span className="text-[11px] text-[var(--text-secondary)]">情绪弧线蓝本 (32 组)</span>
              <select
                value={emotionArcId}
                onChange={(e) => { onEmotionArcChange(e.target.value); if (e.target.value) onEnabledChange(true); }}
                className="studio-input w-full rounded-lg px-2 py-1.5 text-[11px]"
              >
                <option value="">自动匹配（不指定弧线）</option>
                {arcs.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.category} · {a.sub_category || a.title}
                  </option>
                ))}
              </select>
            </label>

            <label className="space-y-1">
              <span className="text-[11px] text-[var(--text-secondary)]">运镜技法参考</span>
              <select
                value={cameraCraftId}
                onChange={(e) => { onCameraCraftChange(e.target.value); if (e.target.value) onEnabledChange(true); }}
                className="studio-input w-full rounded-lg px-2 py-1.5 text-[11px]"
              >
                <option value="">自动调度（按剧情决定）</option>
                {cams.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.category} · {c.title}
                  </option>
                ))}
              </select>
            </label>
          </div>

          <div className="space-y-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5">
            <div className="flex items-center justify-between text-[11px]">
              <span className="inline-flex items-center gap-1 font-medium text-[var(--text-primary)]">
                <Sparkles className="h-3 w-3 text-[var(--accent)]" />
                三轴控制
              </span>
              <span className="text-[10px] text-[var(--accent)]">{gapHint}</span>
            </div>
            <div className="grid grid-cols-3 gap-2">
              {([
                ['pressure', '内在压力'],
                ['amplitude', '外在幅度'],
                ['control', '自我控制'],
              ] as const).map(([key, label]) => (
                <label key={key} className="space-y-0.5 text-[10px]">
                  <div className="flex justify-between text-[var(--text-secondary)]">
                    <span>{label}</span>
                    <span className="font-mono font-semibold text-[var(--text-primary)]">{threeAxis[key]}/5</span>
                  </div>
                  <input
                    type="range"
                    min={1}
                    max={5}
                    value={threeAxis[key]}
                    onChange={(e) => {
                      onThreeAxisChange({ ...threeAxis, [key]: Number(e.target.value) });
                      onEnabledChange(true);
                    }}
                    className="w-full accent-[var(--accent)]"
                  />
                </label>
              ))}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
