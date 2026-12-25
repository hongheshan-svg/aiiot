// Every folder here with an index.ts that exports a workspace is a product
// line's console; adding one needs no change anywhere else.
import type { CategoryInfo, Tone } from '@/api/types'
import { generic } from './generic'
import type { Line, MenuEntry, Workspace } from './types'

const found = import.meta.glob<Workspace>(['./*/index.ts', '!./generic/index.ts'], { eager: true, import: 'default' })

export const workspaces: Workspace[] = Object.values(found).sort((a, b) => a.order - b.order)
export { generic }

export function moduleFor(category: string): Workspace {
  return workspaces.find((w) => w.categories.includes(category)) ?? generic
}

const unique = <T>(values: T[]): T[] => [...new Set(values)]

function line(module: Workspace, info: CategoryInfo[]): Line {
  const isGeneric = module === generic
  const first = info[0]
  return {
    id: isGeneric ? first!.key : module.id,
    module,
    generic: isGeneric,
    categories: info.map((c) => c.key),
    categoryName: isGeneric ? first!.name : '',
    icon: isGeneric ? first!.icon : module.icon,
    tone: (isGeneric ? first!.tone : module.tone) as Tone,
    capabilities: unique(info.flatMap((c) => c.capabilities)),
    provisioning: unique(info.flatMap((c) => c.provisioning)),
    info,
  }
}

/** Tailored lines first, in their modules' order, then one line per other category. */
export function resolveLines(categories: CategoryInfo[]): Line[] {
  const tailored = workspaces.flatMap((w) => {
    const mine = w.categories.flatMap((key) => categories.filter((c) => c.key === key))
    return mine.length ? [line(w, mine)] : []
  })
  const others = categories.filter((c) => moduleFor(c.key) === generic).map((c) => line(generic, [c]))
  return [...tailored, ...others]
}

export function menuFor(of: Line): MenuEntry[] {
  return of.module.menu.filter((entry) => entry.visible?.(of) ?? true)
}

export const hasCapability = (name: Line['capabilities'][number]) => (l: Line) => l.capabilities.includes(name)
export const provisions = (mode: Line['provisioning'][number]) => (l: Line) => l.provisioning.includes(mode)
