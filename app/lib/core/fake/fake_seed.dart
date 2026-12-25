import '../api/generated/app_api.dart';
import 'fake_backend.dart';
import 'fake_products.dart';
import 'fake_samples.dart';

/// The sample data the fake backend starts with. Times are relative to [now].
class FakeSeed {
  FakeSeed(this.now);

  final DateTime now;

  static const bearId = '0193f9a0-1c2d-7e8f-8a9b-000000000101';
  static const rocketId = '0193f9a0-1c2d-7e8f-8a9b-000000000102';
  static const rabbitId = '0193f9a0-1c2d-7e8f-8a9b-000000000103';
  static const whaleId = '0193f9a0-1c2d-7e8f-8a9b-000000000104';

  static const momVoiceId = '0193f9a0-0c00-7000-8000-000000000411';
  static const dadVoiceId = '0193f9a0-0c00-7000-8000-000000000412';

  static const childMemberId = '0193f9a0-0d00-7000-8000-000000000701';
  static const adultMemberId = '0193f9a0-0d00-7000-8000-000000000702';
  static const staleMemberId = '0193f9a0-0d00-7000-8000-000000000703';

  static const storyBearId = '0193f9a0-0a00-7000-8000-000000000201';
  static const explorerId = '0193f9a0-0a00-7000-8000-000000000301';

  /// Codes of toys waiting to be bound.
  static const rabbitCode = '246810';
  static const whaleCode = '135790';

  DateTime ago({int days = 0, int hours = 0, int minutes = 0}) =>
      now.subtract(Duration(days: days, hours: hours, minutes: minutes));

  // ---- voices ----

  static String _voiceId(int number) =>
      '0193f9a0-0c00-7000-8000-00000000040$number';

  late final voices = [
    _voice(1, '暖暖', VoiceGender.female, 'zh-CN', ['温柔', '讲故事']),
    _voice(2, '大树叔叔', VoiceGender.male, 'zh-CN', ['沉稳', '科普']),
    _voice(3, '豆丁', VoiceGender.child, 'zh-CN', ['活泼', '童声']),
    _voice(4, '小星', VoiceGender.neutral, 'zh-CN', ['清亮']),
    _voice(5, 'Lily', VoiceGender.female, 'en-US', ['Warm', 'Clear']),
    _voice(6, 'Oliver', VoiceGender.male, 'en-US', ['Playful']),
  ];

  Voice _voice(
    int number,
    String name,
    VoiceGender gender,
    String language,
    List<String> tags,
  ) => Voice(
    id: _voiceId(number),
    name: name,
    gender: gender,
    language: language,
    // One voice has no sample and one a sample that cannot be played, to show
    // both cases; the others play a short generated tone.
    sampleUrl: switch (number) {
      4 => null,
      6 => fakeBrokenSample,
      _ => fakeSample(220 + number * 60),
    },
    tags: tags,
    kind: VoiceKind.preset,
    status: VoiceStatus.ready,
  );

  List<FakeClonedVoice> get _clonedVoices => [
    FakeClonedVoice(
      Voice(
        id: momVoiceId,
        name: '妈妈的声音',
        gender: VoiceGender.neutral,
        language: 'zh-CN',
        sampleUrl: fakeSample(330),
        tags: const [],
        kind: VoiceKind.cloned,
        status: VoiceStatus.ready,
        consentedAt: ago(days: 6),
      ),
    ),
    FakeClonedVoice(
      Voice(
        id: dadVoiceId,
        name: '爸爸的声音',
        gender: VoiceGender.neutral,
        language: 'zh-CN',
        tags: const [],
        kind: VoiceKind.cloned,
        status: VoiceStatus.failed,
        failureCode: VoiceFailureCode.audioUnusable,
        consentedAt: ago(days: 9),
      ),
    ),
  ];

  // ---- family members ----

