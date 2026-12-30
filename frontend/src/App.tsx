import React, { Suspense, lazy } from 'react';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { ThemeProvider } from '@/contexts/ThemeContext';
import { AuthProvider, useAuth } from '@/contexts/AuthContext';
import { AppShell } from '@/components/layout/AppShell';
import { RequireAuthGuard } from '@/components/common/RequireAuthGuard';
import { FrontModuleGuard } from '@/components/common/FrontModuleGuard';
import { AdminGuard } from '@/pages/admin/AdminGuard';
import { AdminLayout } from '@/pages/admin/AdminLayout';
import { getFirstAccessibleFrontPath } from '@/routes/modules';

const LoginPage = lazy(() => import('@/pages/login'));

// 后台 9 大管理板块按目录独立拆包懒加载
const AdminOverviewPage = lazy(() => import('@/pages/admin/overview'));
const AdminUsersPage = lazy(() => import('@/pages/admin/users'));
const AdminRolesPage = lazy(() => import('@/pages/admin/roles'));
const AdminPointsPage = lazy(() => import('@/pages/admin/points'));
const AdminSettingsPage = lazy(() => import('@/pages/admin/settings'));
const AdminModelsPage = lazy(() => import('@/pages/admin/models'));
const AdminPromptsPage = lazy(() => import('@/pages/admin/prompts'));
const AdminAssetsPage = lazy(() => import('@/pages/admin/assets'));
const AdminOutputsPage = lazy(() => import('@/pages/admin/outputs'));
const AdminSystemCenterPage = lazy(() => import('@/pages/admin/system-center'));

// 按 21 个独立模块拆包懒加载，后续业务工蜂零冲突独立开发
const AiAssistantPage = lazy(() => import('@/pages/ai-assistant'));
const WechatKfPage = lazy(() => import('@/pages/wechat-kf'));
const ImageGenPage = lazy(() => import('@/pages/image-gen'));
const VideoGenPage = lazy(() => import('@/pages/video-gen'));
const Product360Page = lazy(() => import('@/pages/product-360'));
const SmartClipPage = lazy(() => import('@/pages/smart-clip'));
const DirectorStoryboardPage = lazy(() => import('@/pages/director-storyboard'));
const DigitalHumanPage = lazy(() => import('@/pages/digital-human'));
const MusicStudioPage = lazy(() => import('@/pages/music-studio'));
const VoiceLabPage = lazy(() => import('@/pages/voice-lab'));
const VideoHdPage = lazy(() => import('@/pages/video-hd'));
const CharacterLibPage = lazy(() => import('@/pages/character-lib'));
const AssetLibPage = lazy(() => import('@/pages/asset-lib'));
const ApiConfigPage = lazy(() => import('@/pages/api-config'));
const VideoAnalysisPage = lazy(() => import('@/pages/video-analysis'));
const VideoReplicaPage = lazy(() => import('@/pages/video-replica'));
const HistoryProjectsPage = lazy(() => import('@/pages/history-projects'));
const PromptLibraryPage = lazy(() => import('@/pages/prompt-library'));
const DramaWorkshopPage = lazy(() => import('@/pages/drama-workshop'));
const SystemCenterPage = lazy(() => import('@/pages/system-center'));
const MemberCenterPage = lazy(() => import('@/pages/member-center'));

const PageLoadingFallback: React.FC = () => (
  <div className="flex min-h-[280px] items-center justify-center">
    <div className="flex items-center gap-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 py-2.5 text-xs text-[var(--text-secondary)] shadow-[var(--shadow-card)]">
      <span className="h-2.5 w-2.5 animate-pulse rounded-full bg-[var(--accent)]" />
      <span>正在加载工作台模块...</span>
    </div>
  </div>
);

const FrontIndexRedirect: React.FC = () => {
  const { bootstrap, user } = useAuth();
  return <Navigate to={getFirstAccessibleFrontPath(bootstrap, user)} replace />;
};

