import React, { useState } from 'react';
import { Check, Clock, Copy, Sparkles } from 'lucide-react';
import { normalizeAssetBibleSections } from './catalogUtils';
import type { AssetBible, DirectorShot } from './types';

interface CopyActionButtonProps {
  value: string;
  label?: string;
  copiedLabel?: string;
  className?: string;
}

export const CopyActionButton: React.FC<CopyActionButtonProps> = ({
  value,
  label = '复制',
  copiedLabel = '已复制',
  className = '',
}) => {
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(value);
    } catch {
      const ta = document.createElement('textarea');
      ta.value = value;
      document.body.appendChild(ta);
      ta.select();
      document.execCommand('copy');
      ta.remove();
    }
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1600);
  };

  return (
    <button
      type="button"
      onClick={() => void handleCopy()}
      className={`inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-secondary)] transition-colors hover:border-[var(--accent-border)] hover:text-[var(--text-primary)] ${className}`}
    >
      {copied ? <Check className="h-3 w-3 text-[var(--status-ok)]" /> : <Copy className="h-3 w-3" />}
      <span>{copied ? copiedLabel : label}</span>
    </button>
  );
};

export const AssetBibleGrid: React.FC<{ bible?: AssetBible | null }> = ({ bible }) => {
  const sections = normalizeAssetBibleSections(bible);
  if (sections.length === 0) return null;
  return (
    <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
      {sections.map((sec) => (
        <div key={sec.key} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
          <div className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--accent)]">
            <Sparkles className="h-3 w-3" />
            <span>{sec.label}</span>
          </div>
          <ul className="mt-1.5 space-y-1 text-xs leading-relaxed text-[var(--text-secondary)]">
            {sec.items.map((item, idx) => (
              <li key={idx}>{item}</li>
            ))}
          </ul>
        </div>
      ))}
    </div>
  );
};

function fmtTimecode(sec?: number, ms?: number, tc?: string): string {
  if (tc && tc.trim()) return tc.trim();
  const totalMs = typeof ms === 'number' && ms >= 0 ? ms : Math.round((Number(sec) || 0) * 1000);
  const mins = Math.floor(totalMs / 60000);
  const remMs = totalMs % 60000;
  const wholeSec = Math.floor(remMs / 1000);
  const fracMs = remMs % 1000;
  return `${String(mins).padStart(2, '0')}:${String(wholeSec).padStart(2, '0')}.${String(fracMs).padStart(3, '0')}`;
}

export const ShotTimelineTable: React.FC<{ shots?: DirectorShot[] }> = ({ shots }) => {
  if (!Array.isArray(shots) || shots.length === 0) return null;
  return (
    <div className="space-y-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3">
      <div className="flex items-center gap-1.5 text-[11px] font-semibold text-[var(--text-primary)]">
        <Clock className="h-3.5 w-3.5 text-[var(--accent)]" />
        <span>段内 0.000 毫秒逐镜表 ({shots.length} 镜)</span>
      </div>
      <div className="space-y-2">
        {shots.map((shot, idx) => {
          const startTc = fmtTimecode(shot.start_s ?? shot.startS, shot.start_ms ?? shot.startMs, shot.start_timecode ?? shot.startTimecode);
          const endTc = fmtTimecode(shot.end_s ?? shot.endS, shot.end_ms ?? shot.endMs, shot.end_timecode ?? shot.endTimecode);
          const purpose = shot.narrative_purpose ?? shot.narrativePurpose ?? '';
          return (
            <div key={shot.id || idx} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5 text-xs">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="font-mono text-[11px] font-semibold text-[var(--accent)]">
                  {shot.id || `SHOT-${idx + 1}`} · {startTc} → {endTc}
                </span>
                {purpose && <span className="text-[11px] font-medium text-[var(--text-primary)]">{purpose}</span>}
              </div>
              {(shot.composition || shot.camera) && (
                <p className="mt-1 text-[11px] text-[var(--text-secondary)]">
                  <strong className="text-[var(--text-primary)]">构图/运镜：</strong>
                  {[shot.composition, shot.camera].filter(Boolean).join(' · ')}
                </p>
              )}
              {shot.action && (
                <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">
                  <strong className="text-[var(--text-primary)]">动作：</strong>
                  {shot.action}
                </p>
              )}
              {shot.audio && (
                <p className="mt-0.5 font-mono text-[11px] text-[var(--text-muted)]">声效：{shot.audio}</p>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
};
