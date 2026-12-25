/** `serial_number,name` with an optional header line; no quoting. */
export function parseDeviceCsv(text: string): { serial_number: string; name: string }[] {
  const lines = text.replace(/^\uFEFF/, '').split(/\r?\n/).filter((l) => l.trim())
  if (lines[0]?.toLowerCase().startsWith('serial_number')) lines.shift()
  return lines.map((line) => {
    const [serial = '', ...rest] = line.split(',')
    return { serial_number: serial.trim(), name: rest.join(',').trim() }
  })
}
