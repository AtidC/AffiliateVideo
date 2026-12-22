import { BrowserRouter, Navigate, Outlet, Route, Routes } from 'react-router-dom';
import { CharacterLibraryScreen } from './features/characters/CharacterLibraryScreen';
import { CreativePreviewProvider } from './features/creative_preview/CreativePreviewContext';
import { CreativePreviewScreen } from './features/creative_preview/CreativePreviewScreen';
import { GenerationProgressScreen } from './features/generation/GenerationProgressScreen';
import { ExtensionGate } from './features/product_input/ExtensionGate';
import { ProductInputScreen } from './features/product_input/ProductInputScreen';
import { ProjectsScreen } from './features/projects/ProjectsScreen';
import { VideoResultScreen } from './features/result/VideoResultScreen';
import { WalletScreen } from './features/wallet/WalletScreen';
import { AppShell } from './shared/AppShell';

export function App() {
  return (
    <BrowserRouter>
      <CreativePreviewProvider>
        <ExtensionGate>
          <Routes>
            <Route element={<AppShell />}>
              <Route path="/create" element={<ProductInputScreen />} />
              <Route path="/projects" element={<ProjectsScreen />} />
              <Route path="/wallet" element={<WalletScreen />} />
              <Route path="/characters" element={<CharacterLibraryScreen />} />
            </Route>
            <Route element={<StandaloneLayout />}>
              <Route path="/creative" element={<CreativePreviewScreen />} />
              <Route path="/progress" element={<GenerationProgressScreen />} />
              <Route path="/result" element={<VideoResultScreen />} />
            </Route>
            <Route path="*" element={<Navigate to="/create" replace />} />
          </Routes>
        </ExtensionGate>
      </CreativePreviewProvider>
    </BrowserRouter>
  );
}

function StandaloneLayout() {
  return (
    <main className="app-main standalone">
      <Outlet />
    </main>
  );
}
