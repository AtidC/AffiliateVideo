import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

class AppShell extends StatelessWidget {
  const AppShell({super.key, required this.child});
  final Widget child;

  static const _destinations = [
    (label: 'สร้าง', icon: Icons.add_circle_outline, path: '/create'),
    (label: 'โปรเจกต์', icon: Icons.folder_outlined, path: '/projects'),
    (
      label: 'กระเป๋าเงิน',
      icon: Icons.account_balance_wallet_outlined,
      path: '/wallet',
    ),
    (label: 'ตัวละคร', icon: Icons.face_outlined, path: '/characters'),
  ];

  @override
  Widget build(BuildContext context) {
    final location = GoRouterState.of(context).uri.path;
    final index = _destinations.indexWhere((d) => d.path == location);
    return Scaffold(
      body: child,
      bottomNavigationBar: NavigationBar(
        selectedIndex: index < 0 ? 0 : index,
        onDestinationSelected: (i) => context.go(_destinations[i].path),
        destinations: [
          for (final d in _destinations)
            NavigationDestination(icon: Icon(d.icon), label: d.label),
        ],
      ),
    );
  }
}
