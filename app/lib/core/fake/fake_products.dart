import '../api/generated/app_api.dart';
import 'fake_backend.dart';
import 'fake_seed.dart';

/// Sample devices of the products other than the toy: a gateway with meters,
/// a box that no module of the app knows, and a camera that teaches words.
class FakeProducts {
  FakeProducts(this.seed);

  final FakeSeed seed;

  static const plantGatewayId = '0193f9a0-1c2d-7e8f-8a9b-000000000501';
  static const pumpMeterId = '0193f9a0-1c2d-7e8f-8a9b-000000000511';
  static const fanMeterId = '0193f9a0-1c2d-7e8f-8a9b-000000000512';
  static const lightMeterId = '0193f9a0-1c2d-7e8f-8a9b-000000000513';
  static const mixedToyId = '0193f9a0-1c2d-7e8f-8a9b-000000000601';
  static const pondGatewayId = '0193f9a0-1c2d-7e8f-8a9b-000000000602';
  static const pondMeterId = '0193f9a0-1c2d-7e8f-8a9b-000000000603';
  static const airBoxId = '0193f9a0-1c2d-7e8f-8a9b-000000000604';
  static const cameraId = '0193f9a0-1c2d-7e8f-8a9b-000000000605';

  /// Claim codes of devices waiting to be claimed, as typed without hyphens.
  static const gatewayCode = '7Q4KM2X9TDHR3WBN6E8F';
  static const boxCode = '8AX55CDEFGHJK0123456';
  static const cameraCode = '975310';

  DateTime get _now => seed.now;

  // ---- properties ----

  static ThingProperty number(
    String id,
    String name, {
    String? unit,
    num? min,
    num? max,
    String? widget,
    bool integer = false,
    bool writable = false,
    bool confirm = false,
  }) => ThingProperty(
    id: id,
    name: name,
    type: integer ? ThingPropertyType.integer : ThingPropertyType.decimal,
    access: writable ? ThingPropertyAccess.rw : ThingPropertyAccess.r,
    unit: unit,
    min: min,
    max: max,
    widget: widget,
    confirm: confirm,
  );

  static final _meterProperties = [
    number('voltage', '电压', unit: 'V'),
    number('current', '电流', unit: 'A'),
    number('power', '功率', unit: 'kW'),
    number('temperature', '温度', unit: '℃'),
    number(
      'setpoint',
      '设定频率',
      unit: 'Hz',
      min: 0,
      max: 60,
      writable: true,
      confirm: true,
    ),
    const ThingProperty(
      id: 'relay',
      name: '接触器',
      type: ThingPropertyType.boolean,
      access: ThingPropertyAccess.rw,
      confirm: true,
    ),
  ];

  static const _meterServices = [
    ThingService(
      id: 'reset_energy',
      name: '累计电量清零',
      named: true,
      widget: 'button',
      confirm: true,
      inputSchema: {'type': 'object', 'properties': <String, Object?>{}},
    ),
    ThingService(
      id: 'x_bus_dump',
      name: 'x_bus_dump',
      named: false,
      widget: 'button',
      confirm: true,
      inputSchema: {'type': 'object', 'properties': <String, Object?>{}},
    ),
  ];

  static const _meterSections = [
    DisplaySection(
      title: '读数',
      properties: ['voltage', 'current', 'power', 'temperature'],
      services: [],
      trend: true,
    ),
    DisplaySection(
      title: '控制',
      properties: ['setpoint', 'relay'],
      services: ['reset_energy'],
      trend: false,
    ),
  ];

