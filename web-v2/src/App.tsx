import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AuthProvider, useAuth } from './core/auth/AuthContext';
import { LoginScreen } from './features/auth/LoginScreen';
import { CharacterLibraryScreen } from './features/characters/CharacterLibraryScreen';
import { PromptStudioProvider } from './features/prompt_studio/PromptStudioContext';
import { PromptStudioScreen } from './features/prompt_studio/PromptStudioScreen';
import { GenerationProgressScreen } from './features/generation/GenerationProgressScreen';
import { CreateProjectScreen } from './features/create_project/CreateProjectScreen';
import { VideosScreen } from './features/videos/VideosScreen';
import { VideoEditorScreen } from './features/editor/VideoEditorScreen';
import { VideoResultScreen } from './features/result/VideoResultScreen';
import { WalletProvider } from './features/wallet/WalletContext';
import { WalletScreen } from './features/wallet/WalletScreen';
import { AppShell } from './shared/AppShell';

function AppRoutes() {
  const { authEnabled, user, loading } = useAuth();

  if (authEnabled && loading) {
    return (
      <div className="auth-page">
        <span className="spinner" aria-label="กำลังตรวจสอบการเข้าสู่ระบบ" />
      </div>
    );
  }

  if (authEnabled && !user) {
    return <LoginScreen />;
  }

  return (
    <WalletProvider key={user?.uid ?? 'dev'}>
      <PromptStudioProvider>
        <Routes>
          <Route path="/editor" element={<VideoEditorScreen />} />
          <Route element={<AppShell />}>
            <Route path="/create" element={<CreateProjectScreen />} />
            <Route path="/projects/:projectId/prompt" element={<PromptStudioScreen />} />
            <Route path="/projects/:projectId/generate" element={<GenerationProgressScreen />} />
            <Route path="/projects/:projectId/runs/:runId" element={<GenerationProgressScreen />} />
            <Route path="/projects/:projectId/result" element={<VideoResultScreen />} />
            <Route path="/videos" element={<VideosScreen />} />
            <Route path="/projects" element={<Navigate to="/videos" replace />} />
            <Route path="/wallet" element={<WalletScreen />} />
            <Route path="/characters" element={<CharacterLibraryScreen />} />
          </Route>
          <Route path="*" element={<Navigate to="/create" replace />} />
        </Routes>
      </PromptStudioProvider>
    </WalletProvider>
  );
}

export function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <AppRoutes />
      </AuthProvider>
    </BrowserRouter>
  );
}
