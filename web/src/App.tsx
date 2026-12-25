import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { CharacterLibraryScreen } from './features/characters/CharacterLibraryScreen';
import { CreativePreviewProvider } from './features/creative_preview/CreativePreviewContext';
import { CreativePreviewScreen } from './features/creative_preview/CreativePreviewScreen';
import { GenerationProgressScreen } from './features/generation/GenerationProgressScreen';
import { ProductInputScreen } from './features/product_input/ProductInputScreen';
import { ProjectsScreen } from './features/projects/ProjectsScreen';
import { VideoResultScreen } from './features/result/VideoResultScreen';
import { WalletProvider } from './features/wallet/WalletContext';
import { WalletScreen } from './features/wallet/WalletScreen';
import { AppShell } from './shared/AppShell';

export function App() {
  return (
    <BrowserRouter>
      <WalletProvider>
        <CreativePreviewProvider>
          <Routes>
            <Route element={<AppShell />}>
              <Route path="/create" element={<ProductInputScreen />} />
              <Route path="/creative" element={<CreativePreviewScreen />} />
              <Route path="/projects/:projectId/preview" element={<CreativePreviewScreen />} />
              <Route path="/progress" element={<GenerationProgressScreen />} />
              <Route path="/projects/:projectId/runs/:runId" element={<GenerationProgressScreen />} />
              <Route path="/result" element={<VideoResultScreen />} />
              <Route path="/projects/:projectId/result" element={<VideoResultScreen />} />
              <Route path="/projects" element={<ProjectsScreen />} />
              <Route path="/wallet" element={<WalletScreen />} />
              <Route path="/characters" element={<CharacterLibraryScreen />} />
            </Route>
            <Route path="*" element={<Navigate to="/create" replace />} />
          </Routes>
        </CreativePreviewProvider>
      </WalletProvider>
    </BrowserRouter>
  );
}
