import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { CharacterLibraryScreen } from './features/characters/CharacterLibraryScreen';
import { PromptStudioProvider } from './features/prompt_studio/PromptStudioContext';
import { PromptStudioScreen } from './features/prompt_studio/PromptStudioScreen';
import { GenerationProgressScreen } from './features/generation/GenerationProgressScreen';
import { CreateProjectScreen } from './features/create_project/CreateProjectScreen';
import { ProjectsScreen } from './features/projects/ProjectsScreen';
import { VideoResultScreen } from './features/result/VideoResultScreen';
import { WalletProvider } from './features/wallet/WalletContext';
import { WalletScreen } from './features/wallet/WalletScreen';
import { AppShell } from './shared/AppShell';

export function App() {
  return (
    <BrowserRouter>
      <WalletProvider>
        <PromptStudioProvider>
          <Routes>
            <Route element={<AppShell />}>
              <Route path="/create" element={<CreateProjectScreen />} />
              <Route path="/projects/:projectId/prompt" element={<PromptStudioScreen />} />
              <Route path="/projects/:projectId/runs/:runId" element={<GenerationProgressScreen />} />
              <Route path="/projects/:projectId/result" element={<VideoResultScreen />} />
              <Route path="/projects" element={<ProjectsScreen />} />
              <Route path="/wallet" element={<WalletScreen />} />
              <Route path="/characters" element={<CharacterLibraryScreen />} />
            </Route>
            <Route path="*" element={<Navigate to="/create" replace />} />
          </Routes>
        </PromptStudioProvider>
      </WalletProvider>
    </BrowserRouter>
  );
}
