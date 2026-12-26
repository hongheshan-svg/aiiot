// A ZIP archive without compression, enough to hand out several files as one.

const table = Array.from({ length: 256 }, (_, n) => {
  let c = n
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
  return c >>> 0
})

export function crc32(data: Uint8Array): number {
  let c = 0xffffffff
  for (const byte of data) c = table[(c ^ byte) & 255]! ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}

export interface ZipEntry {
  /** ASCII. */
  name: string
  data: Uint8Array
}

/** Fewer than 65535 entries and less than 4 GiB in all. */
export function zip(entries: ZipEntry[]): Uint8Array<ArrayBuffer>[] {
  const encoder = new TextEncoder()
  const parts: Uint8Array<ArrayBuffer>[] = []
  const directory: Uint8Array<ArrayBuffer>[] = []
  let offset = 0
  const record = (size: number, fields: [number, number, number][], name: Uint8Array) => {
    const out = new Uint8Array(size + name.length)
    const view = new DataView(out.buffer)
    for (const [at, bytes, value] of fields) {
      if (bytes === 4) view.setUint32(at, value, true)
      else view.setUint16(at, value, true)
    }
    out.set(name, size)
    return out
  }
  for (const entry of entries) {
    const name = encoder.encode(entry.name)
    const crc = crc32(entry.data)
    const size = entry.data.length
    const local = record(30, [[0, 4, 0x04034b50], [4, 2, 20], [12, 2, 0x21], [14, 4, crc], [18, 4, size], [22, 4, size], [26, 2, name.length]], name)
    directory.push(record(46, [[0, 4, 0x02014b50], [4, 2, 20], [6, 2, 20], [14, 2, 0x21], [16, 4, crc], [20, 4, size], [24, 4, size], [28, 2, name.length], [42, 4, offset]], name))
    parts.push(local, new Uint8Array(entry.data))
    offset += local.length + size
  }
  const length = directory.reduce((n, d) => n + d.length, 0)
  const end = record(22, [[0, 4, 0x06054b50], [8, 2, entries.length], [10, 2, entries.length], [12, 4, length], [16, 4, offset]], new Uint8Array())
  return [...parts, ...directory, end]
}
