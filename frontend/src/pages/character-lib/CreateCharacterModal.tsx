import React, { useState } from 'react';
import { Loader2, Upload, X } from 'lucide-react';
import { api } from '@/lib/api';
import { uploadFileDirect } from '@/lib/uploader';
import { useEscapeKey } from '@/lib/useEscapeKey';
import {
  OUTFIT_CATEGORIES,
  OUTFIT_COLORS,
  PORTRAIT_GENDERS,
  PORTRAIT_HAIRSTYLES,
  PORTRAIT_REGIONS,
  POSE_ANGLES,
  type CharacterKind,
} from './types';

interface CreateCharacterModalProps {
  kind: CharacterKind;
  open: boolean;
  onClose: () => void;
  onCreated: () => void;
}

const KIND_LABEL: Record<CharacterKind, string> = { pose: '私有姿态', outfit: '私有服饰', portrait: '私有角色人像' };

/** 新增私有姿态 / 服饰 / 人像弹窗（对接 POST /api/v1/characters） */
export const CreateCharacterModal: React.FC<CreateCharacterModalProps> = ({ kind, open, onClose, onCreated }) => {
  const [name, setName] = useState('');
  const [viewAngle, setViewAngle] = useState('正面');
  const [category, setCategory] = useState('商务正装');
  const [colorTone, setColorTone] = useState('黑白灰');
  const [region, setRegion] = useState('华东都市');
  const [hairstyle, setHairstyle] = useState('长直发');
  const [gender, setGender] = useState('女性');
  const [promptZh, setPromptZh] = useState('');
  const [assetId, setAssetId] = useState('');
  const [imagePath, setImagePath] = useState('');
  const [uploading, setUploading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  useEscapeKey(open, onClose);
  if (!open) return null;

  const handleUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploading(true);
    setError(null);
    try {
      const asset = await uploadFileDirect(file, `character_${kind}`);
      setAssetId(asset.id);
      setImagePath(asset.url || `/api/v1/assets/${asset.id}/download`);
    } catch (err) {
      setError(err instanceof Error ? err.message : '参考图上传失败');
    } finally {
      setUploading(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return setError('请输入资产名称');
    setSaving(true);
    setError(null);
    try {
      await api.post('/api/v1/characters', {
        kind,
        name: name.trim(),
        asset_id: assetId || undefined,
        image_path: imagePath || undefined,
        view_angle: kind === 'pose' ? viewAngle : '',
        category: kind === 'outfit' ? category : kind === 'pose' ? '自定义姿态' : '',
        color_tone: kind === 'outfit' ? colorTone : '',
        region: kind === 'portrait' ? region : '',
        hairstyle: kind === 'portrait' ? hairstyle : '',
        gender: kind === 'portrait' ? gender : '',
        prompt_zh: promptZh.trim(),
      });
      setName('');
      setPromptZh('');
      setAssetId('');
      setImagePath('');
      onCreated();
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4" onClick={onClose}>
      <form onSubmit={handleSubmit} onClick={(e) => e.stopPropagation()} className="studio-card w-full max-w-lg rounded-2xl p-5 space-y-3.5" style={{ boxShadow: 'var(--shadow-popover)' }}>
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">新增{KIND_LABEL[kind]}</h3>
          <button type="button" onClick={onClose} className="text-[var(--text-muted)]"><X className="h-4 w-4" /></button>
        </div>
        <input value={name} onChange={(e) => setName(e.target.value)} placeholder={`输入${KIND_LABEL[kind]}名称`} className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
        <label className="flex cursor-pointer items-center justify-between rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs">
          <span className="truncate text-[var(--text-secondary)]">{uploading ? '上传中...' : assetId ? `已上传 (${assetId})` : '上传参考图片（PNG / JPG / WebP）'}</span>
          <span className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent-soft)] px-2.5 py-1 font-medium text-[var(--accent)]"><Upload className="h-3.5 w-3.5" /> 选择</span>
          <input type="file" accept="image/*" onChange={handleUpload} className="hidden" />
        </label>
        {kind === 'pose' && (
          <select value={viewAngle} onChange={(e) => setViewAngle(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
            {POSE_ANGLES.filter((a) => a !== '全部').map((a) => <option key={a} value={a}>{a}视角</option>)}
          </select>
        )}
        {kind === 'outfit' && (
          <div className="grid grid-cols-2 gap-2.5">
            <select value={category} onChange={(e) => setCategory(e.target.value)} className="studio-input rounded-xl px-3 py-2 text-xs">{OUTFIT_CATEGORIES.filter((c) => c !== '全部').map((c) => <option key={c} value={c}>{c}</option>)}</select>
            <select value={colorTone} onChange={(e) => setColorTone(e.target.value)} className="studio-input rounded-xl px-3 py-2 text-xs">{OUTFIT_COLORS.filter((c) => c !== '全部').map((c) => <option key={c} value={c}>{c}</option>)}</select>
          </div>
        )}
        {kind === 'portrait' && (
          <div className="grid grid-cols-3 gap-2">
            <select value={region} onChange={(e) => setRegion(e.target.value)} className="studio-input rounded-xl px-2 py-2 text-xs">{PORTRAIT_REGIONS.filter((r) => r !== '全部').map((r) => <option key={r} value={r}>{r}</option>)}</select>
            <select value={hairstyle} onChange={(e) => setHairstyle(e.target.value)} className="studio-input rounded-xl px-2 py-2 text-xs">{PORTRAIT_HAIRSTYLES.filter((h) => h !== '全部').map((h) => <option key={h} value={h}>{h}</option>)}</select>
            <select value={gender} onChange={(e) => setGender(e.target.value)} className="studio-input rounded-xl px-2 py-2 text-xs">{PORTRAIT_GENDERS.filter((g) => g !== '全部').map((g) => <option key={g} value={g}>{g}</option>)}</select>
          </div>
        )}
        <textarea rows={3} value={promptZh} onChange={(e) => setPromptZh(e.target.value)} placeholder="骨架特征、穿搭细节或角色提示词描述" className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
        {error && <div className="rounded-lg bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className="rounded-lg border border-[var(--border-subtle)] px-3.5 py-1.5 text-xs text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={saving || uploading} className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-1.5 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-50">
            {saving && <Loader2 className="h-3.5 w-3.5 animate-spin" />} 保存到工作空间
          </button>
        </div>
      </form>
    </div>
  );
};