  FakeDevice _make({
    required String id,
    required String name,
    required String product,
    required String category,
    required ProductDisplay display,
    required List<ThingProperty> properties,
    required Map<String, Object?> reported,
    List<ThingService> services = const [],
    List<String> capabilities = const ['telemetry'],
    bool online = true,
    String? parentId,
    String? address,
    DateTime? lastSeenAt,
    Map<String, String> quality = const {},
    List<FakeDevice> behind = const [],
    int days = 40,
  }) {
    final seen = lastSeenAt ?? _now.subtract(const Duration(seconds: 20));
    final created = seed.ago(days: days);
    return FakeDevice(
      detail: DeviceDetail(
        id: id,
        name: name,
        status: DeviceStatus.active,
        online: online,
        lastSeenAt: seen,
        bindingRole: BindingRole.owner,
        product: ProductSummary(
          id: '0193f9a0-0b00-7000-8000-${id.substring(id.length - 12)}',
          name: product,
          category: category,
          capabilities: capabilities,
        ),
        voiceLock: VoiceLock.off,
        deviceKey: 'SN-${id.substring(id.length - 4)}',
        activatedAt: created,
        createdAt: created,
        parentId: parentId,
        address: address,
        childCount: 0,
        display: display,
        values: const [],
        activeAlarms: 0,
        properties: properties,
      ),
      shadow: DeviceShadow(
        reported: reported,
        desired: const {},
        version: 3,
        updatedAt: seen,
      ),
      services: services,
      firmware: const DeviceFirmware(),
      behind: behind,
      quality: quality,
    );
  }

  ProductDisplay _display({
    required String module,
    required String icon,
    required String thing,
    required String bind,
    required String unbind,
    required List<ThingProperty> properties,
    required List<String> card,
    required List<DisplaySection> sections,
    String? accent,
  }) => ProductDisplay(
    module: module,
    icon: icon,
    accentColor: accent,
    words: ProductWords(thing: thing, bind: bind, unbind: unbind),
    card: [for (final id in card) properties.firstWhere((p) => p.id == id)],
    sections: sections,
  );

  FakeDevice gateway(
    String id,
    String name, {
    List<FakeDevice> behind = const [],
  }) {
    final properties = [
      number(
        'signal',
        '信号强度',
        unit: 'dBm',
        min: -110,
        max: -50,
        widget: 'gauge',
        integer: true,
      ),
      number('uptime', '运行时间', unit: 'h', integer: true),
    ];
    return _make(
      id: id,
      name: name,
      product: '工业网关',
      category: 'industrial_gateway',
      properties: properties,
      display: _display(
        module: 'industrial_gateway',
        icon: 'gateway',
        accent: '#0F766E',
        thing: '网关',
        bind: '添加网关',
        unbind: '移除网关',
        properties: properties,
        card: const ['signal'],
        sections: const [
          DisplaySection(
            title: '状态',
            properties: ['signal', 'uptime'],
            services: ['reboot'],
            trend: true,
          ),
        ],
      ),
      reported: const {'signal': -67, 'uptime': 1284},
      services: const [
        ThingService(
          id: 'reboot',
          name: '重启网关',
          named: true,
          widget: 'button',
          confirm: true,
          inputSchema: {'type': 'object', 'properties': <String, Object?>{}},
        ),
      ],
      behind: behind,
    );
  }

  FakeDevice meter(
    String id,
    String name, {
    required String gatewayId,
    required String address,
    bool online = true,
    num voltage = 229.8,
    num current = 12.4,
    num power = 4.6,
    num temperature = 41.5,
    Map<String, String> quality = const {},
  }) => _make(
    id: id,
    name: name,
    product: '三相电表',
    category: 'modbus_meter',
    properties: _meterProperties,
    display: _display(
      module: 'modbus_meter',
      icon: 'meter',
      accent: '#0F766E',
      thing: '仪表',
      bind: '添加仪表',
      unbind: '移除仪表',
      properties: _meterProperties,
      card: const ['voltage', 'current', 'power'],
      sections: _meterSections,
    ),
    reported: {
      'voltage': voltage,
      'current': current,
      'power': power,
      'temperature': temperature,
      'setpoint': 42.5,
      'relay': true,
    },
    services: _meterServices,
    parentId: gatewayId,
    address: address,
    online: online,
    lastSeenAt: online ? null : seed.ago(hours: 3),
    quality: quality,
  );

