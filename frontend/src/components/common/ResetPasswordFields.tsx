import React from 'react';
import { Eye, EyeOff, KeyRound, Lock, Smartphone } from 'lucide-react';

interface ResetPasswordFieldsProps {
  isPage: boolean;
  labelCls: string;
  inputBase: string;
  iconCls: string;
  phone: string;
  onPhoneChange: (val: string) => void;
  smsCode: string;
  onSmsCodeChange: (val: string) => void;
  password: string;
  onPasswordChange: (val: string) => void;
  confirmPassword: string;
  onConfirmPasswordChange: (val: string) => void;
  showPassword: boolean;
  onTogglePassword: () => void;
  regEditable: boolean;
  unlockRegInputs: () => void;
  sendingSms: boolean;
  cooldown: number;
  smsNotice: string;
  onOpenCaptcha: () => void;
}

/** 手机短信验证码找回并重置密码输入字段组 */
export const ResetPasswordFields: React.FC<ResetPasswordFieldsProps> = ({
  isPage,
  labelCls,
  inputBase,
  iconCls,
  phone,
  onPhoneChange,
  smsCode,
  onSmsCodeChange,
  password,
  onPasswordChange,
  confirmPassword,
  onConfirmPasswordChange,
  showPassword,
  onTogglePassword,
  regEditable,
  unlockRegInputs,
  sendingSms,
  cooldown,
  smsNotice,
  onOpenCaptcha,
}) => {
  const antiAutofill = {
    readOnly: !regEditable,
    onFocus: unlockRegInputs,
    onMouseDown: unlockRegInputs,
    'data-lpignore': 'true',
    'data-1p-ignore': 'true',
    'data-bwignore': 'true',
    'data-form-type': 'other',
  };

  const sendBtnCls = isPage
    ? 'border-[#C7D2FE] bg-[#EEF2FF] text-[#4338CA] hover:bg-[#E0E7FF]'
    : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]';

  return (
    <>
      <div>
        <label className={`mb-1.5 block ${labelCls}`}>绑定手机号</label>
        <div className="flex items-stretch gap-2">
          <div className="relative flex-1">
            <Smartphone className={iconCls} />
            <input
              type="tel"
              name="reset_phone"
              autoComplete="off"
              inputMode="numeric"
              maxLength={11}
              required
              value={phone}
              onChange={(e) => onPhoneChange(e.target.value.replace(/\D/g, '').slice(0, 11))}
              placeholder="请输入账号绑定的 11 位手机号"
              className={`${inputBase} py-2.5 pl-9 pr-3 font-mono`}
              {...antiAutofill}
            />
          </div>
          <button
            type="button"
            disabled={sendingSms || cooldown > 0}
            onClick={onOpenCaptcha}
            className={`shrink-0 rounded-xl border px-3.5 text-xs font-semibold transition-all disabled:cursor-not-allowed disabled:opacity-60 ${sendBtnCls}`}
          >
            {sendingSms ? '发送中...' : cooldown > 0 ? `${cooldown}s 后重试` : '获取验证码'}
          </button>
        </div>
        {smsNotice && (
          <div className={`mt-1.5 text-[11px] font-medium ${isPage ? 'text-emerald-600' : 'text-[var(--status-ok)]'}`}>
            {smsNotice}
          </div>
        )}
      </div>

      <div>
        <label className={`mb-1.5 block ${labelCls}`}>短信验证码</label>
        <div className="relative">
          <KeyRound className={iconCls} />
          <input
            type="text"
            name="reset_sms_code"
            autoComplete="off"
            inputMode="numeric"
            maxLength={6}
            required
            value={smsCode}
            onChange={(e) => onSmsCodeChange(e.target.value.replace(/\D/g, '').slice(0, 6))}
            placeholder="请输入 6 位数字验证码"
            className={`${inputBase} py-2.5 pl-9 pr-3 font-mono tracking-widest`}
            {...antiAutofill}
          />
        </div>
      </div>

      <div>
        <div className="mb-1.5 flex items-center justify-between">
          <label className={labelCls}>新密码</label>
          <span className={`font-mono text-[11px] ${isPage ? 'text-[#64748B]' : 'text-[var(--text-muted)]'}`}>
            8 位以上，含大小写字母与数字
          </span>
        </div>
        <div className="relative">
          <Lock className={iconCls} />
          <input
            type={showPassword ? 'text' : 'password'}
            name="reset_new_password"
            autoComplete="new-password"
            required
            minLength={8}
            maxLength={128}
            value={password}
            onChange={(e) => onPasswordChange(e.target.value)}
            placeholder="请输入 8 位以上新密码（含大小写字母和数字）"
            className={`${inputBase} py-2.5 pl-9 pr-9`}
            {...antiAutofill}
          />
          <button
            type="button"
            onClick={onTogglePassword}
            aria-label={showPassword ? '隐藏密码' : '显示密码'}
            className={`absolute right-2.5 top-1/2 -translate-y-1/2 ${isPage ? 'text-[#64748B] hover:text-[#0F172A]' : 'text-[var(--text-muted)] hover:text-[var(--text-primary)]'}`}
          >
            {showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
          </button>
        </div>
      </div>

      <div>
        <label className={`mb-1.5 block ${labelCls}`}>确认新密码</label>
        <div className="relative">
          <Lock className={iconCls} />
          <input
            type={showPassword ? 'text' : 'password'}
            name="reset_confirm_password"
            autoComplete="new-password"
            required
            minLength={8}
            maxLength={128}
            value={confirmPassword}
            onChange={(e) => onConfirmPasswordChange(e.target.value)}
            placeholder="请再次输入新密码"
            className={`${inputBase} py-2.5 pl-9 pr-3`}
            {...antiAutofill}
          />
        </div>
        {confirmPassword.length > 0 && confirmPassword !== password && (
          <p className={`mt-1 text-[11px] ${isPage ? 'text-red-600' : 'text-[var(--status-err)]'}`}>
            两次输入的密码不一致
          </p>
        )}
      </div>
    </>
  );
};
