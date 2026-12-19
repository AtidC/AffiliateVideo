import 'package:flutter/material.dart';

import '../../../shared/widgets/state_views.dart';

class CharacterLibraryScreen extends StatelessWidget {
  const CharacterLibraryScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('ตัวละครของฉัน')),
      body: const SafeArea(
        child: EmptyState(
          message:
              'ยังไม่มี Character ที่บันทึกไว้\nอัปโหลดรูปใบหน้าเพื่อสร้างตัวละคร',
        ),
      ),
    );
  }
}
