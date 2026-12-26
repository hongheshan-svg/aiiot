import type { StreamMessages } from './stream.zh-CN'

const en: StreamMessages = {
  title: 'Live messages', about: 'What this device sends and receives right now, to bring up hardware and find faults. Nothing is stored; it is gone when the page is closed.',
  start: 'Start watching', stop: 'Stop', pause: 'Pause', resume: 'Resume', clear: 'Clear', export: 'Export',
  watching: 'Watching', connecting: 'Connecting…', retrying: 'Connection lost, connecting again…', idle: 'Not started', over: 'Ended',
  until: 'Ends by itself at {time} at the latest', offline: 'The device is offline. Its next connection will show here.',
  hidden: 'What was said is hidden, only its length is shown: this account may not read conversations.',
  ownerDisabled: 'What was said is hidden, only its length is shown: the account of this device’s owner is disabled, so its conversations are neither stored nor shown.',
  notCaptured: 'A gateway node is capturing as many devices as it can. While this device is connected there, its messages do not show.',
  recorded: 'This watch is recorded in the audit log.', recordedContent: 'You can see what is said, so this watch is recorded as reading a conversation.',
  denied: 'Watching the messages of a device needs the permission to debug devices.',
  ended: {
    expired: 'A watch lasts this long at most. Start again if you need to.', device_changed: 'The device changed hands or place, so the watch ended.',
    device_gone: 'The device was deleted, so the watch ended.', permission: 'The account or its permissions changed, so the watch ended.', server: 'The server ended the watch.',
  },
  direction: 'Direction', anyDirection: 'Both directions', up: 'From the device', down: 'To the device', kindFilter: 'All kinds', search: 'Search',
  held: '{n} new while paused', skipped: '{n} skipped', empty: 'No messages yet.', noMatch: 'No message matches.',
  sound: '{seconds} s of audio, {frames} frames, {size}', bytes: '{n} bytes', sub: 'Sub-device {address}',
  detail: 'Message', time: 'Time', kind: 'Kind', name: 'Name', transport: 'Link', size: 'Size', hex: 'Raw frame', body: 'Body', close: 'Close',
  exportTitle: 'Export what is on the screen', exportNote: 'The {n} entries on the screen are exported. Keys and tokens are already removed, but device identifiers, network addresses and readings are in it.',
  exportContent: 'It also holds what was said. Keep it as you keep conversation records.',
  exportHeader: 'Device messages exported from the console: keys and tokens removed; identifiers and readings included, conversation text as far as the exporter may read it.',
  kinds: {
    check_in: 'Check-in', activation: 'Activation', connect: 'Connect', disconnect: 'Disconnect', hello: 'Hello', listen: 'Listen', text: 'Text message', tool: 'Tool',
    property: 'Property report', command: 'Command', result: 'Result', firmware: 'Firmware', presence: 'Presence', control: 'Control', audio: 'Audio', frame: 'Frame', error: 'Error',
  },
}

export default en
