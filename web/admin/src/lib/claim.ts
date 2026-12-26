import type { FieldProblem } from '@/api/services'
import type { ClaimCode } from '@/api/types'

/** The devices a batch was refused for, by name: the API names them `device_ids.<index>`. */
export function claimErrors(fields: FieldProblem[], devices: { name: string }[]): string[] {
  return fields.flatMap((f) => {
    const index = /^device_ids\.(\d+)$/.exec(f.field)?.[1]
    const device = index === undefined ? undefined : devices[Number(index)]
    return device ? [device.name] : []
  })
}

/** The table that is downloaded, headings first. */
export function claimRows(codes: ClaimCode[], headings: string[], nameOf: (id: string) => string, expiry: (at: string | null) => string): string[][] {
  return [headings, ...codes.map((c) => [nameOf(c.device_id), c.device_key, c.code, expiry(c.expires_at)])]
}
