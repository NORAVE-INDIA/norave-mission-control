export const amazonKeys = {
  all: ["amazon"] as const,
  summary: () => [...amazonKeys.all, "summary"] as const,
  lists: () => [...amazonKeys.all, "list"] as const,
  list: (state: string, page: number, size: number) => [...amazonKeys.lists(), state, page, size] as const,
  details: () => [...amazonKeys.all, "detail"] as const,
  detail: (id: string, check: string) => [...amazonKeys.details(), id, check] as const,
  checks: (page: number, size: number) => [...amazonKeys.all, "checks", page, size] as const,
};
