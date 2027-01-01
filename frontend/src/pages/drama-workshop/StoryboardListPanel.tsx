import React, { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Camera, Check, Clapperboard, Copy, Download, LayoutGrid, Send, Table2, Volume2 } from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';
import { downloadDramaProjectJson } from './api';
import { formatSecRange, type DramaProjectDetail } from './types';

interface StoryboardListPanelProps {
  project: DramaProjectDetail;
}

/**
 * 区块 3：逐镜导演分镜表与卡片（含 H3 提示词一键复制、导出完整 JSON、一键送入 AI 导演台）
 */
export const StoryboardListPanel: React.FC<StoryboardListPanelProps> = ({ project }) => {
  const navigate = useNavigate();
  const [copiedShot, setCopiedShot] = useState<number | null>(null);
  const [viewMode, setViewMode] = useState<'table' | 'cards'>('table');

  const handleCopyH3 = async (shotNo: number, text: string) => {
    if (await copyTextToClipboard(text)) {
      setCopiedShot(shotNo);
      window.setTimeout(() => setCopiedShot((cur) => (cur === shotNo ? null : cur)), 1800);
    }
  };

  const handleSendToDirectorConsole = () => {
    navigate('/video-gen?tab=director-console', {
      state: {
        fromDramaProject: {
          id: project.id,
          title: project.title,
          target_segment_sec: project.target_segment_sec,
          storyboard: project.storyboard,
        },
      },
    });
  };

  return (
    <section className="studio-card rounded-2xl p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] pb-3.5">
        <div className="flex items-center gap-2">
          <Clapperboard className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">
            三、逐镜导演分镜明细（共 {project.storyboard.length} 镜 · 单段 {project.target_segment_sec}s）
          </h3>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-[11px]">
            <button
              type="button"
              onClick={() => setViewMode('table')}
              className={`inline-flex items-center gap-1 rounded-md px-2.5 py-1 font-medium ${
                viewMode === 'table' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
              }`}
            >
              <Table2 className="h-3.5 w-3.5" />
              <span>逐镜分镜表</span>
            </button>
            <button
              type="button"
              onClick={() => setViewMode('cards')}
              className={`inline-flex items-center gap-1 rounded-md px-2.5 py-1 font-medium ${
                viewMode === 'cards' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
              }`}
            >
              <LayoutGrid className="h-3.5 w-3.5" />
              <span>卡片视图</span>
            </button>
          </div>
          <button
            type="button"
            onClick={() => downloadDramaProjectJson(project)}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]"
          >
            <Download className="h-3.5 w-3.5" />
            <span>导出 JSON</span>
          </button>
          <button
            type="button"
            onClick={handleSendToDirectorConsole}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
          >
            <Send className="h-3.5 w-3.5" />
            <span>一键送入 AI 导演台</span>
          </button>
        </div>
      </div>

      {viewMode === 'table' ? (
        <div className="overflow-x-auto rounded-xl border border-[var(--border-subtle)]">
          <table className="min-w-full border-collapse text-left text-xs">
            <thead className="bg-[var(--bg-elevated)] text-[11px] font-semibold text-[var(--text-secondary)]">
              <tr className="border-b border-[var(--border-subtle)]">
                <th className="px-3 py-2.5">镜号</th>
                <th className="px-3 py-2.5">时间段</th>
                <th className="px-3 py-2.5">景别 / 运镜</th>
                <th className="px-3 py-2.5 min-w-[200px]">画面描述与台词音效</th>
                <th className="px-3 py-2.5 min-w-[220px]">MiniMax-H3 提示词</th>
                <th className="px-3 py-2.5 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-subtle)] bg-[var(--bg-surface)]">
              {project.storyboard.map((shot) => {
                const copied = copiedShot === shot.shot_no;
                return (
                  <tr key={shot.shot_no} className="align-top hover:bg-[var(--bg-hover)]">
                    <td className="px-3 py-2.5 font-mono font-semibold text-[var(--accent)]">
                      #{String(shot.shot_no).padStart(2, '0')}
                    </td>
                    <td className="whitespace-nowrap px-3 py-2.5 font-mono text-[11px] text-[var(--text-primary)]">
                      {formatSecRange(shot.start_sec, shot.end_sec)}
                    </td>
                    <td className="px-3 py-2.5">
                      <div className="text-[11px] font-medium text-[var(--text-primary)]">{shot.shot_size}</div>
                      <div className="mt-0.5 text-[11px] text-[var(--accent)]">{shot.camera_movement}</div>
                    </td>
                    <td className="px-3 py-2.5 space-y-1">
                      <p className="leading-relaxed text-[var(--text-primary)]">{shot.visual_desc}</p>
                      {shot.dialogue_sfx && (
                        <p className="text-[11px] text-[var(--text-muted)]">声画：{shot.dialogue_sfx}</p>
                      )}
                    </td>
                    <td className="px-3 py-2.5 font-mono text-[11px] leading-relaxed text-[var(--text-secondary)]">
                      {shot.h3_prompt}
                    </td>
                    <td className="px-3 py-2.5 text-right">
                      <button
                        type="button"
                        onClick={() => void handleCopyH3(shot.shot_no, shot.h3_prompt)}
                        className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] font-medium text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
                      >
                        {copied ? <Check className="h-3 w-3 text-[var(--status-ok)]" /> : <Copy className="h-3 w-3" />}
                        <span>{copied ? '已复制' : '复制 H3'}</span>
                      </button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      ) : (
      <div className="space-y-3">
        {project.storyboard.map((shot) => {
          const copied = copiedShot === shot.shot_no;
          return (
            <article
              key={shot.shot_no}
              className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4 space-y-3"
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="inline-flex h-6 items-center rounded-md bg-[var(--accent)] px-2 font-mono text-xs font-semibold text-[var(--accent-fg)]">
                    #{String(shot.shot_no).padStart(2, '0')}
                  </span>
                  <span className="font-mono text-xs font-medium text-[var(--text-primary)]">
                    {formatSecRange(shot.start_sec, shot.end_sec)}
                  </span>
                  <span className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]">
                    <Camera className="h-3 w-3 text-[var(--accent)]" />
                    <span>{shot.shot_size}</span>
                  </span>
                  <span className="rounded-md bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                    {shot.camera_movement}
                  </span>
                </div>
              </div>

              <div className="grid grid-cols-1 gap-3 md:grid-cols-12">
                <div className="space-y-2 md:col-span-7">
                  <p className="text-xs leading-relaxed text-[var(--text-primary)]">{shot.visual_desc}</p>
                  <div className="flex items-start gap-1.5 rounded-lg bg-[var(--bg-input)] px-3 py-2 text-xs text-[var(--text-secondary)]">
                    <Volume2 className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--status-ok)]" />
                    <span>{shot.dialogue_sfx}</span>
                  </div>
                </div>

                {/* H3 音画分镜提示词专块 */}
                <div className="flex flex-col justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 md:col-span-5">
                  <div>
                    <div className="mb-1.5 flex items-center justify-between gap-2">
                      <span className="font-mono text-[10px] font-semibold uppercase tracking-wide text-[var(--text-muted)]">
                        MiniMax-H3 Prompt
                      </span>
                      <button
                        type="button"
                        onClick={() => void handleCopyH3(shot.shot_no, shot.h3_prompt)}
                        className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] font-medium text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
                      >
                        {copied ? (
                          <>
                            <Check className="h-3 w-3 text-[var(--status-ok)]" />
                            <span className="text-[var(--status-ok)]">已复制</span>
                          </>
                        ) : (
                          <>
                            <Copy className="h-3 w-3" />
                            <span>复制 H3 提示词</span>
                          </>
                        )}
                      </button>
                    </div>
                    <p className="font-mono text-[11px] leading-relaxed text-[var(--text-secondary)] break-words">
                      {shot.h3_prompt}
                    </p>
                  </div>
                </div>
              </div>
            </article>
          );
        })}
      </div>
      )}
    </section>
  );
};
