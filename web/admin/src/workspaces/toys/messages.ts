const zh = {
  name: 'AI 玩具', device: '玩具', devices: '玩具', tagline: '会聊天的玩具：角色、对话和家长',
  category: { ai_toy: 'AI 玩具' },
  menu: { screens: '组态画面', dashboard: '看板', devices: '玩具', products: '产品', characters: '角色', conversations: '对话记录', 'app-users': 'App 用户（家长）', firmware: '固件与升级' },
  placeholder: {
    conversations: '这里将按玩具、角色和时间查找对话记录。单个玩具的对话已经可以在它的页面里看。',
    'app-users': '这里将查看家长账号和他们绑定的玩具，处理导出与删除数据的请求。',
    firmware: '这里将管理玩具固件库和灰度升级任务。',
  },
  figures: { conversations: '今日对话', active: '24 小时内活跃' },
  list: {
    owner: '家长', character: '当前角色', battery: '电量', lastTalk: '最近对话', state: '状态', anyCharacter: '全部角色',
    anyBinding: '绑定与否', bound: '已绑定', unbound: '未绑定', anyFirmware: '全部固件', lowBattery: '只看低电量',
  },
  state: { talking: '对话中', idle: '待机', offline: '离线' },
  dashboard: {
    conversations: '今日对话', active: '活跃玩具', newly: '近 7 天新激活', blocked: '今日拦截内容', blockedNote: '内容安全拦下的回复',
    trend: '近 14 天对话量', characters: '最常用的角色', charactersNote: '按使用它的玩具数',
    byHour: '一天里什么时候聊', latency: '首句响应时间', latencyNote: '从孩子说完到玩具开口',
    median: '中位数', p95: '95 分位', usage: '今日语音与模型用量', asr: '语音识别', tts: '语音合成', llm: '大模型',
    firmware: '在用固件版本', conversationUnit: '次', hourUnit: '时刻', msUnit: '毫秒', toyUnit: '个玩具', dateUnit: '日期',
    minutes: '{n} 分钟', characterCount: '{n} 字', tokens: '{n} tokens',
  },
  header: {
    speakingAs: '正在扮演', noCharacter: '未选角色', volume: '音量', today: '今日对话', turns: '{n} 次', change: '换角色',
    restart: '重启', upgrade: '升级固件', battery: '电量', low: '电量低', pick: '给这个玩具换一个角色',
    confirmRestart: '确定重启“{device}”？正在进行的对话会中断。', changed: '角色已更换，下次对话生效',
    volumeSent: '音量已下发', volumeQueued: '玩具不在线，音量会在下次连接时送达',
  },
}
const en: typeof zh = {
  name: 'AI toys', device: 'Toy', devices: 'Toys', tagline: 'Talking toys: characters, conversations and parents',
  category: { ai_toy: 'AI toy' },
  menu: { screens: 'Screens', dashboard: 'Dashboard', devices: 'Toys', products: 'Products', characters: 'Characters', conversations: 'Conversations', 'app-users': 'App users (parents)', firmware: 'Firmware' },
  placeholder: {
    conversations: 'Conversations will be searchable by toy, character and time. A single toy’s conversations are already on its page.',
    'app-users': 'Parent accounts and their toys will be listed here, with data export and deletion requests.',
    firmware: 'The toy firmware library and staged rollouts will be managed here.',
  },
  figures: { conversations: 'Conversations today', active: 'Active in 24 hours' },
  list: {
    owner: 'Parent', character: 'Character', battery: 'Battery', lastTalk: 'Last conversation', state: 'State', anyCharacter: 'Any character',
    anyBinding: 'Bound or not', bound: 'Bound', unbound: 'Not bound', anyFirmware: 'Any firmware', lowBattery: 'Low battery only',
  },
  state: { talking: 'Talking', idle: 'Idle', offline: 'Offline' },
  dashboard: {
    conversations: 'Conversations today', active: 'Active toys', newly: 'Activated in 7 days', blocked: 'Blocked today', blockedNote: 'Replies stopped by content safety',
    trend: 'Conversations, last 14 days', characters: 'Most used characters', charactersNote: 'By the number of toys using each',
    byHour: 'When children talk', latency: 'Time to first audio', latencyNote: 'From the child finishing to the toy speaking',
    median: 'Median', p95: '95th percentile', usage: 'Speech and model usage today', asr: 'Speech recognition', tts: 'Speech synthesis', llm: 'Language model',
    firmware: 'Firmware in the field', conversationUnit: 'Conversations', hourUnit: 'Hour of day', msUnit: 'ms', toyUnit: 'Toys', dateUnit: 'Date',
    minutes: '{n} min', characterCount: '{n} characters', tokens: '{n} tokens',
  },
  header: {
    speakingAs: 'Speaking as', noCharacter: 'No character', volume: 'Volume', today: 'Conversations today', turns: '{n}', change: 'Change character',
    restart: 'Restart', upgrade: 'Upgrade', battery: 'Battery', low: 'Battery low', pick: 'Choose another character for this toy',
    confirmRestart: 'Restart “{device}”? A conversation in progress will be cut off.', changed: 'Character changed; it applies from the next conversation',
    volumeSent: 'Volume sent', volumeQueued: 'The toy is offline; the volume is delivered when it next connects',
  },
}
export default { 'zh-CN': zh, en }