  FakeDevice airBox(String id, String name) {
    final properties = [
      number('co2', '二氧化碳', unit: 'ppm', integer: true),
      number(
        'humidity',
        '湿度',
        unit: '%',
        min: 0,
        max: 100,
        widget: 'gauge',
        integer: true,
      ),
      const ThingProperty(
        id: 'fan',
        name: '换气扇',
        type: ThingPropertyType.boolean,
        access: ThingPropertyAccess.rw,
        confirm: false,
      ),
      const ThingProperty(
        id: 'mode',
        name: '模式',
        type: ThingPropertyType.choice,
        access: ThingPropertyAccess.rw,
        confirm: false,
        options: [
          ThingPropertyOption(value: 'auto', name: '自动'),
          ThingPropertyOption(value: 'sleep', name: '睡眠'),
        ],
      ),
    ];
    return _make(
      id: id,
      name: name,
      product: '空气盒子',
      category: 'generic',
      properties: properties,
      display: _display(
        module: 'air_box',
        icon: 'device',
        accent: '#B45309',
        thing: '空气盒子',
        bind: '添加空气盒子',
        unbind: '移除空气盒子',
        properties: properties,
        card: const ['co2', 'humidity', 'fan'],
        sections: const [
          DisplaySection(
            title: '空气',
            properties: ['co2', 'humidity'],
            services: [],
            trend: true,
          ),
          DisplaySection(
            title: '控制',
            properties: ['fan', 'mode'],
            services: ['calibrate'],
            trend: false,
          ),
        ],
      ),
      reported: const {
        'co2': 742,
        'humidity': 46,
        'fan': false,
        'mode': 'auto',
      },
      services: const [
        ThingService(
          id: 'calibrate',
          name: '校准传感器',
          named: true,
          widget: 'form',
          confirm: true,
          inputSchema: {
            'type': 'object',
            'properties': {
              'offset': {'type': 'integer', 'title': '偏移量'},
            },
            'required': ['offset'],
          },
        ),
      ],
    );
  }

  FakeDevice camera(String id, String name) {
    final properties = [
      number('learned', '已认识', unit: '样', integer: true),
      number('battery', '电量', unit: '%', min: 0, max: 100, integer: true),
      number(
        'volume',
        '音量',
        unit: '%',
        min: 0,
        max: 100,
        integer: true,
        writable: true,
      ),
    ];
    return _make(
      id: id,
      name: name,
      product: '识物学习机',
      category: 'photo_learning',
      capabilities: const ['voice'],
      properties: properties,
      display: _display(
        module: 'photo_learning',
        icon: 'camera',
        accent: '#BE185D',
        thing: '学习机',
        bind: '添加学习机',
        unbind: '移除学习机',
        properties: properties,
        card: const ['learned', 'battery'],
        sections: const [
          DisplaySection(
            title: '设置',
            properties: ['volume', 'battery'],
            services: [],
            trend: false,
          ),
        ],
      ),
      reported: const {'learned': 6, 'battery': 63, 'volume': 40},
    );
  }

  // ---- alarms ----

  Alarm alarm(
    int number,
    FakeDevice device,
    String property,
    AlarmSeverity severity, {
    required num value,
    required num threshold,
    required int minutesAgo,
    int? clearedMinutesAgo,
    AlarmAcknowledgedBy? acknowledgedBy,
    String comparison = '>',
  }) {
    final spec = device.detail.properties.firstWhere((p) => p.id == property);
    final first = seed.ago(minutes: minutesAgo);
    final cleared = clearedMinutesAgo == null
        ? null
        : seed.ago(minutes: clearedMinutesAgo);
    return Alarm(
      id: '0193f9a0-0e00-7000-8000-${'$number'.padLeft(12, '0')}',
      deviceId: device.detail.id,
      deviceName: device.detail.name,
      property: property,
      propertyName: spec.name,
      unit: spec.unit,
      severity: severity,
      active: cleared == null,
      value: value,
      comparison: comparison,
      threshold: threshold,
      firstAt: first,
      lastAt: cleared ?? _now,
      clearedAt: cleared,
      acknowledgedAt: acknowledgedBy == null ? null : first,
      acknowledgedBy: acknowledgedBy,
    );
  }

