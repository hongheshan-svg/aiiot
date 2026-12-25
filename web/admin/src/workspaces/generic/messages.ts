const zh = {
  name: '通用设备', device: '设备', devices: '设备', badge: '通用控制台',
  explain: '这个品类没有专门的界面模块，页面全部由它的物模型和展示设置生成。',
  menu: { alarms: '告警与规则', screens: '组态画面', dashboard: '看板', devices: '设备', products: '产品', characters: '角色', 'app-users': 'App 用户', firmware: '固件与升级' },
  placeholder: {
    'app-users': '这里将查看用户账号和他们绑定的设备。', firmware: '这里将管理固件库和批量升级任务。',
  },
  figures: { online: '在线设备', products: '产品数' },
  total: '设备总数', online: '当前在线', onlineRate: '在线率', activeToday: '24 小时内上线', newWeek: '近 7 天新增',
  sum: '{name} 合计', avg: '{name} 平均', on: '{name} 打开中', onlineChart: '近 24 小时在线设备数',
  trend: '{name}：24 小时平均值', hour: '时刻', count: '台数', generatedFrom: '以上指标来自物模型里标为“关键”的数据项。',
  noKey: '物模型里还没有可汇总的关键数据项。', switchOn: '打开', switchOff: '关闭', confirmSwitch: '确定把“{device}”的“{name}”设为“{value}”？',
}
const en: typeof zh = {
  name: 'Generic devices', device: 'Device', devices: 'Devices', badge: 'Generic console',
  explain: 'No console module is written for this kind of hardware: every page is generated from its thing model and presentation settings.',
  menu: { alarms: 'Alarms and rules', screens: 'Screens', dashboard: 'Dashboard', devices: 'Devices', products: 'Products', characters: 'Characters', 'app-users': 'App users', firmware: 'Firmware' },
  placeholder: {
    'app-users': 'User accounts and the devices bound to them will be listed here.', firmware: 'The firmware library and rollouts will be managed here.',
  },
  figures: { online: 'Devices online', products: 'Products' },
  total: 'Devices', online: 'Online now', onlineRate: 'Online rate', activeToday: 'Seen in 24 hours', newWeek: 'New in 7 days',
  sum: '{name}, total', avg: '{name}, average', on: '{name}: switched on', onlineChart: 'Devices online, last 24 hours',
  trend: '{name}: average over 24 hours', hour: 'Hour', count: 'Devices', generatedFrom: 'These figures come from the properties marked as key in the thing model.',
  noKey: 'The thing model has no key property to add up yet.', switchOn: 'Turn on', switchOff: 'Turn off', confirmSwitch: 'Set “{name}” of “{device}” to “{value}”?',
}
export default { 'zh-CN': zh, en }
