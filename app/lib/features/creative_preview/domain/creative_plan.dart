class StoryboardScene {
  const StoryboardScene({
    required this.id,
    required this.purpose,
    required this.durationSeconds,
    required this.visualAction,
    required this.camera,
    required this.voiceover,
    required this.onScreenText,
    this.r2vPrompt = '',
  });

  factory StoryboardScene.fromJson(Map<String, dynamic> json) {
    return StoryboardScene(
      id: json['sceneId'] as String? ?? '',
      purpose: json['purpose'] as String? ?? '',
      durationSeconds: (json['durationSeconds'] as num?)?.toInt() ?? 0,
      visualAction: json['visualAction'] as String? ?? '',
      camera: json['camera'] as String? ?? '',
      voiceover: json['voiceover'] as String? ?? '',
      onScreenText: json['onScreenText'] as String? ?? '',
      r2vPrompt: json['r2vPrompt'] as String? ?? '',
    );
  }

  final String id;
  final String purpose;
  final int durationSeconds;
  final String visualAction;
  final String camera;
  final String voiceover;
  final String onScreenText;
  final String r2vPrompt;
}

class CreativePlan {
  const CreativePlan({
    required this.productTitle,
    required this.concept,
    required this.audience,
    required this.character,
    required this.visualDirection,
    required this.hook,
    required this.script,
    required this.audio,
    required this.cta,
    required this.rationale,
    required this.scenes,
    required this.estimatedCostSatang,
    this.projectId = '',
    this.revision = 1,
    this.status = 'draft',
    this.facts = const [],
    this.unknowns = const [],
  });

  factory CreativePlan.fromJson(
    Map<String, dynamic> json, {
    int estimatedCostSatang = 0,
  }) {
    final product = json['product'] as Map<String, dynamic>? ?? const {};
    final scenes = (json['scenes'] as List<dynamic>? ?? const [])
        .whereType<Map<String, dynamic>>()
        .map(StoryboardScene.fromJson)
        .toList();
    return CreativePlan(
      projectId: json['projectId'] as String? ?? '',
      revision: (json['revision'] as num?)?.toInt() ?? 1,
      status: json['status'] as String? ?? 'draft',
      productTitle: json['productTitle'] as String? ?? '',
      concept: json['concept'] as String? ?? '',
      audience: json['audience'] as String? ?? '',
      character: json['character'] as String? ?? '',
      visualDirection: json['visualDirection'] as String? ?? '',
      hook: json['hook'] as String? ?? '',
      script: json['script'] as String? ?? '',
      audio: json['audio'] as String? ?? '',
      cta: json['cta'] as String? ?? '',
      rationale: json['rationale'] as String? ?? '',
      scenes: scenes,
      estimatedCostSatang: estimatedCostSatang,
      facts: (product['facts'] as List<dynamic>? ?? const [])
          .whereType<String>()
          .toList(),
      unknowns: (product['unknowns'] as List<dynamic>? ?? const [])
          .whereType<String>()
          .toList(),
    );
  }

  final String projectId;
  final int revision;
  final String status;
  final String productTitle;
  final String concept;
  final String audience;
  final String character;
  final String visualDirection;
  final String hook;
  final String script;
  final String audio;
  final String cta;
  final String rationale;
  final List<StoryboardScene> scenes;
  final int estimatedCostSatang;
  final List<String> facts;
  final List<String> unknowns;

  int get totalSeconds => scenes.fold(0, (sum, s) => sum + s.durationSeconds);
}

/// Mock plan used until the backend creative-preview endpoint is wired.
const mockCreativePlan = CreativePlan(
  productTitle: 'เซรั่ม Vitamin C — Morning Routine',
  concept:
      '“เช้าที่อยากดูแลตัวเองให้ดีขึ้น” เล่าเป็น Morning Routine แบบเป็นธรรมชาติ ให้สินค้าเป็นส่วนหนึ่งของกิจวัตร ไม่เปิดคลิปด้วยการขายตรง',
  audience:
      'วัยทำงานอายุ 22–35 ปี สนใจดูแลผิวและชอบคอนเทนต์ไลฟ์สไตล์ที่ดูจริงใจ',
  character: 'หญิงวัยทำงาน ลุคธรรมชาติ เป็นกันเอง เสื้อผ้าโทนครีม',
  visualDirection:
      'ห้องนอนแสงเช้า โทนอุ่นครีม-เขียว กล้อง handheld เบา ๆ ภาพ lifestyle กึ่ง cinematic',
  hook: '“ช่วงนี้เราเริ่มกลับมาใส่ใจตัวเองตั้งแต่ตอนเช้า...”',
  script: 'ช่วงนี้เราเริ่มกลับมาใส่ใจตัวเองตั้งแต่ตอนเช้า...',
  audio:
      'เสียงบรรยากาศยามเช้า ดนตรี acoustic เบา ๆ และเสียงเปิดฝาขวด / วางผลิตภัณฑ์',
  cta: 'ลองดูรายละเอียดเพิ่มเติมได้เลย',
  rationale:
      'รูปแบบ Routine ทำให้ผู้ชมเข้าใจบริบทการใช้สินค้าได้เร็ว และเปิดพื้นที่ให้เล่าเรื่องอย่างเป็นธรรมชาติ โดยไม่ต้องพึ่งคำกล่าวอ้างที่ยังไม่ยืนยัน',
  scenes: [
    StoryboardScene(
      id: 'scene-01',
      purpose: 'HOOK',
      durationSeconds: 5,
      visualAction:
          'ตัวละครเปิดม่าน แสงเช้าส่องเข้ามา ก่อนหยิบผลิตภัณฑ์ขึ้นมาดู',
      camera: 'Medium close-up, slow push-in',
      voiceover: 'เช้าที่ดี เริ่มจากการดูแลตัวเอง',
      onScreenText: 'ปัญหาที่เจอทุกวัน',
    ),
    StoryboardScene(
      id: 'scene-02',
      purpose: 'PRODUCT',
      durationSeconds: 5,
      visualAction:
          'Close-up ผลิตภัณฑ์บนโต๊ะ ตัวละครหยดเซรั่มลงบนปลายนิ้ว (อ้างอิงภาพสินค้า)',
      camera: 'Product close-up, gentle pan',
      voiceover: 'เพิ่มช่วงเวลาดี ๆ ให้กับ Routine ของเรา',
      onScreenText: 'ช่วงเวลาที่ดูแลตัวเอง',
    ),
    StoryboardScene(
      id: 'scene-03',
      purpose: 'CTA',
      durationSeconds: 5,
      visualAction:
          'ตัวละครยิ้มให้กล้อง วางผลิตภัณฑ์ในเฟรม พร้อมข้อความชวนดูรายละเอียด',
      camera: 'Medium shot, static',
      voiceover: 'ลองดูรายละเอียดเพิ่มเติมได้เลย',
      onScreenText: 'ชวนเริ่ม Routine ของตัวเอง',
    ),
  ],
  estimatedCostSatang: 11000,
);