  // ---- accounts ----

  FakeAccount _account(
    String number,
    String phone,
    String nickname,
    List<FakeDevice> devices,
  ) => FakeAccount(
    user: User(
      id: '0193f9a0-0001-7000-8000-00000000000$number',
      phone: phone,
      nickname: nickname,
      createdAt: seed.ago(days: 40),
    ),
    devices: devices,
  );

  FakeAccount plant() {
    final gate = gateway(plantGatewayId, '一号车间网关');
    final pump = meter(
      pumpMeterId,
      '1 号水泵电表',
      gatewayId: plantGatewayId,
      address: '1',
      voltage: 251.3,
      quality: const {'power': 'uncertain'},
    );
    final fan = meter(
      fanMeterId,
      '2 号风机电表',
      gatewayId: plantGatewayId,
      address: '2',
      online: false,
    );
    final light =
        meter(lightMeterId, '照明回路电表', gatewayId: plantGatewayId, address: '3')
          ..refusesControl = true
          ..refusalCode = 'link_not_encrypted';
    return _account('2', FakeBackend.plantPhone, '王工', [gate, pump, fan, light])
      ..alarms.addAll([
        alarm(
          1,
          pump,
          'voltage',
          AlarmSeverity.critical,
          value: 251.3,
          threshold: 245,
          minutesAgo: 18,
        ),
        alarm(
          2,
          fan,
          'current',
          AlarmSeverity.warning,
          value: 21.7,
          threshold: 20,
          minutesAgo: 200,
          acknowledgedBy: AlarmAcknowledgedBy.operator2,
        ),
        alarm(
          3,
          pump,
          'temperature',
          AlarmSeverity.warning,
          value: 78.2,
          threshold: 75,
          minutesAgo: 2900,
          clearedMinutesAgo: 2850,
          acknowledgedBy: AlarmAcknowledgedBy.user,
        ),
      ]);
  }

  FakeAccount mixed() {
    final bear = seed.toy(
      id: mixedToyId,
      name: '客厅小熊',
      product: '会说话的小熊',
      number: 5,
      online: true,
      agent: seed.templates.first,
      createdAt: seed.ago(days: 20),
    );
    final pond = gateway(pondGatewayId, '鱼塘网关');
    final aerator = meter(
      pondMeterId,
      '增氧机电表',
      gatewayId: pondGatewayId,
      address: '1',
    );
    return _account('3', FakeBackend.mixedPhone, '陈女士', [
        bear,
        pond,
        airBox(airBoxId, '办公室空气盒'),
        camera(cameraId, '小小相机'),
        aerator,
      ])
      ..alarms.add(
        alarm(
          4,
          aerator,
          'current',
          AlarmSeverity.warning,
          value: 2.1,
          threshold: 3,
          comparison: '<',
          minutesAgo: 45,
        ),
      );
  }

  /// What can be added with a code besides the toys.
  Map<String, FakeDevice> waiting() {
    const newGateway = '0193f9a0-1c2d-7e8f-8a9b-000000000701';
    return {
      gatewayCode: gateway(
        newGateway,
        '二号车间网关',
        behind: [
          meter(
            '0193f9a0-1c2d-7e8f-8a9b-000000000711',
            '空压机电表',
            gatewayId: newGateway,
            address: '1',
          ),
        ],
      ),
      boxCode: airBox('0193f9a0-1c2d-7e8f-8a9b-000000000702', '仓库空气盒'),
      cameraCode: camera('0193f9a0-1c2d-7e8f-8a9b-000000000703', '新的学习机'),
    };
  }
}