  Member _member(
    String id,
    String name,
    MemberRole role,
    VoiceprintState state,
    int days,
  ) => Member(
    id: id,
    name: name,
    role: role,
    voiceprint: Voiceprint(
      state: state,
      consentedAt: state == VoiceprintState.none ? null : ago(days: days),
    ),
    createdAt: ago(days: days + 1),
    updatedAt: ago(days: days),
  );

  List<Member> get _members => [
    _member(childMemberId, '小满', MemberRole.child, VoiceprintState.enrolled, 5),
    _member(adultMemberId, '妈妈', MemberRole.adult, VoiceprintState.none, 4),
    _member(
      staleMemberId,
      '奶奶',
      MemberRole.adult,
      VoiceprintState.needsEnrolment,
      2,
    ),
  ];

  // ---- agents ----

  late final templates = [
    _template(201, '故事熊', '每晚讲一个温柔的睡前故事', '你好呀，今晚想听什么故事？', 1),
    _template(202, '十万个为什么', '用孩子听得懂的话解释世界', '有什么想不明白的，尽管问我！', 2),
    _template(
      203,
      '英语小伙伴',
      '在聊天里自然地学英语',
      'Hi there! What did you do today?',
      5,
    ),
    _template(204, '情绪小管家', '陪孩子说出开心和难过', '今天心情怎么样？我在听。', 1),
  ];

  Agent _template(
    int number,
    String name,
    String description,
    String greeting,
    int voice,
  ) => Agent(
    id: '0193f9a0-0a00-7000-8000-000000000$number',
    name: name,
    description: description,
    greeting: greeting,
    language: voice == 5 ? 'en-US' : 'zh-CN',
    voiceId: _voiceId(voice),
    memoryEnabled: true,
    isTemplate: true,
    createdAt: ago(days: 90),
    updatedAt: ago(days: 30),
  );

  late final _explorer = Agent(
    id: explorerId,
    name: '小小探险家',
    description: '带着孩子认识大自然',
    personaPrompt: '你是一位温和的自然向导，用简短的句子回答孩子的问题，多用比喻，常常反问孩子看到了什么。',
    greeting: '嗨，今天想去哪里探险？',
    language: 'zh-CN',
    voiceId: _voiceId(3),
    memoryEnabled: true,
    isTemplate: false,
    createdAt: ago(days: 24),
    updatedAt: ago(days: 3),
  );

  static AgentSummary summaryOf(Agent agent) =>
      AgentSummary(id: agent.id, name: agent.name, avatarUrl: agent.avatarUrl);

  // ---- devices ----

  static const _toyDisplay = ProductDisplay(
    module: 'ai_toy',
    icon: 'toy',
    accentColor: null,
    words: ProductWords(thing: '玩具', bind: '绑定玩具', unbind: '解绑玩具'),
    card: [],
    sections: [],
  );

  static const _properties = [
    ThingProperty(
      id: 'volume',
      name: '音量',
      type: ThingPropertyType.integer,
      access: ThingPropertyAccess.rw,
      min: 0,
      max: 100,
      step: 5,
      unit: '%',
    ),
    ThingProperty(
      id: 'brightness',
      name: '屏幕亮度',
      type: ThingPropertyType.integer,
      access: ThingPropertyAccess.rw,
      min: 0,
      max: 100,
      step: 5,
      unit: '%',
    ),
    ThingProperty(
      id: 'theme',
      name: '屏幕主题',
      type: ThingPropertyType.choice,
      access: ThingPropertyAccess.rw,
      options: [
        ThingPropertyOption(value: 'light', name: '浅色'),
        ThingPropertyOption(value: 'dark', name: '深色'),
      ],
    ),
    ThingProperty(
      id: 'night_light',
      name: '小夜灯',
      type: ThingPropertyType.boolean,
      access: ThingPropertyAccess.rw,
    ),
    ThingProperty(
      id: 'battery',
      name: '电量',
      type: ThingPropertyType.integer,
      access: ThingPropertyAccess.r,
      min: 0,
      max: 100,
      unit: '%',
    ),
  ];

