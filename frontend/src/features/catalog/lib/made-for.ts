/** Who a product is for (R4): the three choices, in the server's words and the screen's. */
export const MADE_FOR = [
  { value: "men", label: "Men" },
  { value: "women", label: "Women" },
  { value: "everyone", label: "Everyone" },
] as const;

export type MadeFor = (typeof MADE_FOR)[number]["value"];
