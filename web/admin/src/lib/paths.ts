// Addresses inside a product line. The line is part of every one of them.
export const linePath = (line: string, page = 'dashboard'): string => `/w/${encodeURIComponent(line)}/${page}`
export const devicePath = (line: string, id: string): string => linePath(line, `devices/${encodeURIComponent(id)}`)
export const productPath = (line: string, id: string): string => linePath(line, `products/${encodeURIComponent(id)}`)
/** For a device whose line the caller does not know. */
export const findPath = (id: string): string => `/find/${encodeURIComponent(id)}`
