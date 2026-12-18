/** Query keys of the site document. */
export const siteKeys = {
  all: ["site"] as const,
  doc: () => [...siteKeys.all, "doc"] as const,
  links: () => [...siteKeys.all, "links"] as const,
};
