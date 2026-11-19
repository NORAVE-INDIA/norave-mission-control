import type { RailPictures } from "../api/trending";

/**
 * The store's clothing rail draws each piece in a 200 by 310 box, the hook's root (y 4) on the rail's centre. These
 * numbers are the store's own (clothing-scene.tsx in the store), so Mission Control shows the same hardware in the
 * same places, only flat and facing you.
 */
// The drawing starts at the rail's top edge (its centre 4, less its radius 4.6), so the picture lines up with the rail
// drawn across the preview. The hook's curl over the rail goes above that edge, so the drawing may overflow.
export const BOX = { w: 200, h: 310, top: -0.6 } as const;

type Area = { top: number; height: number };

/** Where the picture hangs under each kind of hardware, as on the store. */
function areaFor(hang: RailPictures["hang"], model: boolean): Area {
  if (model) return hang === "strap" ? { top: 78, height: BOX.h - 78 } : { top: 32, height: BOX.h - 32 };
  return hang === "photo" ? { top: 0, height: BOX.h } : hang === "hanger" ? { top: 25, height: BOX.h - 25 } : { top: 78, height: BOX.h - 78 };
}

const METAL = "fill-none stroke-[var(--brand-grey)]";

/** The chrome hook, through the store's points, curling over the rail. */
function Hook() {
  return <path d="M100 36 L100 8 L100.4 -1 L102.4 -3.6 L104.8 -2.6 L105.6 0" className={METAL} strokeWidth={2.6} strokeLinecap="round" strokeLinejoin="round" />;
}

/** The tan leather shoulder hanger. */
function Hanger() {
  return <path d="M38 57 Q100 30 162 57" className="fill-none stroke-[var(--hat-band)]" strokeWidth={8.6} strokeLinecap="round" />;
}

/** The black leather strap with a chrome ring at its foot. */
function Strap() {
  return (
    <>
      <rect x={93} y={34} width={14} height={32} className="fill-[var(--hat-felt)]" />
      <circle cx={100} cy={72} r={5.4} className={METAL} strokeWidth={2} />
    </>
  );
}

/** A piece with no cut-out: its photo on a dark leather board. */
function Board({ url }: { url: string | null }) {
  return (
    <>
      <rect x={24} y={78} width={152} height={190} className="fill-[var(--hat-felt)]" />
      {url ? <image href={url} x={33.1} y={87.4} width={133.8} height={171} preserveAspectRatio="xMidYMid slice" /> : null}
    </>
  );
}

export type ClothingPieceArtProps = { photo: string | null; pictures: RailPictures; model: boolean };

/**
 * One clothing rail piece as the store hangs it. A 3D piece is drawn with its pictures, which is also what the store
 * shows when its model cannot load. The price tag is left out.
 */
export function ClothingPieceArt({ photo, pictures, model }: ClothingPieceArtProps) {
  const { hang, front } = pictures;
  const area = areaFor(hang, model);
  const hook = hang !== "photo" || !front || model;
  const hardware = model ? (hang === "strap" ? "strap" : "hanger") : hang === "hanger" && front ? "hanger" : hang === "strap" || !front ? "strap" : null;
  return (
    <svg viewBox={`0 ${BOX.top} ${BOX.w} ${BOX.h - BOX.top}`} className="block h-auto w-full overflow-visible" aria-hidden>
      {hook ? <Hook /> : null}
      {hardware === "hanger" ? <Hanger /> : hardware === "strap" ? <Strap /> : null}
      {front ? (
        front.thumb_url ? <image href={front.thumb_url} x={0} y={area.top} width={BOX.w} height={area.height} preserveAspectRatio="xMidYMin meet" /> : null
      ) : (
        <Board url={photo} />
      )}
    </svg>
  );
}
