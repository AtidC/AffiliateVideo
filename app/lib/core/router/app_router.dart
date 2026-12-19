import 'package:go_router/go_router.dart';

import '../../features/characters/presentation/character_library_screen.dart';
import '../../features/creative_preview/presentation/creative_preview_screen.dart';
import '../../features/generation/presentation/generation_progress_screen.dart';
import '../../features/product_input/presentation/product_input_screen.dart';
import '../../features/projects/presentation/projects_screen.dart';
import '../../features/result/presentation/video_result_screen.dart';
import '../../features/wallet/presentation/wallet_screen.dart';
import '../../shared/widgets/app_shell.dart';

final appRouter = GoRouter(
  initialLocation: '/create',
  routes: [
    ShellRoute(
      builder: (context, state, child) => AppShell(child: child),
      routes: [
        GoRoute(
          path: '/create',
          builder: (context, state) => const ProductInputScreen(),
        ),
        GoRoute(
          path: '/projects',
          builder: (context, state) => const ProjectsScreen(),
        ),
        GoRoute(
          path: '/wallet',
          builder: (context, state) => const WalletScreen(),
        ),
        GoRoute(
          path: '/characters',
          builder: (context, state) => const CharacterLibraryScreen(),
        ),
      ],
    ),
    GoRoute(
      path: '/creative',
      builder: (context, state) => const CreativePreviewScreen(),
    ),
    GoRoute(
      path: '/progress',
      builder: (context, state) => const GenerationProgressScreen(),
    ),
    GoRoute(
      path: '/result',
      builder: (context, state) => const VideoResultScreen(),
    ),
  ],
);