  static const _services = [
    ThingService(
      id: 'self.audio_speaker.set_volume',
      name: '设置音量',
      named: true,
      widget: 'form',
      confirm: false,
      inputSchema: {
        'type': 'object',
        'properties': {
          'volume': {'type': 'integer', 'minimum': 0, 'maximum': 100},
        },
        'required': ['volume'],
      },
    ),
    ThingService(
      id: 'self.get_device_status',
      name: '查看设备状态',
      named: true,
      widget: 'button',
      confirm: false,
      description: '读取音量、屏幕、电量和网络的当前情况',
      inputSchema: {'type': 'object', 'properties': <String, Object?>{}},
    ),
    ThingService(
      id: 'self.screen.set_theme',
      name: '切换屏幕主题',
      named: true,
      widget: 'form',
      confirm: false,
      inputSchema: {
        'type': 'object',
        'properties': {
          'theme': {
            'type': 'string',
            'enum': ['light', 'dark'],
          },
        },
        'required': ['theme'],
      },
    ),
  ];

  FakeDevice toy({
    required String id,
    required String name,
    required String product,
    required int number,
    required bool online,
    required Agent agent,
    required DateTime createdAt,
    DateTime? lastSeenAt,
    DeviceStatus status = DeviceStatus.active,
    int battery = 76,
    FirmwareRelease? update,
  }) => FakeDevice(
    detail: DeviceDetail(
      id: id,
      name: name,
      status: status,
      online: online,
      lastSeenAt: lastSeenAt ?? now,
      bindingRole: BindingRole.owner,
      product: ProductSummary(
        id: '0193f9a0-0b00-7000-8000-00000000001$number',
        name: product,
        category: 'ai_toy',
        capabilities: const ['voice', 'ota', 'mcp'],
      ),
      agent: summaryOf(agent),
      voiceLock: VoiceLock.off,
      deviceKey: '02:00:00:00:01:0$number',
      serialNumber: 'TB-2026-00010$number',
      firmwareVersion: '2.6.1',
      boardType: 'bread-compact-wifi',
      activatedAt: status == DeviceStatus.active ? createdAt : null,
      createdAt: createdAt,
      childCount: 0,
      display: _toyDisplay,
      values: const [],
      activeAlarms: 0,
      properties: _properties,
    ),
    shadow: DeviceShadow(
      reported: {
        'volume': 50,
        'brightness': 80,
        'theme': 'light',
        'night_light': false,
        'battery': battery,
      },
      desired: const {},
      version: 12,
      updatedAt: lastSeenAt ?? now,
    ),
    services: _services,
    firmware: DeviceFirmware(currentVersion: '2.6.1', available: update),
  );

  late final waitingDevices = {
    ..._products.waiting(),
    rabbitCode: toy(
      id: rabbitId,
      name: '星星兔',
      product: '星星兔',
      number: 3,
      online: true,
      agent: templates[1],
      createdAt: ago(minutes: 2),
      status: DeviceStatus.inactive,
    ),
    whaleCode: toy(
      id: whaleId,
      name: '泡泡鲸',
      product: '泡泡鲸',
      number: 4,
      online: true,
      agent: templates[3],
      createdAt: ago(minutes: 4),
      status: DeviceStatus.inactive,
    ),
  };

  // ---- accounts and conversations ----

  late final accounts = [_demo(), _products.plant(), _products.mixed()];

  late final _products = FakeProducts(this);

