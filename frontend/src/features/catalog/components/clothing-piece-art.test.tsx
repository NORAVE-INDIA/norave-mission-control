import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { RailPictures } from "../api/trending";
import { ClothingPieceArt } from "./clothing-piece-art";

const pic = { asset_id: "a", thumb_url: "https://media.example/cut.png" };
const pictures = (hang: RailPictures["hang"], front: typeof pic | null): RailPictures => ({ hang, front, back: null, side: null });

/** What is drawn: hook, hanger (tan curve), strap (dark box), board (dark board), and where the picture starts. */
function parts(p: RailPictures, model = false) {
  const { container } = render(<ClothingPieceArt photo="https://media.example/photo.jpg" pictures={p} model={model} />);
  const paths = [...container.querySelectorAll("path")].map((e) => e.getAttribute("d"));
  const rects = [...container.querySelectorAll("rect")].map((e) => `${e.getAttribute("width")}x${e.getAttribute("height")}`);
  return {
    hook: paths.some((d) => d?.startsWith("M100 36")),
    hanger: paths.includes("M38 57 Q100 30 162 57"),
    strap: rects.includes("14x32"),
    board: rects.includes("152x190"),
    top: container.querySelector("image")?.getAttribute("y"),
  };
}

describe("a clothing rail piece, drawn as the store hangs it", () => {
  it("hangs clothes on the tan hanger from a hook, the cut-out from y 25", () => {
    expect(parts(pictures("hanger", pic))).toEqual({ hook: true, hanger: true, strap: false, board: false, top: "25" });
  });
  it("hangs anything else on a strap, the cut-out from y 78", () => {
    expect(parts(pictures("strap", pic))).toEqual({ hook: true, hanger: false, strap: true, board: false, top: "78" });
  });
  it("adds no hook or hanger when the hanger is in the photo", () => {
    expect(parts(pictures("photo", pic))).toEqual({ hook: false, hanger: false, strap: false, board: false, top: "0" });
  });
  it("puts a piece with no cut-out on a board under a strap", () => {
    expect(parts(pictures("hanger", null))).toEqual({ hook: true, hanger: false, strap: true, board: true, top: "87.4" });
  });
  it("hangs a 3D piece's pictures under its hanger, as the store's fallback", () => {
    expect(parts(pictures("photo", pic), true)).toEqual({ hook: true, hanger: true, strap: false, board: false, top: "32" });
  });
});
