import 'package:flutter/material.dart';

import '../../../shared/widgets/state_views.dart';

class ProjectsScreen extends StatelessWidget {
  const ProjectsScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('โปรเจกต์ของฉัน')),
      body: const SafeArea(
        child: EmptyState(
          message: 'ยังไม่มีโปรเจกต์\nเริ่มจากวางลิงก์สินค้าในหน้า “สร้าง”',
        ),
      ),
    );
  }
}
