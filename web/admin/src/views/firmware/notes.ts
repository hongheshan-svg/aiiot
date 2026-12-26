/** Notes without the languages left empty. */
export const written = (notes: Record<string, string>): Record<string, string> =>
  Object.fromEntries(Object.entries(notes).filter(([, text]) => text.trim()))
