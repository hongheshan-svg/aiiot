// How a kind of product looks. A category without an entry falls back to
// `generic`, so a new kind of hardware appears correctly before it has one.

export interface CategoryLook {
  icon: string
  tone: 'blue' | 'orange' | 'green' | 'purple' | 'yellow' | 'gray'
}

export const categories: Record<string, CategoryLook> = {
  ai_toy: { icon: 'sparkle', tone: 'blue' },
  industrial_gateway: { icon: 'wifi', tone: 'orange' },
  field_meter: { icon: 'gauge', tone: 'green' },
  learning_device: { icon: 'camera', tone: 'purple' },
  generic: { icon: 'chip', tone: 'gray' },
}

export function categoryKey(category: string): string {
  return category in categories ? category : 'generic'
}

export function categoryLook(category: string): CategoryLook {
  return categories[categoryKey(category)]!
}
