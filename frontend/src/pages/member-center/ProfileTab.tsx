import React, { useEffect, useRef, useState } from 'react';
import { ArrowRight, Building2, Camera, KeyRound, Mail, MessageCircle, RefreshCw, Save, Shield, Smartphone, User as UserIcon } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { api } from '@/lib/api';
import { uploadFileDirect } from '@/lib/uploader';
import type { AuthUser } from '@/types/api';

const MAX_NICKNAME_LEN = 80;

type ExtendedAuthUser = AuthUser & {
  phone?: string;
  wechat_bound?: boolean;
  wechat_nickname?: string;
};

interface ProfileTabProps {
  onGoSecurity?: () => void;
  onGoWechat?: () => void;
}

function isValidAvatarUrl(raw: string): boolean {
  if (!raw) return true;
  if (raw.startsWith('/')) return !raw.startsWith('//');
  return /^https?:\/\/.+/i.test(raw);
}

export const ProfileTab: React.FC<ProfileTabProps> = ({ onGoSecurity, onGoWechat }) => {
  const { user, refreshMe, openAuthModal } = useAuth();
  const extUser = user as ExtendedAuthUser | null;
  const [nickname, setNickname] = useState(user?.nickname ?? '');
  const [avatarUrl, setAvatarUrl] = useState(user?.avatar_url ?? '');
  const [uploading, setUploading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [syncingWx, setSyncingWx] = useState(false);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);
  const fileRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    setNickname(user?.nickname ?? '');
    setAvatarUrl(user?.avatar_url ?? '');
  }, [user?.nickname, user?.avatar_url]);

  const handleSyncWechatNickname = async () => {
    if (!user) return openAuthModal('login');
    setSyncingWx(true);
    setFeedback(null);
    try {
      let syncedNick = '';
      try {
        const res = await api.post<{ nickname?: string; wechat_nickname?: string }>('/api/v1/member/wechat-sync-nickname', {
          refresh: true,
          sync_avatar: false,
        });
        syncedNick = (res?.nickname || res?.wechat_nickname || '').trim();
      } catch {
        if (extUser?.wechat_nickname?.trim()) {
          syncedNick = extUser.wechat_nickname.trim();
          await api.patch('/api/v1/member/profile', { nickname: syncedNick, avatar_url: avatarUrl.trim() });
        } else {
          throw new Error('当前账号尚未获取到微信昵称，请先绑定微信并刷新资料。');
        }
      }
      if (syncedNick) setNickname(syncedNick);
      await refreshMe();
      setFeedback({ ok: true, text: `已同步使用微信昵称：${syncedNick || '已更新'}` });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '同步微信昵称失败' });
    } finally {
      setSyncingWx(false);
    }
  };

  const handleAvatarUpload = async (file?: File) => {
    if (!file) return;
    if (!user) return openAuthModal('login');
    setUploading(true);
    setFeedback(null);
    try {
      const asset = await uploadFileDirect(file, 'avatar');
      const nextUrl = asset?.url || (asset as { storage_path?: string })?.storage_path || '';
      if (nextUrl) {
        setAvatarUrl(nextUrl);
        setFeedback({ ok: true, text: '头像上传成功，请点击下方「保存个人资料」生效。' });
      } else {
        setFeedback({ ok: false, text: '头像上传完成但服务端未返回有效访问地址，请重试。' });
      }
    } catch (err) {
      setFeedback({ ok: false, text: `头像上传失败：${err instanceof Error ? err.message : '请稍后重试'}` });
    } finally {
      setUploading(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!user) return openAuthModal('login');
    const trimmed = nickname.trim();
    const cleanedAvatar = avatarUrl.trim();
    if (!trimmed) return setFeedback({ ok: false, text: '昵称不能为空。' });
    if (trimmed.length > MAX_NICKNAME_LEN) {
      return setFeedback({ ok: false, text: `昵称长度严禁超过 ${MAX_NICKNAME_LEN} 字。` });
    }
    if (!isValidAvatarUrl(cleanedAvatar)) {
      return setFeedback({ ok: false, text: '头像地址需为 http(s):// 网址或以 / 开头的站内资源路径。' });
    }
    setSaving(true);
    setFeedback(null);
    try {
      await api.patch('/api/v1/member/profile', {
        nickname: trimmed,
        avatar_url: cleanedAvatar,
      });
      await refreshMe();
      setFeedback({ ok: true, text: '个人资料已更新并同步至当前工作空间。' });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '保存个人资料失败。' });
    } finally {
      setSaving(false);
    }
  };

  const overLimit = nickname.length > MAX_NICKNAME_LEN;

  return (
    <form onSubmit={(e) => void handleSubmit(e)}>
      <SplitScrollGrid breakpoint="lg" gap="5">
        <SplitScrollPane className="lg:col-span-7">
          <div className="studio-card space-y-5 rounded-2xl p-5">
        <h2 className="text-sm font-semibold text-[var(--text-primary)]">基本资料与头像设置</h2>

        {feedback && (
          <div
            className={`rounded-xl border border-[var(--border-subtle)] px-3.5 py-2.5 text-xs ${
              feedback.ok
                ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'
            }`}
          >
            {feedback.text}
          </div>
        )}

        <div className="flex flex-col gap-4 sm:flex-row sm:items-center">
          <div className="relative h-20 w-20 shrink-0 overflow-hidden rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-elevated)]">
            {avatarUrl ? (
              <img src={avatarUrl} alt="用户头像预览" className="h-full w-full object-cover" />
            ) : (
              <div className="flex h-full w-full items-center justify-center text-[var(--text-muted)]">
                <UserIcon className="h-8 w-8" />
              </div>
            )}
          </div>
          <div className="min-w-0 flex-1 space-y-2">
            <div className="flex flex-wrap items-center gap-2">
              <input
                ref={fileRef}
                type="file"
                accept="image/png,image/jpeg,image/webp"
                className="hidden"
                onChange={(e) => {
                  void handleAvatarUpload(e.target.files?.[0]);
                  e.target.value = '';
                }}
              />
              <button
                type="button"
                disabled={uploading}
                onClick={() => fileRef.current?.click()}
                className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-60"
              >
                <Camera className="h-3.5 w-3.5 text-[var(--accent)]" />
                <span>{uploading ? '上传头像中...' : '上传新头像'}</span>
              </button>
              <span className="text-[11px] text-[var(--text-muted)]">支持 PNG / JPG / WebP，≤50MB 直传</span>
            </div>
            <input
              type="text"
              value={avatarUrl}
              onChange={(e) => setAvatarUrl(e.target.value)}
              placeholder="输入头像地址（支持 /api/v1/assets/... 相对路径或 https:// 网址）"
              className="studio-input w-full rounded-lg px-3 py-1.5 font-mono text-xs"
            />
          </div>
        </div>

        <div>
          <div className="mb-1 flex items-center justify-between text-xs">
            <label htmlFor="member-nickname" className="font-medium text-[var(--text-primary)]">
              创作者昵称（≤80 字）
            </label>
            <span
              className={`font-mono text-[11px] ${
                overLimit ? 'text-[var(--status-err)] font-semibold' : 'text-[var(--text-muted)]'
              }`}
            >
              {nickname.length} / {MAX_NICKNAME_LEN}
            </span>
          </div>
          <input
            id="member-nickname"
            type="text"
            value={nickname}
            onChange={(e) => setNickname(e.target.value)}
            placeholder="请输入创作者昵称"
            className="studio-input w-full rounded-lg px-3 py-2 text-xs"
          />
          {overLimit && (
            <p className="mt-1 text-[11px] text-[var(--status-err)]">
              已超出 80 字符上限，请精简后再保存。
            </p>
          )}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-4">
          <div className="flex flex-wrap items-center gap-2">
            {(extUser?.wechat_bound || extUser?.wechat_nickname) ? (
              <button
                type="button"
                disabled={syncingWx}
                onClick={() => void handleSyncWechatNickname()}
                className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs font-medium text-[var(--accent)] hover:opacity-90 disabled:opacity-60"
              >
                <MessageCircle className="h-3.5 w-3.5" />
                <span>{syncingWx ? '同步中...' : '使用微信昵称'}</span>
              </button>
            ) : onGoWechat ? (
              <button
                type="button"
                onClick={onGoWechat}
                className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--text-secondary)] hover:text-[var(--accent)]"
              >
                <MessageCircle className="h-3.5 w-3.5" />
                <span>绑定微信后可一键同步昵称</span>
              </button>
            ) : null}
            <button
              type="button"
              onClick={() => void refreshMe()}
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              <span>刷新资料</span>
            </button>
          </div>

          <button
            type="submit"
            disabled={saving || overLimit}
            className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60"
          >
            <Save className="h-3.5 w-3.5" />
            <span>{saving ? '保存中...' : '保存昵称'}</span>
          </button>
        </div>
          </div>
        </SplitScrollPane>

        <SplitScrollPane className="lg:col-span-5">
          <aside className="studio-card space-y-3.5 rounded-2xl p-5">
        <h3 className="text-sm font-semibold text-[var(--text-primary)]">账号与工作空间只读信息</h3>
        <div className="space-y-2.5 text-xs">
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3">
            <div className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
              <UserIcon className="h-3.5 w-3.5" />
              <span>登录用户名</span>
            </div>
            <div className="mt-1 font-mono font-medium text-[var(--text-primary)]">
              {user?.username || '未登录访客'}
            </div>
          </div>
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3">
              <div className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]"><Mail className="h-3.5 w-3.5" /><span>绑定邮箱</span></div>
              <div className="mt-1 truncate font-mono text-[var(--text-primary)]">{user?.email || '未填写'}</div>
            </div>
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3">
              <div className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]"><Smartphone className="h-3.5 w-3.5" /><span>手机号</span></div>
              <div className="mt-1 truncate font-mono text-[var(--text-primary)]">{extUser?.phone || '未填写'}</div>
            </div>
          </div>
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3">
            <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
              <span className="inline-flex items-center gap-1.5"><MessageCircle className="h-3.5 w-3.5" /><span>微信绑定</span></span>
              <span className={extUser?.wechat_bound ? 'font-medium text-[var(--status-ok)]' : 'text-[var(--text-muted)]'}>
                {extUser?.wechat_bound ? '已绑定' : '未绑定'}
              </span>
            </div>
            {extUser?.wechat_nickname && (
              <div className="mt-1 text-[var(--text-primary)]">微信昵称：{extUser.wechat_nickname}</div>
            )}
          </div>
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3">
            <div className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
              <Building2 className="h-3.5 w-3.5" />
              <span>隔离工作空间</span>
            </div>
            <div className="mt-1 font-medium text-[var(--text-primary)]">
              {user?.workspace?.name || '默认创作者空间'}
            </div>
            <div className="mt-0.5 font-mono text-[11px] text-[var(--text-muted)]">
              ID: {user?.workspace_id || user?.workspace?.id || '--'}
            </div>
          </div>
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3">
            <div className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
              <Shield className="h-3.5 w-3.5" />
              <span>账号权限角色</span>
            </div>
            <div className="mt-1 font-mono text-[var(--text-primary)]">
              {user?.role === 'admin' ? 'admin · 系统管理员' : 'creator · 创作者'}
            </div>
          </div>
        </div>
        {onGoSecurity && (
          <div className="border-t border-[var(--border-subtle)] pt-3">
            <button
              type="button"
              onClick={onGoSecurity}
              className="flex w-full items-center justify-between rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2.5 text-xs font-medium text-[var(--accent)] hover:opacity-90"
            >
              <span className="inline-flex items-center gap-1.5">
                <KeyRound className="h-3.5 w-3.5" />
                <span>修改登录密码 / 会话安全</span>
              </span>
              <ArrowRight className="h-3.5 w-3.5" />
            </button>
          </div>
        )}
          </aside>
        </SplitScrollPane>
      </SplitScrollGrid>
    </form>
  );
};
