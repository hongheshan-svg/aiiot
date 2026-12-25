const zh = {
  name: '工业采集', device: '设备', devices: '站点与设备', tagline: '网关和它身后的仪表：站点、告警和点表',
  category: { industrial_gateway: '网关', field_meter: '仪表' },
  menu: { screens: '组态画面', dashboard: '看板', devices: '站点与设备', alarms: '告警与规则', products: '产品与点表', firmware: '固件与升级' },
  placeholder: { firmware: '这里将管理网关固件库和分批升级任务。' },
  figures: { gateways: '网关在线', instruments: '仪表应答', alarms: '未结束告警' },
  list: {
    name: '站点 / 网关 / 仪表', link: '链路', signal: '信号', answering: '仪表应答', alarms: '告警', readings: '关键读数',
    anySite: '全部站点', anyAlarm: '全部告警状态', silentOnly: '只看不应答和离线',
    alarm: { any: '有告警', critical: '有严重告警', none: '无告警' },
    gateways: '{n} 个网关', expand: '展开全部', collapse: '收起到网关', address: '地址 {n}',
  },
  site: {
    state: { ok: '正常', warning: '需关注', critical: '故障' },
    reason: { gateway_offline: '{name}：网关离线', instrument_silent: '{name}：总线上不应答', alarm: '{name}：有告警' },
    allGood: '全部设备正常',
  },
  signal: { excellent: '很好（高于 −80）', good: '良好（−90 至 −80）', fair: '一般（−100 至 −90）', poor: '弱（低于 −100）' },
  dashboard: {
    gateways: '网关在线', instruments: '仪表应答', samples: '采样 / 分钟', alarms: '未结束告警', critical: '严重 {n}', warning: '警告 {n}',
    sites: '站点状态', sitesNote: '每格一个站点；悬停或点开看原因', latest: '最新告警', noAlarms: '目前没有告警。', allAlarms: '全部告警',
    rate: '每分钟采样数（近 30 分钟）', signal: '网关信号强度分布（RSRP，dBm）', cellular: '本月蜂窝流量', used: '已用 {used}，套餐 {quota}',
    daily: '每天用量（MB）', sampleUnit: '样本', gatewayUnit: '网关数', timeUnit: '时间', dateUnit: '日期',
  },
  gateway: {
    topology: '总线拓扑', bus: 'RS-485 总线 · {baud}', signal: '信号强度', traffic: '本月流量', temperature: '主板温度',
    link: '上行链路', none: '这台网关下面还没有仪表。', answering: '{n} / {total} 台应答', silent: '不应答', offline: '网关离线', ok: '正常', alarm: '告警',
  },
  instrument: {
    switch: '开关状态', closed: '已合闸', open: '已分闸', trip: '分闸', close: '合闸', alarm: '告警状态', noAlarm: '无告警',
    confirmSwitch: '确定对“{device}”执行“{action}”？这会改变现场设备的实际状态。', behind: '经 {gateway}，地址 {address}', noReadings: '还没有读数。',
  },
  alarms: {
    subtitle: '这条产品线未结束的告警', level: '级别', title: '告警', device: '设备', since: '开始时间', ack: '确认', acked: '已确认',
    none: '目前没有告警。', all: '全部级别', rulesTitle: '告警规则', rulesNote: '阈值、持续时间和通知方式的配置还没有做，随工业切片一起做。',
  },
}
const en: typeof zh = {
  name: 'Industrial data', device: 'Device', devices: 'Sites and devices', tagline: 'Gateways and the instruments behind them: sites, alarms and point tables',
  category: { industrial_gateway: 'Gateway', field_meter: 'Instrument' },
  menu: { screens: 'Screens', dashboard: 'Dashboard', devices: 'Sites and devices', alarms: 'Alarms and rules', products: 'Products and point tables', firmware: 'Firmware' },
  placeholder: { firmware: 'The gateway firmware library and staged rollouts will be managed here.' },
  figures: { gateways: 'Gateways online', instruments: 'Instruments answering', alarms: 'Active alarms' },
  list: {
    name: 'Site / gateway / instrument', link: 'Link', signal: 'Signal', answering: 'Answering', alarms: 'Alarms', readings: 'Key readings',
    anySite: 'All sites', anyAlarm: 'Any alarm state', silentOnly: 'Only silent or offline',
    alarm: { any: 'With alarms', critical: 'With critical alarms', none: 'Without alarms' },
    gateways: 'Gateways: {n}', expand: 'Expand all', collapse: 'Collapse to gateways', address: 'Address {n}',
  },
  site: {
    state: { ok: 'Normal', warning: 'Attention', critical: 'Fault' },
    reason: { gateway_offline: '{name}: gateway offline', instrument_silent: '{name}: no answer on the bus', alarm: '{name}: has an alarm' },
    allGood: 'All devices normal',
  },
  signal: { excellent: 'Excellent (above −80)', good: 'Good (−90 to −80)', fair: 'Fair (−100 to −90)', poor: 'Weak (below −100)' },
  dashboard: {
    gateways: 'Gateways online', instruments: 'Instruments answering', samples: 'Samples per minute', alarms: 'Active alarms', critical: 'Critical {n}', warning: 'Warning {n}',
    sites: 'Site status', sitesNote: 'One tile per site; hover or open for the reason', latest: 'Latest alarms', noAlarms: 'No alarms right now.', allAlarms: 'All alarms',
    rate: 'Samples per minute, last 30 minutes', signal: 'Gateway signal strength (RSRP, dBm)', cellular: 'Cellular data this month', used: '{used} used of {quota}',
    daily: 'Per day (MB)', sampleUnit: 'Samples', gatewayUnit: 'Gateways', timeUnit: 'Time', dateUnit: 'Date',
  },
  gateway: {
    topology: 'Bus topology', bus: 'RS-485 bus · {baud}', signal: 'Signal', traffic: 'Data this month', temperature: 'Board temperature',
    link: 'Uplink', none: 'No instruments behind this gateway yet.', answering: '{n} of {total} answering', silent: 'No answer', offline: 'Gateway offline', ok: 'Normal', alarm: 'Alarm',
  },
  instrument: {
    switch: 'Switch', closed: 'Closed', open: 'Open', trip: 'Open the switch', close: 'Close the switch', alarm: 'Alarm state', noAlarm: 'No alarm',
    confirmSwitch: '{action} on “{device}”? This changes the real state of equipment on site.', behind: 'Through {gateway}, address {address}', noReadings: 'No readings yet.',
  },
  alarms: {
    subtitle: 'Active alarms of this product line', level: 'Severity', title: 'Alarm', device: 'Device', since: 'Since', ack: 'Acknowledge', acked: 'Acknowledged',
    none: 'No alarms right now.', all: 'All severities', rulesTitle: 'Alarm rules', rulesNote: 'Thresholds, durations and notifications are not built yet; they come with the industrial slice.',
  },
}
export default { 'zh-CN': zh, en }
