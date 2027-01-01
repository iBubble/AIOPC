import React, { useEffect } from 'react';
import { useLocation } from 'react-router-dom';
import { Bot, Download, Radio, Sparkles } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { SessionSidebar } from './SessionSidebar';
import { MessageList } from './MessageList';
import { ChatComposer } from './ChatComposer';
import { useChatController } from './useChatController';
import { PRESET_MODES } from './types';

/** 01 AI 智能助手工作台（超级智能体 / OpenClaw 网关 + 4 预设模式 + 多模态 SSE 流式对话） */
const AiAssistantPage: React.FC = () => {
  const location = useLocation();
  const ctl = useChatController();

  useEffect(() => {
    const state = location.state as { brief?: string; masterPrompt?: { prompt_zh?: string; prompt_en?: string } } | null;
    const incoming = state?.brief || state?.masterPrompt?.prompt_zh || state?.masterPrompt?.prompt_en || '';
    if (incoming && !ctl.input) {
      ctl.setInput(incoming);
      ctl.setPresetMode('content_create');
    }
  }, [location.state]);

  return (
    <div className="flex flex-col">
      <PageHeader
        eyebrow="01 · SUPER AGENT & GATEWAY"
        title="AI 智能助手"
        subtitle="支持超级智能体与 OpenClaw 远程网关双通道切换、4 种预设创作模式、≤8 个多模态附件与折叠思考链 SSE 流式响应。"
        actions={
          <div className="inline-flex rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1 shadow-[var(--shadow-card)]">
            <button
              type="button"
              onClick={() => ctl.switchAgentView('super_agent')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition-all ${
                ctl.agentView === 'super_agent'
                  ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Sparkles className="h-3.5 w-3.5" />
              <span>超级智能体</span>
            </button>
            <button
              type="button"
              onClick={() => ctl.switchAgentView('openclaw')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition-all ${
                ctl.agentView === 'openclaw'
                  ? 'bg-[var(--status-ok)] text-[var(--accent-fg)]'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Radio className="h-3.5 w-3.5" />
              <span>OpenClaw 网关</span>
            </button>
          </div>
        }
      />

      {ctl.notice && (
        <div className="mb-4 rounded-xl border border-[var(--border-subtle)] bg-[var(--status-warn-soft)] px-4 py-2.5 text-xs text-[var(--status-warn)]">
          {ctl.notice}
        </div>
      )}

      <SplitScrollGrid layout="flex" breakpoint="lg" gap="4">
        <SplitScrollPane innerScroll className="lg:w-[272px] lg:shrink-0">
          <SessionSidebar
            sessions={ctl.sessions}
            activeId={ctl.activeId}
            loading={ctl.loadingSessions}
            onSelect={ctl.selectSession}
            onCreate={() => void ctl.handleCreate()}
            onDelete={(s) => void ctl.handleDelete(s)}
            onExport={ctl.handleExport}
          />
        </SplitScrollPane>

        <SplitScrollPane innerScroll className="flex-1">
          <section className="studio-card flex h-full min-w-0 flex-col overflow-hidden rounded-2xl max-lg:min-h-[480px]">
          {/* 会话顶栏 + 4 预设模式胶囊 */}
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2.5">
            <div className="flex flex-wrap items-center gap-1.5">
              {PRESET_MODES.map((m) => {
                const active = ctl.presetMode === m.id;
                return (
                  <button
                    key={m.id}
                    type="button"
                    title={m.desc}
                    onClick={() => ctl.setPresetMode(m.id)}
                    className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                      active
                        ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                        : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                    }`}
                  >
                    {m.label}
                  </button>
                );
              })}
            </div>

            <div className="flex items-center gap-2">
              <span className="inline-flex items-center gap-1 rounded-md bg-[var(--bg-surface)] px-2 py-1 font-mono text-[11px] text-[var(--text-muted)]">
                <Bot className="h-3 w-3 text-[var(--accent)]" />
                {ctl.modelId}
              </span>
              {ctl.activeSession && (
                <button
                  type="button"
                  onClick={() => ctl.handleExport(ctl.activeSession!)}
                  className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]"
                >
                  <Download className="h-3.5 w-3.5" />
                  <span>导出 .md</span>
                </button>
              )}
            </div>
          </div>

          <MessageList
            messages={ctl.messages}
            loading={ctl.loadingMsgs}
            onQuickPrompt={(prompt, mode) => void ctl.sendText(prompt, mode)}
            onRetry={(msg) => void ctl.handleRetry(msg)}
          />

          <ChatComposer
            agentView={ctl.agentView}
            modelId={ctl.modelId}
            onModelChange={ctl.setModelId}
            input={ctl.input}
            onInputChange={ctl.setInput}
            mentionOptions={ctl.mentionOptions}
            attachments={ctl.attachments}
            onAddFiles={(files) => void ctl.handleAddFiles(files)}
            onRemoveAttachment={ctl.handleRemoveAttachment}
            streaming={ctl.streaming}
            onSend={() => void ctl.sendText()}
            onStop={ctl.handleStop}
          />
          </section>
        </SplitScrollPane>
      </SplitScrollGrid>
    </div>
  );
};

export default AiAssistantPage;
