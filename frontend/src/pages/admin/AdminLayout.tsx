import React, { useState } from 'react';
import { Outlet } from 'react-router-dom';
import { AuthModal } from '@/components/common/AuthModal';
import { AdminSidebar } from './AdminSidebar';
import { AdminTopBar } from './AdminTopBar';

const ADMIN_SIDEBAR_COLLAPSE_KEY = 'opc-admin-sidebar-collapsed';

function readInitialAdminCollapsed(): boolean {
  try {
    return window.localStorage.getItem(ADMIN_SIDEBAR_COLLAPSE_KEY) === '1';
  } catch {
    return false;
  }
}

/**
 * 独立后台管理双主题壳层：
 * 包含左侧可折叠权限导航栏、顶栏面包屑与三态主题切换、主内容视口及认证弹窗
 */
export const AdminLayout: React.FC = () => {
  const [collapsed, setCollapsed] = useState<boolean>(readInitialAdminCollapsed);
  const [mobileOpen, setMobileOpen] = useState(false);

  const toggleCollapse = () => {
    setCollapsed((prev) => {
      const next = !prev;
      try {
        window.localStorage.setItem(ADMIN_SIDEBAR_COLLAPSE_KEY, next ? '1' : '0');
      } catch {
        // 隐私模式静默忽略
      }
      return next;
    });
  };

  return (
    <div className="flex h-screen w-full overflow-hidden bg-[var(--bg-canvas)] text-[var(--text-primary)]">
      <AdminSidebar
        collapsed={collapsed}
        mobileOpen={mobileOpen}
        onToggleCollapse={toggleCollapse}
        onCloseMobile={() => setMobileOpen(false)}
      />

      <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
        <AdminTopBar onOpenMobileMenu={() => setMobileOpen(true)} />

        <main className="flex-1 overflow-y-auto px-4 py-5 pb-12 lg:px-8 lg:py-6 lg:pb-12">
          <div className="mx-auto w-full max-w-[1440px]">
            <Outlet />
          </div>
        </main>
      </div>

      <AuthModal />
    </div>
  );
};
