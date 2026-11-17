export const vaultKeys = {
  all: ["vault"] as const,
  lists: () => [...vaultKeys.all, "list"] as const,
  list: (filters: { q: string; category: string }) => [...vaultKeys.lists(), filters] as const,
};
