import React, { useState } from 'react';
import { Check, Plus, UserRound } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { api } from '@/lib/api';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { MediaUploadField, type UploadedRef } from './MediaUploadField';
import { normalizeMediaUrl, normalizeFraming, framingBadgeLabel, type CustomRole, type FramingMode, type PublicAvatar } from './types';

interface FullDriveStep1Props {
  publicAvatars: PublicAvatar[];
  customRoles: CustomRole[];
  selectedType: 'public' | 'custom';
  selectedId: string;
  onSelect: (type: 'public' | 'custom', id: string, framing?: FramingMode) => void;
  onRefreshCustom: () => void;
}

export const FullDriveStep1: React.FC<FullDriveStep1Props> = ({
  publicAvatars,
  customRoles,
  selectedType,
  selectedId,
  onSelect,
  onRefreshCustom,
}) => {
  const [tab, setTab] = useState<'public' | 'custom'>(selectedType);
  const [framingFilter, setFramingFilter] = useState<'all' | FramingMode>('all');
  const [creating, setCreating] = useState(false);
  const [roleName, setRoleName] = useState('');
  const [sceneDesc, setSceneDesc] = useState('');
  const [photo, setPhoto] = useState<UploadedRef | null>(null);
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const createCustom = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!roleName.trim() || !photo) {
      setErr('请填写角色名称并上传清晰正面人像');
      return;
    }
    setSaving(true);
    setErr(null);
    try {
      const created = await api.post<CustomRole>('/api/v1/digital-human/custom-roles', {
        name: roleName.trim(),
        scene_desc: sceneDesc.trim(),
        asset_id: photo.assetId,
      });
      setRoleName('');
      setSceneDesc('');
      setPhoto(null);
      setCreating(false);
      onRefreshCustom();
      onSelect('custom', created.id);
    } catch (e) {
      setErr(e instanceof Error ? e.message : '新建角色失败');
    } finally {
      setSaving(false);
    }
  };

  const removeCustom = async (id: string) => {
    setErr(null);
    try {
      await api.delete(`/api/v1/digital-human/custom-roles/${encodeURIComponent(id)}`);
      onRefreshCustom();
    } catch (e) {
      setErr(e instanceof Error ? e.message : '删除自定义角色失败');
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="inline-flex rounded-xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)] p-1">
          <button
            type="button"
            onClick={() => setTab('public')}
            className={`rounded-lg px-3 py-1.5 text-xs font-medium ${tab === 'public' ? 'bg-[var(--avatar-accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}
          >
            公共主播库 ({publicAvatars.length})
          </button>
          <button
            type="button"
            onClick={() => setTab('custom')}
            className={`rounded-lg px-3 py-1.5 text-xs font-medium ${tab === 'custom' ? 'bg-[var(--avatar-accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}
          >
            我的角色 ({customRoles.length})
          </button>
        </div>

        {tab === 'custom' && (
          <button
            type="button"
            onClick={() => setCreating((v) => !v)}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--avatar-accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:opacity-90"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>{creating ? '收起表单' : '新建我的角色'}</span>
          </button>
        )}
      </div>

      {tab === 'public' ? (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center gap-1.5">
            {([
              ['all', '全部'],
              ['full_body', '全身'],
              ['half_body', '半身'],
              ['portrait', '特写'],
            ] as const).map(([key, lbl]) => {
              const cnt = key === 'all'
                ? publicAvatars.length
                : publicAvatars.filter((a) => normalizeFraming(a.framing, 'portrait') === key).length;
              const active = framingFilter === key;
              return (
                <button
                  key={key}
                  type="button"
                  onClick={() => setFramingFilter(key)}
                  className={`rounded-lg border px-2.5 py-1 text-[11px] font-medium transition-colors ${
                    active
                      ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  {lbl} ({cnt})
                </button>
              );
            })}
          </div>

          <div className="grid max-h-[440px] grid-cols-2 gap-2.5 overflow-y-auto pr-1">
            {publicAvatars
              .filter((av) => framingFilter === 'all' || normalizeFraming(av.framing, 'portrait') === framingFilter)
              .map((av) => {
                const active = selectedType === 'public' && selectedId === av.id;
                const imgSrc = normalizeMediaUrl(av.image_url) || normalizeMediaUrl(av.image_path);
                const avFraming = normalizeFraming(av.framing, 'portrait');
                return (
                  <button
                    key={av.id}
                    type="button"
                    onClick={() => onSelect('public', av.id, avFraming)}
                    className={`group overflow-hidden rounded-2xl border text-left transition-all ${
                      active
                        ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)] ring-2 ring-[var(--avatar-border)]'
                        : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--avatar-border)]'
                    }`}
                  >
                    <div className="relative aspect-[3/4] w-full overflow-hidden bg-[var(--bg-input)]">
                      {imgSrc ? (
                        <img src={toThumbnailUrl(imgSrc)} alt={av.name} loading="lazy" className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105" />
                      ) : (
                        <div className="flex h-full w-full items-center justify-center text-[var(--avatar-accent)] opacity-50">
                          <UserRound className="h-10 w-10" />
                        </div>
                      )}
                      {active && (
                        <span className="absolute right-2 top-2 flex h-6 w-6 items-center justify-center rounded-full bg-[var(--avatar-accent)] text-[var(--accent-fg)]">
                          <Check className="h-3.5 w-3.5" />
                        </span>
                      )}
                      {av.code && (
                        <span className="absolute left-2 top-2 rounded-md bg-[var(--bg-overlay)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--accent-fg)]">
                          {av.code}
                        </span>
                      )}
                      <span className="absolute bottom-2 right-2 rounded-md bg-[var(--bg-overlay)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--accent-fg)]">
                        {framingBadgeLabel(avFraming)}
                      </span>
                    </div>
                    <div className="p-2.5">
                      <div className="truncate text-xs font-semibold text-[var(--text-primary)]">{av.name}</div>
                      <div className="mt-0.5 truncate text-[10px] text-[var(--avatar-accent)]">{av.role_tag || av.scene}</div>
                      {av.recommended_voice && (
                        <div className="mt-1 truncate text-[10px] text-[var(--text-muted)]">推荐：{av.recommended_voice}</div>
                      )}
                    </div>
                  </button>
                );
              })}
          </div>
        </div>
      ) : (
        <div className="space-y-4">
          {creating && (
            <form onSubmit={createCustom} className="space-y-3 rounded-2xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)] p-4">
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <input type="text" value={roleName} onChange={(e) => setRoleName(e.target.value)} placeholder="角色名称（如：品牌主理人·陈琳）" className="studio-input rounded-xl px-3 py-2 text-xs" />
                <input type="text" value={sceneDesc} onChange={(e) => setSceneDesc(e.target.value)} placeholder="场景备注（可选，如：暖调书房直播间）" className="studio-input rounded-xl px-3 py-2 text-xs" />
              </div>
              <MediaUploadField label="上传角色人像（自动签发 HMAC 公网直链）" accept="image/*" kind="image" maxMb={20} value={photo} onChange={setPhoto} purple />
              {err && <p className="text-xs text-[var(--status-err)]">{err}</p>}
              <button type="submit" disabled={saving} className="rounded-xl bg-[var(--avatar-accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-50">
                {saving ? '保存中...' : '保存并选为当前角色'}
              </button>
            </form>
          )}

          {customRoles.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-[var(--avatar-border)] py-10 text-center text-xs text-[var(--text-muted)]">
              暂无自定义角色，点击右上角「新建我的角色」上传本地人像即可自动生成公网直链
            </div>
          ) : (
            <div className="grid max-h-[440px] grid-cols-2 gap-2.5 overflow-y-auto pr-1">
              {customRoles.map((role) => {
                const active = selectedType === 'custom' && selectedId === role.id;
                const img =
                  normalizeMediaUrl(role.image_url) ||
                  normalizeMediaUrl(role.public_image_url) ||
                  normalizeMediaUrl(role.image_path);
                return (
                  <div
                    key={role.id}
                    onClick={() => onSelect('custom', role.id)}
                    className={`cursor-pointer overflow-hidden rounded-2xl border transition-all ${
                      active ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)] ring-2 ring-[var(--avatar-border)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)]'
                    }`}
                  >
                    <div className="relative aspect-[3/4] bg-[var(--bg-input)]">
                      {img ? <img src={toThumbnailUrl(img)} alt={role.name} loading="lazy" className="h-full w-full object-cover" /> : <div className="flex h-full items-center justify-center text-[var(--avatar-accent)]"><UserRound className="h-8 w-8" /></div>}
                    </div>
                    <div className="flex items-start justify-between gap-1.5 p-2.5">
                      <div className="min-w-0 flex-1">
                        <div className="truncate text-xs font-semibold text-[var(--text-primary)]">{role.name}</div>
                        <div className="truncate text-[10px] text-[var(--text-muted)]">{role.scene_desc || '已签发公网签名直链'}</div>
                      </div>
                      <InlineDeleteConfirm
                        compact
                        title={`删除角色「${role.name}」`}
                        confirmLabel="删"
                        onConfirm={() => removeCustom(role.id)}
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
