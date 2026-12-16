import React, { Suspense, lazy } from 'react';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { ThemeProvider } from '@/contexts/ThemeContext';
import { AuthProvider } from '@/contexts/AuthContext';
import { AppShell } from '@/components/layout/AppShell';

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

export const App: React.FC = () => (
  <ThemeProvider>
    <AuthProvider>
      <BrowserRouter>
        <Suspense fallback={<PageLoadingFallback />}>
          <Routes>
            <Route element={<AppShell />}>
              <Route index element={<Navigate to="/ai-assistant" replace />} />
              <Route path="/ai-assistant" element={<AiAssistantPage />} />
              <Route path="/wechat-kf" element={<WechatKfPage />} />
              <Route path="/image-gen" element={<ImageGenPage />} />
              <Route path="/video-gen" element={<VideoGenPage />} />
              <Route path="/product-360" element={<Product360Page />} />
              <Route path="/smart-clip" element={<SmartClipPage />} />
              <Route path="/director-storyboard" element={<DirectorStoryboardPage />} />
              <Route path="/digital-human" element={<DigitalHumanPage />} />
              <Route path="/music-studio" element={<MusicStudioPage />} />
              <Route path="/voice-lab" element={<VoiceLabPage />} />
              <Route path="/video-hd" element={<VideoHdPage />} />
              <Route path="/character-lib" element={<CharacterLibPage />} />
              <Route path="/asset-lib" element={<AssetLibPage />} />
              <Route path="/api-config" element={<ApiConfigPage />} />
              <Route path="/video-analysis" element={<VideoAnalysisPage />} />
              <Route path="/video-replica" element={<VideoReplicaPage />} />
              <Route path="/history-projects" element={<HistoryProjectsPage />} />
              <Route path="/prompt-library" element={<PromptLibraryPage />} />
              <Route path="/drama-workshop" element={<DramaWorkshopPage />} />
              <Route path="/system-center" element={<SystemCenterPage />} />
              <Route path="/member-center" element={<MemberCenterPage />} />
              <Route path="*" element={<Navigate to="/ai-assistant" replace />} />
            </Route>
          </Routes>
        </Suspense>
      </BrowserRouter>
    </AuthProvider>
  </ThemeProvider>
);

export default App;
