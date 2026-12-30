import React, { useMemo } from 'react';
import { Navigate, useLocation, useNavigate } from 'react-router-dom';
import { Loader2, ShieldCheck } from 'lucide-react';
import { AuthFormPanel } from '@/components/common/AuthFormPanel';
import { useAuth } from '@/contexts/AuthContext';
import { canAccessAdminConsole } from '@/pages/admin/adminNav';
import { getFirstAccessibleFrontPath, getModuleByPath, hasFrontMenuPermission } from '@/routes/modules';
import type { AuthUser } from '@/types/api';
import { LoginHeroPanel } from './LoginHeroPanel';

/**
 * 独立工作台登录/注册页面：
 * 1. 未登录全站访问入口，采用参考图一柔和浅紫蓝工程网格画布
 * 2. 左侧 1:1 复刻无限 TOKEN 与核心能力主视觉，右侧以高质感磨砂白登录卡片替代服务器图标
 */
export const LoginPage: React.FC = () => {
  const { user, loadingUser, bootstrap } = useAuth();
  const location = useLocation();
  const navigate = useNavigate();

  const rawRedirect = useMemo(() => {
    const sp = new URLSearchParams(location.search);
    const r = sp.get('redirect') || '';
    if (!r.startsWith('/') || r.startsWith('//') || r.startsWith('/login')) {
      return '';
    }
    return r;
  }, [location.search]);

  const resolveLandingPath = (targetUser: AuthUser): string => {
    if (rawRedirect) {
      if (rawRedirect.startsWith('/admin')) {
        if (canAccessAdminConsole(targetUser)) return rawRedirect;
      } else {
        const mod = getModuleByPath(rawRedirect);
        if (mod && hasFrontMenuPermission(mod.slug, bootstrap, targetUser)) {
          return rawRedirect;
        }
      }
    }
    return getFirstAccessibleFrontPath(bootstrap, targetUser);
  };

  if (loadingUser) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-gradient-to-br from-[#EAEBF9] via-[#F5F6FC] to-[#E5E7F7] px-4">
        <div className="flex items-center gap-2.5 rounded-2xl border border-[#DCE1F4] bg-white/85 px-5 py-3 text-sm text-[#334155] shadow-lg backdrop-blur-md">
          <Loader2 className="h-4 w-4 animate-spin text-[#4F46E5]" />
          <span>正在核验登录会话...</span>
        </div>
      </div>
    );
  }

  if (user) {
    return <Navigate to={resolveLandingPath(user)} replace />;
  }

  return (
    <div
      className="relative flex min-h-screen w-full items-center justify-center overflow-hidden px-4 py-8 sm:px-8 lg:px-14"
      style={{
        background: 'linear-gradient(135deg, #E7E9F7 0%, #F4F5FC 48%, #E4E6F6 100%)',
      }}
    >
      {/* 细工程格子网格底纹（复刻图一网格背景） */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0"
        style={{
          backgroundImage:
            'linear-gradient(to right, rgba(99,102,241,0.055) 1px, transparent 1px), linear-gradient(to bottom, rgba(99,102,241,0.055) 1px, transparent 1px)',
          backgroundSize: '42px 42px',
        }}
      />

      {/* 左侧浅紫圆弧 SVG 线条与左上柔和光晕 */}
      <svg
        aria-hidden="true"
        viewBox="0 0 1200 900"
        fill="none"
        className="pointer-events-none absolute inset-0 h-full w-full"
        preserveAspectRatio="xMidYMid slice"
      >
        <circle cx="90" cy="480" r="370" stroke="rgba(99, 102, 241, 0.14)" strokeWidth="1.2" />
        <circle cx="80" cy="480" r="560" stroke="rgba(99, 102, 241, 0.06)" strokeWidth="1" />
      </svg>
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -left-24 -top-24 h-[420px] w-[420px] rounded-full bg-indigo-400/12 blur-[100px]"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -right-24 bottom-0 h-[380px] w-[380px] rounded-full bg-violet-400/14 blur-[110px]"
      />

      {/* 主体双栏容器 */}
      <div className="relative z-10 mx-auto grid w-full max-w-[1260px] grid-cols-1 items-center gap-10 lg:grid-cols-12 lg:gap-12">
        <div className="lg:col-span-7">
          <LoginHeroPanel brandName={bootstrap.brand_name} />
        </div>

        {/* 右侧：替代服务器图标的高质感磨砂白玻璃登录卡片 */}
        <div className="lg:col-span-5 flex flex-col items-center lg:items-end">
          <div className="w-full max-w-[440px] rounded-[24px] border border-white/90 bg-white/88 p-6 sm:p-8 shadow-[0_24px_60px_rgba(79,70,229,0.12),0_4px_16px_rgba(15,23,42,0.05)] backdrop-blur-xl">
            <div className="mb-5 flex items-center justify-between gap-3">
              <div>
                <div className="font-mono text-[10px] font-semibold tracking-[0.22em] text-[#4F46E5] uppercase">
                  WORKSPACE AUTHENTICATION
                </div>
                <h2 className="mt-1 text-xl font-bold tracking-tight text-[#0F172A]">
                  {bootstrap.brand_name}
                </h2>
                <p className="mt-0.5 text-xs text-[#64748B]">{bootstrap.brand_subtitle}</p>
              </div>
              <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-indigo-200/80 bg-indigo-50 text-[#4F46E5]">
                <ShieldCheck className="h-5 w-5" />
              </div>
            </div>

            <AuthFormPanel
              variant="page"
              initialTab="login"
              onSuccess={(loggedInUser) => {
                navigate(resolveLandingPath(loggedInUser), { replace: true });
              }}
            />
          </div>

          <div className="mt-4 w-full max-w-[440px] text-center lg:text-right text-[11px] text-[#64748B]">
            {bootstrap.copyright_text}
          </div>
        </div>
      </div>
    </div>
  );
};

export default LoginPage;
