const zh = {
  name: '拍学机', device: '拍学机', devices: '拍学机', tagline: '拍照认物的学习机：学习时间和图鉴',
  category: { learning_device: '拍学机' },
  menu: { screens: '组态画面', dashboard: '看板', devices: '设备', products: '产品', collection: '图鉴内容', characters: '角色', 'app-users': 'App 用户', firmware: '固件与升级' },
  placeholder: {
    collection: '这里将跨设备管理图鉴内容：分类、内容复核、按保留期限清理。单台设备的图鉴已经可以在设备页里看。',
    'app-users': '这里将查看家长账号、他们绑定的拍学机和学习报告。',
    firmware: '这里将管理应用和系统镜像的升级。',
  },
  figures: { minutes: '今日学习（分钟）', recognised: '今日识别照片' },
  list: {
    owner: '家长', today: '今日学习', items: '图鉴收藏', latest: '最新收藏', lastUsed: '最近使用', battery: '电量',
    anyBinding: '绑定与否', bound: '已绑定', unbound: '未绑定', lowBattery: '只看低电量', minutes: '{n} 分钟', count: '{n} 条',
  },
  mode: { bilingual: '双语模式', single: '单语模式', reading: '读绘本模式' },
  dashboard: {
    minutes: '今天一共学了', minutesUnit: '分钟', recognised: '识别照片', newItems: '新增图鉴', active: '活跃设备', bilingual: '使用双语模式',
    bilingualNote: '{n} 台，共 {total} 台', popular: '孩子们在拍什么', popularNote: '今天识别到的类别', times: '{n} 次',
    trend: '近 14 天学习时间', discoveries: '最新发现', minuteAxis: '分钟', dateAxis: '日期', none: '今天还没有识别记录。',
  },
  header: {
    recent: '最近认识了', none: '还没有识别过任何东西。', today: '今日学习', recognised: '今日识别', items: '图鉴收藏', mode: '当前模式',
    battery: '电量', minutes: '{n} 分钟', count: '{n} 条', photos: '{n} 张', openCollection: '查看整个图鉴',
  },
}
const en: typeof zh = {
  name: 'Learning cameras', device: 'Learning camera', devices: 'Learning cameras', tagline: 'Cameras that teach: learning time and collections',
  category: { learning_device: 'Learning camera' },
  menu: { screens: 'Screens', dashboard: 'Dashboard', devices: 'Devices', products: 'Products', collection: 'Collection content', characters: 'Characters', 'app-users': 'App users', firmware: 'Firmware' },
  placeholder: {
    collection: 'Collection content across devices will be managed here: categories, review and retention. A single device’s collection is already on its page.',
    'app-users': 'Parent accounts, their cameras and learning reports will be listed here.',
    firmware: 'App and system image updates will be managed here.',
  },
  figures: { minutes: 'Minutes learned today', recognised: 'Photos recognised today' },
  list: {
    owner: 'Parent', today: 'Learning today', items: 'Collected', latest: 'Latest find', lastUsed: 'Last used', battery: 'Battery',
    anyBinding: 'Bound or not', bound: 'Bound', unbound: 'Not bound', lowBattery: 'Low battery only', minutes: '{n} min', count: '{n}',
  },
  mode: { bilingual: 'Bilingual mode', single: 'One language', reading: 'Picture-book reading' },
  dashboard: {
    minutes: 'Learned today', minutesUnit: 'minutes', recognised: 'Photos recognised', newItems: 'New collection items', active: 'Active devices', bilingual: 'Using bilingual mode',
    bilingualNote: '{n} of {total} devices', popular: 'What children photograph', popularNote: 'Categories recognised today', times: '{n}',
    trend: 'Learning time, last 14 days', discoveries: 'Latest discoveries', minuteAxis: 'Minutes', dateAxis: 'Date', none: 'Nothing recognised yet today.',
  },
  header: {
    recent: 'Recently recognised', none: 'Nothing recognised yet.', today: 'Learning today', recognised: 'Recognised today', items: 'Collected', mode: 'Current mode',
    battery: 'Battery', minutes: '{n} min', count: '{n}', photos: '{n}', openCollection: 'Open the whole collection',
  },
}
export default { 'zh-CN': zh, en }
