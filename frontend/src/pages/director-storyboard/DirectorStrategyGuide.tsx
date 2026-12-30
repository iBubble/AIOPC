import React from 'react';
import { AlertCircle, CheckCircle2, Compass, ShieldCheck } from 'lucide-react';
import { CopyActionButton } from './DirectorUiBits';
import type { DirectorAdProfile, DirectorProductionTemplate } from './types';

interface DirectorStrategyGuideProps {
  template?: DirectorProductionTemplate;
  profile?: DirectorAdProfile;
}

/** 1:1 对标原版右侧方法与质检面板：展示母版策略、必备输入、qualityChecks 与当前广告策略细节 */
export const DirectorStrategyGuide: React.FC<DirectorStrategyGuideProps> = ({ template, profile }) => {
  if (!template && !profile) return null;
  return (
    <aside className="studio-card space-y-4 rounded-2xl p-4 text-xs">
      {template && (
        <div className="space-y-2.5">
          <div className="flex items-center justify-between gap-2">
            <div>
              <div className="font-mono text-[10px] uppercase tracking-wider text-[var(--accent)]">ACTIVE TEMPLATE</div>
              <h3 className="mt-0.5 text-sm font-semibold text-[var(--text-primary)]">{template.title}</h3>
            </div>
            <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
              {template.category}
            </span>
          </div>
          <p className="leading-relaxed text-[var(--text-secondary)]">{template.directingStrategy}</p>

          {template.requiredInputs?.length > 0 && (
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <div className="mb-1.5 font-semibold text-[var(--text-primary)]">开始前需要准备</div>
              <ul className="space-y-1 text-[11px] text-[var(--text-secondary)]">
                {template.requiredInputs.map((item, idx) => (
                  <li key={idx} className="flex items-start gap-1.5">
                    <CheckCircle2 className="mt-0.5 h-3 w-3 shrink-0 text-[var(--status-ok)]" />
                    <span>{item}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}

          {template.qualityChecks?.length > 0 && (
            <div className="rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] p-3">
              <div className="mb-1.5 flex items-center gap-1.5 font-semibold text-[var(--accent)]">
                <ShieldCheck className="h-3.5 w-3.5" />
                <span>本母版交付质检清单 (Quality Checks)</span>
              </div>
              <ul className="space-y-1 text-[11px] text-[var(--text-primary)]">
                {template.qualityChecks.map((qc, idx) => (
                  <li key={idx} className="flex items-start gap-1.5">
                    <AlertCircle className="mt-0.5 h-3 w-3 shrink-0 text-[var(--accent)]" />
                    <span>{qc}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}

          {template.masterPrompt && (
            <div className="flex items-center justify-between gap-2 pt-1">
              <span className="text-[11px] text-[var(--text-muted)]">可复制写作母版指令</span>
              <CopyActionButton value={template.masterPrompt} label="复制母版提示词" />
            </div>
          )}
        </div>
      )}

      {profile && (
        <div className="space-y-2 border-t border-[var(--border-subtle)] pt-3">
          <div className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--accent)]">
            <Compass className="h-3.5 w-3.5" />
            <span>广告创意策略：{profile.category} · {profile.title}</span>
          </div>
          <p className="text-[11px] leading-relaxed text-[var(--text-secondary)]">{profile.summary}</p>
          <dl className="space-y-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5 text-[11px]">
            <div>
              <dt className="font-semibold text-[var(--text-primary)]">节拍策略</dt>
              <dd className="text-[var(--text-secondary)]">{profile.beatStrategy}</dd>
            </div>
            <div>
              <dt className="font-semibold text-[var(--text-primary)]">镜头与运镜</dt>
              <dd className="text-[var(--text-secondary)]">{profile.shotLanguage} {profile.cameraLanguage}</dd>
            </div>
            <div>
              <dt className="font-semibold text-[var(--text-primary)]">声音与剪辑</dt>
              <dd className="text-[var(--text-secondary)]">{profile.soundEdit}</dd>
            </div>
            <div>
              <dt className="font-semibold text-[var(--status-warn)]">真值边界</dt>
              <dd className="text-[var(--text-secondary)]">{profile.claimPolicy}</dd>
            </div>
          </dl>
        </div>
      )}
    </aside>
  );
};
