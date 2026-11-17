/** The 10 character Amazon product code, from what the person pasted. */

const ASIN = /^[A-Z0-9]{10}$/;
const LINK = /amazon\.in\/(?:[^/?#]+\/)?(?:dp|gp\/product)\/([A-Za-z0-9]{10})(?:[/?#]|$)/i;

/** "b0abc12345", "B0ABC12345" or a full amazon.in link (with or without www, query or product name) give the code. Anything else gives null. */
export function parseAsin(text: string): string | null {
  const clean = text.trim();
  if (clean === "") return null;
  const link = LINK.exec(clean);
  const code = (link ? link[1] : clean).toUpperCase();
  return ASIN.test(code) ? code : null;
}

export const ASIN_HELP = "Paste the 10 character ASIN or an amazon.in product link.";

/** The "Buy on Amazon" address for a code. */
export function amazonUrl(asin: string): string {
  return `https://www.amazon.in/dp/${asin}`;
}