  FakeAccount _demo() {
    final account = FakeAccount(
      user: User(
        id: '0193f9a0-0001-7000-8000-000000000001',
        phone: FakeBackend.demoPhone,
        email: FakeBackend.demoEmail,
        nickname: '小满妈妈',
        createdAt: ago(days: 53),
      ),
      password: FakeBackend.demoPassword,
      agents: [_explorer],
      clonedVoices: _clonedVoices,
      members: _members,
      devices: [
        toy(
          id: bearId,
          name: '小满的熊',
          product: '会说话的小熊',
          number: 1,
          online: true,
          agent: templates[0],
          createdAt: ago(days: 53),
          update: const FirmwareRelease(
            version: '2.7.0',
            size: 2621440,
            releaseNotes: '唤醒更灵敏，修复若干问题。',
            force: false,
          ),
        ),
        toy(
          id: rocketId,
          name: '书房的火箭',
          product: '小火箭',
          number: 2,
          online: false,
          agent: _explorer,
          createdAt: ago(days: 12),
          lastSeenAt: ago(hours: 5),
          battery: 18,
        ),
      ],
    );
    _chat(
      account,
      1,
      bearId,
      templates[0],
      ago(hours: 16),
      '聊了恐龙为什么会灭绝，还讲了一个睡前故事。',
      [
        ('user', '恐龙为什么没有了？', null),
        ('assistant', '有一种说法是，一颗很大的小行星撞上了地球，天空暗了好久好久。', 'thinking'),
        ('user', '那它们疼不疼呀？', null),
        ('assistant', '我猜它们会害怕，但是有些小恐龙的后代活了下来，就是今天的小鸟哦。', 'loving'),
        ('user', '给我讲个小鸟的故事吧', null),
        ('tool', '把音量调到了 30%', null),
        ('assistant', '好呀，我小声一点讲。从前，有一只不敢飞的小麻雀……', 'happy'),
      ],
    );
    _chat(
      account,
      2,
      bearId,
      templates[0],
      ago(days: 1, hours: 20),
      '说了幼儿园里和好朋友闹别扭的事。',
      [
        ('user', '今天乐乐不跟我玩', null),
        ('assistant', '听起来你有点难过。你愿意告诉我发生了什么吗？', 'sad'),
        ('user', '她说我拿了她的积木', null),
        ('assistant', '明天你可以问问她：“我们一起搭好不好？”', 'loving'),
      ],
    );
    _chat(account, 3, rocketId, _explorer, ago(hours: 5, minutes: 10), null, [
      ('user', '蚂蚁为什么排队走', null),
      ('assistant', '因为它们会留下气味当路标！你在哪里看到蚂蚁啦？', 'happy'),
    ]);
    // Enough older conversations to need a second page.
    for (var day = 3; day <= 26; day++) {
      _chat(
        account,
        day + 1,
        bearId,
        templates[0],
        ago(days: day),
        '听了一个睡前故事。',
        [
          ('user', '讲个故事吧', null),
          ('assistant', '好，今天的故事发生在一座会唱歌的森林里……', 'happy'),
        ],
      );
    }
    return account;
  }

  void _chat(
    FakeAccount account,
    int number,
    String deviceId,
    Agent agent,
    DateTime startedAt,
    String? summary,
    List<(String role, String text, String? emotion)> lines,
  ) {
    String id(int block, int value) =>
        '0193f9a0-$block-7000-8000-${value.toString().padLeft(12, '0')}';
    final sessionId = id(2000, number);
    account.sessions.add(
      ChatSession(
        id: sessionId,
        deviceId: deviceId,
        agent: summaryOf(agent),
        startedAt: startedAt,
        endedAt: startedAt.add(const Duration(minutes: 7)),
        turnCount: lines.where((line) => line.$1 == 'user').length,
        summary: summary,
      ),
    );
    account.messages[sessionId] = [
      for (final (index, (role, text, emotion)) in lines.indexed)
        ChatMessage(
          id: id(3000, number * 100 + index),
          sessionId: sessionId,
          role: ChatRole.fromJson(role),
          text: text,
          emotion: emotion,
          toolName: role == 'tool' ? 'self.audio_speaker.set_volume' : null,
          createdAt: startedAt.add(Duration(seconds: 20 * index)),
        ),
    ];
    // The first conversation's first words were recognised.
    if (number == 1) {
      account.messages[sessionId]![0] = account.messages[sessionId]![0]
          .copyWith(speakerMemberId: childMemberId, speakerName: '小满');
    }
  }
}
