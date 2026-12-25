export type Tree<T> = T & { children: Tree<T>[] }

export function toTree<T extends { id: string; parent_id: string | null }>(items: T[]): Tree<T>[] {
  const nodes = new Map<string, Tree<T>>(items.map((i) => [i.id, { ...i, children: [] }]))
  const roots: Tree<T>[] = []
  for (const node of nodes.values()) {
    const parent = node.parent_id ? nodes.get(node.parent_id) : undefined
    if (parent) parent.children.push(node)
    else roots.push(node)
  }
  return roots
}
