// Icon names the app understands (app/lib/core/modules/device_look.dart) and the
// console's drawing of each. A suggestion list only: any name may be stored.
export const APP_ICONS: Record<string, string> = {
  device: 'chip', gateway: 'link', meter: 'gauge', bulb: 'bulb', camera: 'camera', scan: 'scan', power: 'power',
  bell: 'bell', home: 'home', clock: 'clock', volume: 'volume', wifi: 'wifi', shield: 'shield', gauge: 'gauge',
  chip: 'chip', sparkle: 'sparkle', monitor: 'monitor', chat: 'chat', mic: 'mic', globe: 'globe',
}

/** The console's icon for a name, the plain device for one it cannot draw. */
export const iconFile = (name: string): string => APP_ICONS[name] ?? 'chip'
