import React from 'react';
import { ArrowLeft, CheckCircle2, Eye, EyeOff, KeyRound, Loader2, Lock, ShieldCheck, Smartphone, User } from 'lucide-react';
import type { AuthModalTab } from '@/contexts/AuthContext';
import type { AuthUser } from '@/types/api';
import { ResetPasswordFields } from './ResetPasswordFields';
import { SmsCaptchaModal } from './SmsCaptchaModal';
import { useAuthForm } from './useAuthForm';

interface AuthFormPanelProps {
  variant?: 'page' | 'modal';
  initialTab?: AuthModalTab;
  resetSignal?: unknown;
  onSuccess?: (user: AuthUser) => void;
}

/** 登录与短信注册双态表单面板（支持独立浅紫科技登录页与双主题弹窗两种视觉模式） */
export const AuthFormPanel: React.FC<AuthFormPanelProps> = ({
  variant = 'page',
  initialTab = 'login',
  resetSignal,
  onSuccess,
}) => {
  const f = useAuthForm({ initialTab, resetSignal, onSuccess });
  const isPage = variant === 'page';

  const labelCls = isPage ? 'text-xs font-medium text-[#334155]' : 'text-xs font-medium text-[var(--text-secondary)]';
  const inputBase = isPage
    ? 'w-full rounded-xl border border-[#DCE1F4] bg-[#F6F7FD] text-sm text-[#0F172A] placeholder:text-[#94A3B8] focus:border-[#4F46E5] focus:bg-white focus:outline-none focus:ring-4 focus:ring-[#4F46E5]/10 transition-all'
    : 'studio-input w-full rounded-xl text-sm';
  const iconCls = isPage ? 'pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[#64748B]' : 'pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-muted)]';
  const tabWrapCls = isPage
    ? 'grid grid-cols-2 rounded-xl border border-[#E2E6F6] bg-[#F1F3FC] p-1'
    : 'grid grid-cols-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-1';

  return (
    <div>
      {f.tab === 'reset' ? (
        <div
          className={`flex items-center justify-between gap-2 rounded-xl border px-3 py-2 ${
            isPage
              ? 'border-[#E2E6F6] bg-[#F1F3FC]'
              : 'border-[var(--border-subtle)] bg-[var(--bg-input)]'
          }`}
        >
          <button
            type="button"
            onClick={() => f.switchTab('login')}
            className={`inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs font-semibold transition-colors ${
              isPage
                ? 'text-[#4F46E5] hover:bg-white'
                : 'text-[var(--accent)] hover:bg-[var(--bg-surface)]'
            }`}
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            <span>返回登录</span>
          </button>
          <span className={`text-xs font-semibold ${isPage ? 'text-[#0F172A]' : 'text-[var(--text-primary)]'}`}>
            通过手机验证码找回密码
          </span>
        </div>
      ) : (
        <div className={tabWrapCls}>
          {(['login', 'register'] as const).map((item) => {
            const disabledReg = item === 'register' && !f.allowRegistration;
            const active = f.tab === item;
            return (
              <button
                key={item}
                type="button"
                disabled={disabledReg}
                onClick={() => f.switchTab(item)}
                className={`rounded-lg py-2 text-xs font-semibold transition-all ${
                  disabledReg
                    ? 'cursor-not-allowed opacity-50 text-slate-400'
                    : active
                      ? isPage
                        ? 'bg-white text-[#4F46E5] shadow-sm'
                        : 'bg-[var(--bg-surface)] text-[var(--accent)] shadow-sm'
                      : isPage
                        ? 'text-[#64748B] hover:text-[#0F172A]'
                        : 'text-[var(--text-muted)] hover:text-[var(--text-primary)]'
                }`}
              >
                {item === 'login' ? '账号登录' : f.allowRegistration ? '创作者注册' : '注册已关闭'}
              </button>
            );
          })}
        </div>
      )}

      {f.tab !== 'reset' && !f.allowRegistration && (
        <div className={`mt-3 rounded-xl border px-3.5 py-2.5 text-xs leading-relaxed ${isPage ? 'border-[#E2E6F6] bg-[#F6F7FD] text-[#475569]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
          当前平台已关闭自助注册通道，请联系系统管理员在后台「用户管理」中分配账号。
        </div>
      )}

      {f.tab === 'register' && f.allowRegistration && (
        <div className={`mt-3 rounded-xl border px-3 py-2 text-[11px] leading-relaxed ${isPage ? 'border-indigo-200/80 bg-indigo-50/70 text-indigo-700' : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'}`}>
          新注册用户将自动授予「创作者」角色，请先完成 11 位手机号短信验证。
        </div>
      )}

      {f.tab === 'reset' && (
        <div className={`mt-3 rounded-xl border px-3 py-2 text-[11px] leading-relaxed ${isPage ? 'border-indigo-200/80 bg-indigo-50/70 text-indigo-700' : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'}`}>
          验证账号绑定的 11 位手机号并设置新密码；重置成功后全端历史登录会话将立即失效。
        </div>
      )}

      {f.tab === 'login' && f.successNotice && (
        <div className={`mt-3 flex items-start gap-2 rounded-xl border px-3 py-2 text-xs leading-relaxed ${isPage ? 'border-emerald-200 bg-emerald-50 text-emerald-700' : 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]'}`}>
          <CheckCircle2 className="mt-0.5 h-3.5 w-3.5 shrink-0" />
          <span>{f.successNotice}</span>
        </div>
      )}

      <form key={f.tab} autoComplete={f.tab === 'login' ? 'on' : 'off'} onSubmit={(e) => void f.handleSubmit(e)} className="mt-4 space-y-3.5">
        {f.tab === 'reset' ? (
          <ResetPasswordFields
            isPage={isPage}
            labelCls={labelCls}
            inputBase={inputBase}
            iconCls={iconCls}
            phone={f.phone}
            onPhoneChange={f.setPhone}
            smsCode={f.smsCode}
            onSmsCodeChange={f.setSmsCode}
            password={f.password}
            onPasswordChange={f.setPassword}
            confirmPassword={f.confirmPassword}
            onConfirmPasswordChange={f.setConfirmPassword}
            showPassword={f.showPassword}
            onTogglePassword={() => f.setShowPassword((v) => !v)}
            regEditable={f.regEditable}
            unlockRegInputs={f.unlockRegInputs}
            sendingSms={f.sendingSms}
            cooldown={f.cooldown}
            smsNotice={f.smsNotice}
            onOpenCaptcha={f.openCaptchaForSms}
          />
        ) : (
          <>
        <div>
          <label className={`mb-1.5 block ${labelCls}`}>
            {f.tab === 'login' ? '登录账号 / 手机号' : '登录用户名'}
          </label>
          <div className="relative">
            <User className={iconCls} />
            <input
              type="text"
              name={f.tab === 'register' ? 'reg_username' : 'username'}
              autoComplete={f.tab === 'register' ? 'off' : 'username'}
              readOnly={f.tab === 'register' && !f.regEditable}
              onFocus={f.tab === 'register' ? f.unlockRegInputs : undefined}
              onMouseDown={f.tab === 'register' ? f.unlockRegInputs : undefined}
              data-lpignore={f.tab === 'register' ? 'true' : undefined}
              data-1p-ignore={f.tab === 'register' ? 'true' : undefined}
              data-bwignore={f.tab === 'register' ? 'true' : undefined}
              data-form-type={f.tab === 'register' ? 'other' : undefined}
              required
              value={f.username}
              onChange={(e) => f.setUsername(e.target.value)}
              placeholder={f.tab === 'login' ? '请输入用户名或已绑定手机号' : '请输入 3–64 位用户名'}
              className={`${inputBase} py-2.5 pl-9 pr-3`}
            />
          </div>
        </div>

        {f.tab === 'register' && (
          <>
            <div>
              <label className={`mb-1.5 block ${labelCls}`}>创作者昵称（可选）</label>
              <input
                type="text"
                name="reg_nickname"
                autoComplete="off"
                readOnly={!f.regEditable}
                onFocus={f.unlockRegInputs}
                onMouseDown={f.unlockRegInputs}
                data-lpignore="true"
                data-1p-ignore="true"
                data-bwignore="true"
                data-form-type="other"
                maxLength={80}
                value={f.nickname}
                onChange={(e) => f.setNickname(e.target.value)}
                placeholder="用于工作台与团队空间展示"
                className={`${inputBase} px-3.5 py-2.5`}
              />
            </div>

            <div>
              <label className={`mb-1.5 block ${labelCls}`}>手机号码</label>
              <div className="flex items-stretch gap-2">
                <div className="relative flex-1">
                  <Smartphone className={iconCls} />
                  <input
                    type="tel"
                    name="reg_phone"
                    autoComplete="off"
                    readOnly={!f.regEditable}
                    onFocus={f.unlockRegInputs}
                    onMouseDown={f.unlockRegInputs}
                    data-lpignore="true"
                    data-1p-ignore="true"
                    data-bwignore="true"
                    data-form-type="other"
                    inputMode="numeric"
                    maxLength={11}
                    required
                    value={f.phone}
                    onChange={(e) => f.setPhone(e.target.value.replace(/\D/g, '').slice(0, 11))}
                    placeholder="请输入 11 位手机号"
                    className={`${inputBase} py-2.5 pl-9 pr-3 font-mono`}
                  />
                </div>
                <button
                  type="button"
                  disabled={f.sendingSms || f.cooldown > 0}
                  onClick={f.openCaptchaForSms}
                  className={`shrink-0 rounded-xl border px-3.5 text-xs font-semibold transition-all disabled:cursor-not-allowed disabled:opacity-60 ${
                    isPage
                      ? 'border-[#C7D2FE] bg-[#EEF2FF] text-[#4338CA] hover:bg-[#E0E7FF]'
                      : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]'
                  }`}
                >
                  {f.sendingSms ? '发送中...' : f.cooldown > 0 ? `${f.cooldown}s 后重试` : '获取验证码'}
                </button>
              </div>
              {f.smsNotice && (
                <div className={`mt-1.5 text-[11px] font-medium ${isPage ? 'text-emerald-600' : 'text-[var(--status-ok)]'}`}>
                  {f.smsNotice}
                </div>
              )}
            </div>

            <div>
              <label className={`mb-1.5 block ${labelCls}`}>短信验证码</label>
              <div className="relative">
                <KeyRound className={iconCls} />
                <input
                  type="text"
                  name="reg_sms_code"
                  autoComplete="off"
                  readOnly={!f.regEditable}
                  onFocus={f.unlockRegInputs}
                  onMouseDown={f.unlockRegInputs}
                  data-lpignore="true"
                  data-1p-ignore="true"
                  data-bwignore="true"
                  data-form-type="other"
                  inputMode="numeric"
                  maxLength={6}
                  required
                  value={f.smsCode}
                  onChange={(e) => f.setSmsCode(e.target.value.replace(/\D/g, '').slice(0, 6))}
                  placeholder="请输入 6 位数字验证码"
                  className={`${inputBase} py-2.5 pl-9 pr-3 font-mono tracking-widest`}
                />
              </div>
            </div>
          </>
        )}

        <div>
          <div className="mb-1.5 flex items-center justify-between">
            <label className={labelCls}>密码</label>
            {f.tab === 'login' ? (
              <button
                type="button"
                onClick={() => f.switchTab('reset')}
                className={`text-xs font-medium transition-colors ${isPage ? 'text-[#4F46E5] hover:text-[#4338CA]' : 'text-[var(--accent)] hover:underline'}`}
              >
                忘记密码？
              </button>
            ) : (
              <span className={`font-mono text-[11px] ${isPage ? 'text-[#64748B]' : 'text-[var(--text-muted)]'}`}>
                8 位以上，含大小写字母与数字
              </span>
            )}
          </div>
          <div className="relative">
            <Lock className={iconCls} />
            <input
              type={f.showPassword ? 'text' : 'password'}
              name={f.tab === 'register' ? 'reg_new_password' : 'password'}
              autoComplete={f.tab === 'login' ? 'current-password' : 'new-password'}
              readOnly={f.tab === 'register' && !f.regEditable}
              onFocus={f.tab === 'register' ? f.unlockRegInputs : undefined}
              onMouseDown={f.tab === 'register' ? f.unlockRegInputs : undefined}
              data-lpignore={f.tab === 'register' ? 'true' : undefined}
              data-1p-ignore={f.tab === 'register' ? 'true' : undefined}
              data-bwignore={f.tab === 'register' ? 'true' : undefined}
              data-form-type={f.tab === 'register' ? 'other' : undefined}
              required
              minLength={f.tab === 'register' ? 8 : undefined}
              maxLength={128}
              value={f.password}
              onChange={(e) => f.setPassword(e.target.value)}
              placeholder={f.tab === 'login' ? '请输入登录密码' : '请输入 8 位以上密码（含大小写字母和数字）'}
              className={`${inputBase} py-2.5 pl-9 pr-9`}
            />
            <button
              type="button"
              onClick={() => f.setShowPassword((v) => !v)}
              aria-label={f.showPassword ? '隐藏密码' : '显示密码'}
              className={`absolute right-2.5 top-1/2 -translate-y-1/2 ${isPage ? 'text-[#64748B] hover:text-[#0F172A]' : 'text-[var(--text-muted)] hover:text-[var(--text-primary)]'}`}
            >
              {f.showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
            </button>
          </div>
        </div>

        {f.tab === 'register' && (
          <div>
            <label className={`mb-1.5 block ${labelCls}`}>重复密码</label>
            <div className="relative">
              <Lock className={iconCls} />
              <input
                type={f.showPassword ? 'text' : 'password'}
                name="reg_confirm_password"
                autoComplete="new-password"
                readOnly={!f.regEditable}
                onFocus={f.unlockRegInputs}
                onMouseDown={f.unlockRegInputs}
                data-lpignore="true"
                data-1p-ignore="true"
                data-bwignore="true"
                data-form-type="other"
                required
                minLength={8}
                maxLength={128}
                value={f.confirmPassword}
                onChange={(e) => f.setConfirmPassword(e.target.value)}
                placeholder="请再次输入密码"
                className={`${inputBase} py-2.5 pl-9 pr-3`}
              />
            </div>
            {f.confirmPassword.length > 0 && f.confirmPassword !== f.password && (
              <p className={`mt-1 text-[11px] ${isPage ? 'text-red-600' : 'text-[var(--status-err)]'}`}>
                两次输入的密码不一致
              </p>
            )}
          </div>
        )}
          </>
        )}

        {f.error && (
          <div className={`rounded-xl border px-3 py-2 text-xs ${isPage ? 'border-red-200 bg-red-50 text-red-600' : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
            {f.error}
          </div>
        )}

        <button
          type="submit"
          disabled={f.submitting}
          className={`flex w-full items-center justify-center gap-2 rounded-xl py-2.5 text-sm font-semibold text-white shadow-sm transition-all disabled:opacity-60 ${
            isPage
              ? 'bg-gradient-to-r from-[#5B6CF9] to-[#4F46E5] shadow-indigo-500/25 hover:from-[#4F46E5] hover:to-[#4338CA]'
              : 'bg-[var(--accent)] text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]'
          }`}
        >
          {f.submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <ShieldCheck className="h-4 w-4" />}
          <span>
            {f.tab === 'login'
              ? '立即登录工作台'
              : f.tab === 'register'
                ? '验证并注册创作者账号'
                : '验证并重置密码'}
          </span>
        </button>
      </form>

      <SmsCaptchaModal
        open={f.captchaModalOpen}
        phone={f.phone}
        scene={f.tab === 'reset' ? 'reset_password' : 'register'}
        variant={variant}
        onClose={f.closeCaptchaModal}
        onConfirm={f.submitSmsWithCaptcha}
      />
    </div>
  );
};
