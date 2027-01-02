import { useEffect, useState } from 'react';
import { useAuth, type AuthModalTab, type SmsScene } from '@/contexts/AuthContext';
import type { AuthUser } from '@/types/api';

const PHONE_REGEX = /^1[3-9]\d{9}$/;
const SMS_CODE_REGEX = /^\d{6}$/;

export function isValidPasswordRule(pwd: string): boolean {
  return (
    pwd.length >= 8 &&
    pwd.length <= 128 &&
    /[A-Z]/.test(pwd) &&
    /[a-z]/.test(pwd) &&
    /\d/.test(pwd)
  );
}

export interface UseAuthFormOptions {
  initialTab?: AuthModalTab;
  resetSignal?: unknown;
  onSuccess?: (user: AuthUser) => void;
}

/**
 * 封装登录、短信验证码发送倒计时、创作者注册与手机找回密码状态逻辑
 */
export function useAuthForm({ initialTab = 'login', resetSignal, onSuccess }: UseAuthFormOptions) {
  const { login, register, sendSmsCode, resetPasswordBySms, bootstrap } = useAuth();
  const allowRegistration = bootstrap.allow_registration !== false;
  const resolveTab = (target: AuthModalTab): AuthModalTab =>
    target === 'register' && !allowRegistration ? 'login' : target;

  const [tab, setTab] = useState<AuthModalTab>(resolveTab(initialTab));
  const [username, setUsername] = useState('');
  const [nickname, setNickname] = useState('');
  const [phone, setPhone] = useState('');
  const [smsCode, setSmsCode] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [regEditable, setRegEditable] = useState(false);
  const [captchaModalOpen, setCaptchaModalOpen] = useState(false);
  const [registerCooldown, setRegisterCooldown] = useState(0);
  const [resetCooldown, setResetCooldown] = useState(0);
  const [sendingSms, setSendingSms] = useState(false);
  const [smsNotice, setSmsNotice] = useState('');
  const [successNotice, setSuccessNotice] = useState('');
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const cooldown = tab === 'reset' ? resetCooldown : registerCooldown;
  const hasActiveCooldown = registerCooldown > 0 || resetCooldown > 0;

  useEffect(() => {
    setTab(resolveTab(initialTab));
    setSmsCode('');
    setPassword('');
    setConfirmPassword('');
    setRegEditable(false);
    setCaptchaModalOpen(false);
    setError('');
    setSmsNotice('');
    setSuccessNotice('');
  }, [initialTab, allowRegistration, resetSignal]);

  useEffect(() => {
    if (!hasActiveCooldown) return undefined;
    const timer = window.setInterval(() => {
      setRegisterCooldown((prev) => (prev <= 1 ? 0 : prev - 1));
      setResetCooldown((prev) => (prev <= 1 ? 0 : prev - 1));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [hasActiveCooldown]);

  const switchTab = (next: AuthModalTab) => {
    if (next === 'register' && !allowRegistration) return;
    setTab(next);
    if (next === 'register') {
      setUsername('');
      setNickname('');
      setPhone('');
    } else if (next === 'reset' && PHONE_REGEX.test(username.trim())) {
      setPhone(username.trim());
    }
    setRegEditable(false);
    setCaptchaModalOpen(false);
    setSmsCode('');
    setPassword('');
    setConfirmPassword('');
    setError('');
    setSmsNotice('');
    setSuccessNotice('');
  };

  const unlockRegInputs = () => setRegEditable(true);

  const openCaptchaForSms = () => {
    setError('');
    setSmsNotice('');
    setSuccessNotice('');
    if (tab === 'register' && !allowRegistration) {
      setError('当前系统已关闭公开注册');
      return;
    }
    if (cooldown > 0) return;
    const trimmedPhone = phone.trim();
    if (!PHONE_REGEX.test(trimmedPhone)) {
      setError('请输入正确的 11 位手机号码');
      return;
    }
    setCaptchaModalOpen(true);
  };

  const closeCaptchaModal = () => setCaptchaModalOpen(false);

  const submitSmsWithCaptcha = async (captchaId: string, captchaCode: string) => {
    setError('');
    setSmsNotice('');
    const trimmedPhone = phone.trim();
    if (!PHONE_REGEX.test(trimmedPhone)) {
      setCaptchaModalOpen(false);
      setError('请输入正确的 11 位手机号码');
      return;
    }
    const scene: SmsScene = tab === 'reset' ? 'reset_password' : 'register';
    setSendingSms(true);
    try {
      const res = await sendSmsCode(trimmedPhone, scene, {
        captcha_id: captchaId,
        captcha_code: captchaCode,
      });
      const sec = res.cooldown_seconds && res.cooldown_seconds > 0 ? res.cooldown_seconds : 60;
      if (scene === 'reset_password') {
        setResetCooldown(sec);
      } else {
        setRegisterCooldown(sec);
      }
      setCaptchaModalOpen(false);
      setSmsNotice(`验证码已发送至 ${res.phone_masked || trimmedPhone}，5 分钟内有效`);
    } catch (err) {
      const msg = err instanceof Error ? err.message : '发送短信验证码失败，请稍后重试';
      if (msg.includes('图形验证码') || msg.includes('人机安全验证')) {
        throw err instanceof Error ? err : new Error(msg);
      }
      setCaptchaModalOpen(false);
      setError(msg);
    } finally {
      setSendingSms(false);
    }
  };

  const handleSubmit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    setError('');
    setSuccessNotice('');
    if (tab === 'register' && !allowRegistration) {
      setError('当前系统已关闭公开注册，请联系管理员分配账号');
      return;
    }
    if (tab !== 'reset') {
      const trimmedUser = username.trim();
      if (trimmedUser.length < 3) {
        setError(tab === 'login' ? '请输入至少 3 位的用户名或手机号' : '账号长度至少为 3 个字符');
        return;
      }
      if (tab === 'login' && !password) {
        setError('请输入登录密码');
        return;
      }
    }
    if (tab === 'register' || tab === 'reset') {
      const trimmedPhone = phone.trim();
      const trimmedCode = smsCode.trim();
      if (!PHONE_REGEX.test(trimmedPhone)) {
        setError('请输入正确的 11 位手机号码');
        return;
      }
      if (!SMS_CODE_REGEX.test(trimmedCode)) {
        setError('请输入 6 位数字短信验证码');
        return;
      }
      if (!isValidPasswordRule(password)) {
        setError('密码须为 8–128 位，且包含大小写字母和数字');
        return;
      }
      if (password !== confirmPassword) {
        setError('两次输入的密码不一致');
        return;
      }
    }

    setSubmitting(true);
    try {
      if (tab === 'reset') {
        const trimmedPhone = phone.trim();
        const res = await resetPasswordBySms({
          phone: trimmedPhone,
          sms_code: smsCode.trim(),
          new_password: password,
          confirm_password: confirmPassword,
        });
        setTab('login');
        setUsername(trimmedPhone);
        setPassword('');
        setConfirmPassword('');
        setSmsCode('');
        setSmsNotice('');
        setSuccessNotice(res.message || '密码重置成功，请使用新密码登录工作台');
        return;
      }
      const trimmedUser = username.trim();
      const authed =
        tab === 'login'
          ? await login(trimmedUser, password)
          : await register({
              username: trimmedUser,
              password,
              confirm_password: confirmPassword,
              nickname: nickname.trim() || undefined,
              phone: phone.trim(),
              sms_code: smsCode.trim(),
            });
      setPassword('');
      setConfirmPassword('');
      setSmsCode('');
      onSuccess?.(authed);
    } catch (err) {
      setError(err instanceof Error ? err.message : '认证请求失败，请检查网络或凭据');
    } finally {
      setSubmitting(false);
    }
  };

  return {
    allowRegistration,
    tab,
    switchTab,
    username,
    setUsername,
    nickname,
    setNickname,
    phone,
    setPhone,
    smsCode,
    setSmsCode,
    password,
    setPassword,
    confirmPassword,
    setConfirmPassword,
    showPassword,
    setShowPassword,
    regEditable,
    unlockRegInputs,
    captchaModalOpen,
    openCaptchaForSms,
    closeCaptchaModal,
    submitSmsWithCaptcha,
    cooldown,
    sendingSms,
    smsNotice,
    successNotice,
    error,
    submitting,
    handleSubmit,
  };
}
