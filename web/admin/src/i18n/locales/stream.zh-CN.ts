const zhCN = {
  title: '实时消息流', about: '查看这台设备正在收发什么，用来对接硬件、排查故障。内容不落库，关掉页面就没有了。',
  start: '开始查看', stop: '停止', pause: '暂停', resume: '继续', clear: '清空', export: '导出',
  watching: '正在查看中', connecting: '正在连接…', retrying: '连接断开，正在重新连接…', idle: '尚未开始', over: '已结束',
  until: '最迟 {time} 自动结束', offline: '设备当前离线，上线后第一次连接就会显示出来。',
  hidden: '对话内容已隐藏，只显示字数：这个账号没有“查看对话”权限。',
  ownerDisabled: '对话内容已隐藏，只显示字数：设备主人的账号已停用，这期间的对话既不保存，也不展示。',
  notCaptured: '网关节点同时采集的设备已到上限，连在这个节点上时，这台设备的消息不会显示。',
  recorded: '这次查看记入审计日志。', recordedContent: '你能看到对话内容，这次查看按“查看对话”记入审计日志。',
  denied: '查看设备消息需要“设备调试”权限。',
  ended: {
    expired: '已达到单次查看的时长上限。需要的话重新开始。', device_changed: '设备换了主人或位置，查看已结束。',
    device_gone: '设备已删除，查看已结束。', permission: '账号或权限有变化，查看已结束。', server: '服务端结束了查看。',
  },
  direction: '方向', anyDirection: '收发全部', up: '设备发来', down: '发给设备', kindFilter: '全部类型', search: '搜索内容',
  held: '暂停期间新增 {n} 条', skipped: '跳过了 {n} 条', empty: '还没有消息。', noMatch: '没有符合条件的消息。',
  sound: '{seconds} 秒音频，{frames} 帧，{size}', bytes: '{n} 字节', sub: '子设备 {address}',
  detail: '消息详情', time: '时间', kind: '类型', name: '名称', transport: '通道', size: '大小', hex: '原始帧', body: '内容', close: '关闭',
  exportTitle: '导出屏幕上的消息', exportNote: '导出的是当前屏幕上的 {n} 条。密钥和令牌已经去掉，但里面有设备标识、网络地址、读数等信息。',
  exportContent: '还包含对话原文，请按对话记录保管。',
  exportHeader: '从控制台导出的设备消息：密钥与令牌已去除；含设备标识与读数，对话原文按导出人的权限而定。',
  kinds: {
    check_in: '报到', activation: '激活', connect: '连接', disconnect: '断开', hello: '握手', listen: '聆听', text: '文本消息', tool: '工具',
    property: '属性上报', command: '下发', result: '结果', firmware: '固件', presence: '在线状态', control: '控制', audio: '音频', frame: '数据帧', error: '错误',
  },
}

export default zhCN
export type StreamMessages = typeof zhCN
