export const integrationKeys = {
  all: ["integrations"] as const,
  list: () => [...integrationKeys.all, "list"] as const,
  payments: () => [...integrationKeys.all, "payments"] as const,
};
