import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Dices, Film, Play, Sparkles, UserRound, Volume2 } from 'lucide-react';
import { AtMentionComposer } from '@/components/common/AtMentionComposer';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import type { TaskRecord } from '@/types/api';
import { fetchReplicaResources, submitWhiteModelReplica } from './api';
import {
  buildMentionOptions,
  type AspectLockPolicy,
  type CharacterSummary,
  type MotionSummary,
} from './types';

interface WhiteModelTabProps {
  initialMotionId?: string;
  tasks: TaskRecord[];
  onTaskCreated: (task: TaskRecord) => void;
  onCancelTask: (task: TaskRecord) => void;
  onRetryTask: (task: TaskRecord) => void;
}

export const WhiteModelTab: React.FC<WhiteModelTabProps> = ({
  initialMotionId,
  tasks,
  onTaskCreated,
  onCancelTask,
  onRetryTask,
}) => {
  const [characters, setCharacters] = useState<CharacterSummary[]>([]);
  const [motions, setMotions] = useState<MotionSummary[]>([]);
  const [selectedCharId, setSelectedCharId] = useState('');
  const [selectedMotionId, setSelectedMotionId] = useState(initialMotionId || '');
  const [prompt, setPrompt] = useState('');
  const [keepMotionAudio, setKeepMotionAudio] = useState(true);
  const [aspectPolicy, setAspectPolicy] = useState<AspectLockPolicy>('follow_motion');
  const [consistency, setConsistency] = useState(0.85);
  const [seed, setSeed] = useState(20261216);
  const [submitting, setSubmitting] = useState(false);
  const [notice, setNotice] = useState('');

  const loadResources = useCallback(() => {
    void fetchReplicaResources().then((res) => {
      setCharacters(res.characters);
      setMotions(res.motions);
      const defaultChar = res.characters[0];
      const targetMotion = res.motions.find((m) => m.id === initialMotionId) || res.motions[0];
      if (defaultChar) setSelectedCharId((prev) => prev || defaultChar.id);
      if (targetMotion) {
        setSelectedMotionId((prev) => prev || targetMotion.id);
        if (initialMotionId) {
          const charTok = defaultChar ? `@[character:${defaultChar.id}|${defaultChar.name}] ` : '';
          setPrompt((prev) =>
            prev || `${charTok}参考 @[motion:${targetMotion.id}|${targetMotion.name}] 的完整全身动作与镜头节奏，保持人物脸部与服饰高一致性。`,
          );
          setNotice(`已从视频分析动作库自动带入白模资产「${targetMotion.name}」`);
        }
      }
    });
  }, [initialMotionId]);

  useEffect(() => {
    loadResources();
  }, [loadResources]);

  useAuthRefresh(loadResources);

  const mentionOptions = useMemo(() => buildMentionOptions(characters, motions), [characters, motions]);

  const appendToken = (type: 'character' | 'motion', id: string, label: string) => {
    const token = `@[${type}:${id}|${label}]`;
    setPrompt((prev) => (prev.includes(token) ? prev : `${prev ? `${prev.trim()} ` : ''}${token} `));
  };

  const handleSubmit = async () => {
    setSubmitting(true);
    setNotice('');
    try {
      const res = await submitWhiteModelReplica({
        prompt: prompt.trim() || '按所选 @角色 与 @白模 执行全身动作迁移复刻',
        character_id: selectedCharId || undefined,
        motion_template_id: selectedMotionId || undefined,
        keep_motion_audio: keepMotionAudio,
        aspect_policy: aspectPolicy,
        consistency_strength: consistency,
        seed,
      });
      onTaskCreated(res.task);
      setNotice(
        res.fallback
          ? `任务 ${res.task.id} 已加入本地分段预览队列（后端推理节点离线）`
          : `白模动作迁移任务 ${res.task.id} 已成功提交`,
      );
    } finally {
      setSubmitting(false);
    }
  };

  const handleReuse = (task: TaskRecord) => {
    const snap = task.params_snapshot || {};
    if (typeof snap.prompt === 'string') setPrompt(snap.prompt);
    if (typeof snap.keep_motion_audio === 'boolean') setKeepMotionAudio(snap.keep_motion_audio);
    if (typeof snap.consistency_strength === 'number') setConsistency(snap.consistency_strength);
    if (typeof snap.seed === 'number') setSeed(snap.seed);
    setNotice(`已复用任务 ${task.id} 的迁移配置快照`);
  };

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <section className="space-y-4 lg:col-span-7">
        <div className="studio-card rounded-2xl p-5 space-y-4">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <Sparkles className="h-4 w-4 text-[var(--accent)]" />
              <h2 className="text-sm font-semibold text-[var(--text-primary)]">@角色 + @白模 组合编排</h2>
            </div>
            <span className="text-[11px] text-[var(--text-muted)]">输入 @ 检索资产，或点击下方快捷下拉插入</span>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <label className="mb-1.5 flex items-center gap-1.5 text-xs font-medium text-[var(--text-secondary)]">
                <UserRound className="h-3.5 w-3.5 text-[var(--avatar-accent)]" />
                <span>目标人物角色（@角色）</span>
              </label>
              <select
                value={selectedCharId}
                onChange={(e) => {
                  const id = e.target.value;
                  setSelectedCharId(id);
                  const found = characters.find((c) => c.id === id);
                  if (found) appendToken('character', found.id, found.name);
                }}
                className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs"
              >
                {characters.map((c) => (
                  <option key={c.id} value={c.id}>{c.name}</option>
                ))}
              </select>
            </div>

            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <label className="mb-1.5 flex items-center gap-1.5 text-xs font-medium text-[var(--text-secondary)]">
                <Film className="h-3.5 w-3.5 text-[var(--accent)]" />
                <span>驱动动作白模（@白模）</span>
              </label>
              <select
                value={selectedMotionId}
                onChange={(e) => {
                  const id = e.target.value;
                  setSelectedMotionId(id);
                  const found = motions.find((m) => m.id === id);
                  if (found) appendToken('motion', found.id, found.name);
                }}
                className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs"
              >
                {motions.map((m) => (
                  <option key={m.id} value={m.id}>{m.name}</option>
                ))}
              </select>
            </div>
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">迁移导演指令</label>
            <AtMentionComposer
              value={prompt}
              onChange={setPrompt}
              options={mentionOptions}
              rows={3}
              placeholder="键入 @ 快速引入角色或白模动作，描述光影环境、服装材质与镜头氛围..."
            />
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="flex cursor-pointer items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5">
              <span className="flex items-center gap-2 text-xs font-medium text-[var(--text-primary)]">
                <Volume2 className="h-4 w-4 text-[var(--accent)]" />
                <span>保留白模关联原声</span>
              </span>
              <input
                type="checkbox"
                checked={keepMotionAudio}
                onChange={(e) => setKeepMotionAudio(e.target.checked)}
                className="h-4 w-4 accent-[var(--accent)]"
              />
            </label>

            <div>
              <label className="mb-1 block text-xs text-[var(--text-secondary)]">画幅锁定策略</label>
              <select
                value={aspectPolicy}
                onChange={(e) => setAspectPolicy(e.target.value as AspectLockPolicy)}
                className="studio-input w-full rounded-xl px-3 py-2 text-xs"
              >
                <option value="follow_motion">跟随白模原始画幅</option>
                <option value="lock_9_16">锁定 9:16 竖屏输出</option>
                <option value="lock_16_9">锁定 16:9 横屏输出</option>
                <option value="lock_1_1">锁定 1:1 方形输出</option>
              </select>
            </div>

            <div>
              <div className="mb-1 flex justify-between text-xs text-[var(--text-secondary)]">
                <span>人物一致性强度</span>
                <span className="font-mono text-[var(--text-primary)]">{consistency.toFixed(2)}</span>
              </div>
              <input
                type="range"
                min={0.4}
                max={1}
                step={0.05}
                value={consistency}
                onChange={(e) => setConsistency(Number(e.target.value))}
                className="h-1.5 w-full cursor-pointer accent-[var(--accent)]"
              />
            </div>

            <div>
              <label className="mb-1 block text-xs text-[var(--text-secondary)]">随机种子（Seed）</label>
              <div className="flex gap-1.5">
                <input
                  type="number"
                  value={seed}
                  onChange={(e) => setSeed(Number(e.target.value) || 0)}
                  className="studio-input flex-1 rounded-xl px-3 py-1.5 font-mono text-xs"
                />
                <button
                  type="button"
                  onClick={() => setSeed(Math.floor(Math.random() * 90000000) + 10000000)}
                  className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 text-[var(--text-secondary)] hover:text-[var(--accent)]"
                  title="生成随机种子"
                >
                  <Dices className="h-4 w-4" />
                </button>
              </div>
            </div>
          </div>

          {notice && (
            <div className="rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs text-[var(--text-primary)]">
              {notice}
            </div>
          )}

          <button
            type="button"
            disabled={submitting}
            onClick={handleSubmit}
            className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            <Play className="h-4 w-4" />
            <span>{submitting ? '正在提交白模迁移任务...' : '提交白模动作迁移'}</span>
          </button>
        </div>
      </section>

      <section className="space-y-3 lg:col-span-5">
        <div className="text-xs font-semibold text-[var(--text-primary)]">白模动作迁移分段队列（{tasks.length}）</div>
        {tasks.length === 0 ? (
          <div className="studio-card rounded-2xl p-5 text-center text-xs text-[var(--text-muted)]">
            暂无迁移任务，配置左侧 @角色 与 @白模 后提交。
          </div>
        ) : (
          tasks.map((task) => (
            <TaskProgressCard
              key={task.id}
              task={task}
              onCancel={onCancelTask}
              onRetry={onRetryTask}
              onReuse={handleReuse}
            />
          ))
        )}
      </section>
    </div>
  );
};