export const App: React.FC = () => (
  <ThemeProvider>
    <AuthProvider>
      <BrowserRouter>
        <Suspense fallback={<PageLoadingFallback />}>
          <Routes>
            {/* 独立登录与短信注册页面（未登录默认进入） */}
            <Route path="/login" element={<LoginPage />} />

            {/* 后台管理独立双主题壳层与 RBAC 路由树 */}
            <Route
              path="/admin"
              element={
                <AdminGuard withAuthModal>
                  <AdminLayout />
                </AdminGuard>
              }
            >
              <Route index element={<Navigate to="/admin/overview" replace />} />
              <Route
                path="overview"
                element={
                  <AdminGuard requiredPermission="admin:overview:view">
                    <AdminOverviewPage />
                  </AdminGuard>
                }
              />
              <Route
                path="users"
                element={
                  <AdminGuard requiredPermission="admin:users:view">
                    <AdminUsersPage />
                  </AdminGuard>
                }
              />
              <Route
                path="roles"
                element={
                  <AdminGuard requiredPermission="admin:roles:view">
                    <AdminRolesPage />
                  </AdminGuard>
                }
              />
              <Route
                path="points"
                element={
                  <AdminGuard requiredPermission="admin:points:view">
                    <AdminPointsPage />
                  </AdminGuard>
                }
              />
              <Route
                path="settings"
                element={
                  <AdminGuard requiredPermission="admin:settings:view">
                    <AdminSettingsPage />
                  </AdminGuard>
                }
              />
              <Route
                path="models"
                element={
                  <AdminGuard requiredPermission="admin:models:view">
                    <AdminModelsPage />
                  </AdminGuard>
                }
              />
              <Route
                path="prompts"
                element={
                  <AdminGuard requiredPermission="admin:prompts:view">
                    <AdminPromptsPage />
                  </AdminGuard>
                }
              />
              <Route
                path="assets"
                element={
                  <AdminGuard requiredPermission="admin:assets:view">
                    <AdminAssetsPage />
                  </AdminGuard>
                }
              />
              <Route
                path="outputs"
                element={
                  <AdminGuard requiredPermission="admin:assets:view">
                    <AdminOutputsPage />
                  </AdminGuard>
                }
              />
              <Route
                path="system-center"
                element={
                  <AdminGuard requiredPermission="admin:system:view">
                    <AdminSystemCenterPage />
                  </AdminGuard>
                }
              />
              <Route path="*" element={<Navigate to="/admin/overview" replace />} />
            </Route>

            {/* 前台工作台路由：强制登录后访问，并按角色菜单权限守卫各模块 */}
            <Route
              element={
                <RequireAuthGuard>
                  <AppShell />
                </RequireAuthGuard>
              }
            >
              <Route index element={<FrontIndexRedirect />} />
              <Route path="/ai-assistant" element={<FrontModuleGuard slug="ai-assistant"><AiAssistantPage /></FrontModuleGuard>} />
              <Route path="/wechat-kf" element={<FrontModuleGuard slug="wechat-kf"><WechatKfPage /></FrontModuleGuard>} />
              <Route path="/image-gen" element={<FrontModuleGuard slug="image-gen"><ImageGenPage /></FrontModuleGuard>} />
              <Route path="/video-gen" element={<FrontModuleGuard slug="video-gen"><VideoGenPage /></FrontModuleGuard>} />
              <Route path="/product-360" element={<FrontModuleGuard slug="product-360"><Product360Page /></FrontModuleGuard>} />
              <Route path="/smart-clip" element={<FrontModuleGuard slug="smart-clip"><SmartClipPage /></FrontModuleGuard>} />
              <Route path="/director-storyboard" element={<FrontModuleGuard slug="director-storyboard"><DirectorStoryboardPage /></FrontModuleGuard>} />
              <Route path="/digital-human" element={<FrontModuleGuard slug="digital-human"><DigitalHumanPage /></FrontModuleGuard>} />
              <Route path="/music-studio" element={<FrontModuleGuard slug="music-studio"><MusicStudioPage /></FrontModuleGuard>} />
              <Route path="/voice-lab" element={<FrontModuleGuard slug="voice-lab"><VoiceLabPage /></FrontModuleGuard>} />
              <Route path="/video-hd" element={<FrontModuleGuard slug="video-hd"><VideoHdPage /></FrontModuleGuard>} />
              <Route path="/character-lib" element={<FrontModuleGuard slug="character-lib"><CharacterLibPage /></FrontModuleGuard>} />
              <Route path="/asset-lib" element={<FrontModuleGuard slug="asset-lib"><AssetLibPage /></FrontModuleGuard>} />
              <Route path="/api-config" element={<FrontModuleGuard slug="api-config"><ApiConfigPage /></FrontModuleGuard>} />
              <Route path="/video-analysis" element={<FrontModuleGuard slug="video-analysis"><VideoAnalysisPage /></FrontModuleGuard>} />
              <Route path="/video-replica" element={<FrontModuleGuard slug="video-replica"><VideoReplicaPage /></FrontModuleGuard>} />
              <Route path="/history-projects" element={<FrontModuleGuard slug="history-projects"><HistoryProjectsPage /></FrontModuleGuard>} />
              <Route path="/prompt-library" element={<FrontModuleGuard slug="prompt-library"><PromptLibraryPage /></FrontModuleGuard>} />
              <Route path="/drama-workshop" element={<FrontModuleGuard slug="drama-workshop"><DramaWorkshopPage /></FrontModuleGuard>} />
              <Route path="/system-center" element={<FrontModuleGuard slug="system-center"><SystemCenterPage /></FrontModuleGuard>} />
              <Route path="/member-center" element={<FrontModuleGuard slug="member-center"><MemberCenterPage /></FrontModuleGuard>} />
              <Route path="*" element={<FrontIndexRedirect />} />
            </Route>
          </Routes>
        </Suspense>
      </BrowserRouter>
    </AuthProvider>
  </ThemeProvider>
);

export default App;
