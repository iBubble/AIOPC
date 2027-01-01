import React, { useEffect, useState } from 'react';
import { Brain, Save, Sparkles } from 'lucide-react';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { LLM_MODEL_OPTIONS, PROMPT_PRESETS } from './constants';
import type { KfChannelConfig, KfChannelUpdatePayload } from './types';

interface LlmBrainTabProps {
  config: KfChannelConfig;
  saving: boolean;
  onSave: (patch: KfChannelUpdatePayload) => Promise<void>;
}

/** 02-6 模型大脑：系统角色人设 Prompt、推理模型与 Temperature 温度滑块 */
export const LlmBrainTab: React.FC<LlmBrainTabProps> = ({ config, saving, onSave }) => {
  const [llmModel, setLlmModel] = useState(config.llm_model);
  const [customModel, setCustomModel] = useState('');
  const [temperature, setTemperature] = useState(config.temperature);
  const [systemPrompt, setSystemPrompt] = useState(config.system_prompt);

  useEffect(() => {
    const isPreset = LLM_MODEL_OPTIONS.some((m) => m.value === config.llm_model);
    setLlmModel(isPreset ? config.llm_model : 'custom');
    setCustomModel(isPreset ? '' : config.llm_model);
    setTemperature(config.temperature);
    setSystemPrompt(config.system_prompt);
  }, [config.llm_model, config.temperature, config.system_prompt]);

  const effectiveModel = llmModel === 'custom' ? customModel.trim() || 'kf_llm' : llmModel;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    await onSave({
      llm_model: effectiveModel,
      temperature: Number(temperature.toFixed(2)),
      system_prompt: systemPrompt.trim(),
    });
  };

  const tempDesc =
    temperature <= 0.3 ? '严谨稳定：强事实遵循，适合售前政策与报价咨询'
      : temperature <= 0.7 ? '自然均衡：兼顾准确度与亲和力，适合常规顾问接待'
      : '高创意发散：表达更丰富，适合品牌互动与内容种草';

  return (
    <form onSubmit={(e) => void handleSubmit(e)}>
      <SplitScrollGrid breakpoint="lg" gap="5">
        <SplitScrollPane className="lg:col-span-7">
          <section className="studio-card space-y-4 rounded-2xl p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Brain className="h-4 w-4 text-[var(--accent)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">系统角色人设 Prompt</h3>
          </div>
          <span className="font-mono text-[11px] text-[var(--text-muted)]">{systemPrompt.length} 字符</span>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <span className="text-[11px] text-[var(--text-muted)]">快捷人设模板：</span>
          {PROMPT_PRESETS.map((preset) => (
            <button
              key={preset.id} type="button" onClick={() => setSystemPrompt(preset.content)}
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]"
            >
              <Sparkles className="h-3 w-3" /><span>{preset.title}</span>
            </button>
          ))}
        </div>

        <textarea
          rows={11} value={systemPrompt} onChange={(e) => setSystemPrompt(e.target.value)}
          placeholder="定义智能客服的身份定位、口吻风格、回答字数限制、红线禁忌与转人工触发条件..."
          className="studio-input w-full rounded-xl px-3.5 py-3 text-xs leading-relaxed"
        />
          </section>
        </SplitScrollPane>

        <SplitScrollPane className="lg:col-span-5">
          <aside className="studio-card flex flex-col justify-between space-y-5 rounded-2xl p-5">
        <div className="space-y-5">
          <div className="space-y-2">
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">推理模型选择</h3>
            <div className="space-y-2">
              {LLM_MODEL_OPTIONS.map((opt) => {
                const selected = llmModel === opt.value;
                return (
                  <button
                    key={opt.value} type="button" onClick={() => setLlmModel(opt.value)}
                    className={`w-full rounded-xl border px-3.5 py-2.5 text-left transition-colors ${
                      selected ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
                    }`}
                  >
                    <div className={`text-xs font-semibold ${selected ? 'text-[var(--accent)]' : 'text-[var(--text-primary)]'}`}>{opt.label}</div>
                    <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">{opt.note}</div>
                  </button>
                );
              })}

              <button
                type="button" onClick={() => setLlmModel('custom')}
                className={`w-full rounded-xl border px-3.5 py-2 text-left text-xs font-medium ${
                  llmModel === 'custom' ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                }`}
              >
                手动指定模型 ID
              </button>
              {llmModel === 'custom' && (
                <input type="text" value={customModel} onChange={(e) => setCustomModel(e.target.value)} placeholder="输入自定义模型 ID，例如：gpt-4o-mini / qwen-max" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
              )}
            </div>
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between text-xs">
              <label className="font-medium text-[var(--text-secondary)]">采样温度（Temperature）</label>
              <span className="rounded bg-[var(--accent-soft)] px-2 py-0.5 font-mono font-semibold text-[var(--accent)]">{temperature.toFixed(2)}</span>
            </div>
            <input type="range" min={0} max={1} step={0.05} value={temperature} onChange={(e) => setTemperature(Number(e.target.value))} className="w-full accent-[var(--accent)]" />
            <div className="flex justify-between font-mono text-[10px] text-[var(--text-muted)]">
              <span>0.0 精确</span><span>0.5 均衡</span><span>1.0 创意</span>
            </div>
            <p className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">{tempDesc}</p>
          </div>
        </div>

        <button type="submit" disabled={saving} className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
          <Save className="h-3.5 w-3.5" /><span>{saving ? '保存中...' : '保存模型大脑配置'}</span>
        </button>
          </aside>
        </SplitScrollPane>
      </SplitScrollGrid>
    </form>
  );
};
