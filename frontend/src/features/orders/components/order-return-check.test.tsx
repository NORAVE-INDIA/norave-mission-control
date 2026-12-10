import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";

import type { OrderDetail } from "../api/schemas";
import { checkText, ReturnCheckPart } from "./order-return-check";

let granted: string[] = [];
const check = vi.fn();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("../api/hooks", () => ({ useCheckReturnPiece: () => ({ mutate: check, isPending: false }) }));

type Request = OrderDetail["returns"][number];
type Piece = Request["pieces"][number];
type Check = Piece["checks"][number];
const piece = (over: Partial<Piece> = {}): Piece => ({
  line: "l1", name: "Ranch Belt", size: "M", colour: "Brown", quantity: 2, reason: "damaged", new_size: "", left: 2, checks: [], outcome: "", refund_paise: 0, ...over,
});
const done = (over: Partial<Check> = {}): Check => ({
  id: "c1", quantity: 1, fine: true, why: "", note: "", photo: false, by: "Harman", at: "2026-12-10T08:30:00Z", ...over,
});
const request = (over: Partial<Request> = {}): Request => ({ number: "R-1001", state: "pickup_booked", pieces: [piece()], ...over }) as unknown as Request;
const order = { id: "o1", number: "NRV-1001" } as unknown as OrderDetail;

describe("checking in a returned piece", () => {
  beforeEach(() => check.mockReset());

  it("says what each check found, in a line", () => {
    expect(checkText(done())).toMatch(/^1 piece back in stock, by Harman /);
    expect(checkText(done({ quantity: 2, fine: false, why: "tags_off", note: "Both tags cut." }))).toMatch(/^2 pieces kept out of stock: tags taken off\. Both tags cut\. By Harman /);
    expect(checkText(done({ fine: false, why: "damaged", note: "Buckle scratched" }))).toMatch(/: damaged\. Buckle scratched\. By Harman /);
  });

  it("lets the people who pack check a fine piece back into stock, once per opened check", () => {
    granted = ["orders.fulfil"];
    const onDone = vi.fn();
    render(<ReturnCheckPart order={order} request={request()} onDone={onDone} />);
    expect(screen.getByText("2 to check in.")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Check this piece, Ranch Belt, M, Brown" }));
    const dialog = screen.getByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Save the check" }));
    expect(check).toHaveBeenCalledTimes(1);
    const sent = check.mock.calls[0][0];
    expect(sent).toMatchObject({ id: "o1", number: "R-1001", body: { line: "l1", outcome: "fine", quantity: 2, why: "", note: "" } });
    expect(sent.body.key).toMatch(/^[0-9a-f-]{36}$/);
    // A lost answer, then the same check again: the same key, so the server counts it once.
    fireEvent.click(within(dialog).getByRole("button", { name: "Save the check" }));
    expect(check.mock.calls[1][0].body.key).toBe(sent.body.key);
    // A changed choice is a new check, never answered with the first one's result.
    fireEvent.click(within(dialog).getByRole("radio", { name: /Not fine/ }));
    check.mock.calls[0][1].onSuccess({ state: "arrived", left: 0 });
    expect(onDone).toHaveBeenCalledWith("2 pieces of Ranch Belt are back in stock.");
  });

  it("gives a changed check a new key", async () => {
    const user = userEvent.setup();
    granted = ["orders.fulfil"];
    render(<ReturnCheckPart order={order} request={request()} onDone={() => {}} />);
    fireEvent.click(screen.getByRole("button", { name: "Check this piece, Ranch Belt, M, Brown" }));
    const dialog = screen.getByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Save the check" }));
    fireEvent.click(within(dialog).getByRole("radio", { name: /Not fine/ }));
    await user.click(within(dialog).getByRole("combobox", { name: "What is wrong" }));
    await user.click(await screen.findByRole("option", { name: "Worn" }));
    fireEvent.click(within(dialog).getByRole("button", { name: "Save the check" }));
    expect(check).toHaveBeenCalledTimes(2);
    expect(check.mock.calls[1][0].body).toMatchObject({ outcome: "not_fine", why: "worn" });
    expect(check.mock.calls[1][0].body.key).not.toBe(check.mock.calls[0][0].body.key);
  });

  it("asks why a piece is not fine before it is saved, and the ask goes once it is chosen", async () => {
    const user = userEvent.setup();
    granted = ["orders.fulfil"];
    render(<ReturnCheckPart order={order} request={request()} onDone={() => {}} />);
    fireEvent.click(screen.getByRole("button", { name: "Check this piece, Ranch Belt, M, Brown" }));
    const dialog = screen.getByRole("dialog");
    fireEvent.click(within(dialog).getByRole("radio", { name: /Not fine/ }));
    fireEvent.click(within(dialog).getByRole("button", { name: "Save the check" }));
    expect(check).not.toHaveBeenCalled();
    expect(within(dialog).getByText("Choose what is wrong with it.")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("combobox", { name: "What is wrong" }));
    await user.click(await screen.findByRole("option", { name: "Damaged" }));
    expect(within(dialog).queryByText("Choose what is wrong with it.")).toBeNull();
  });

  it("shows the checks made, the photo only to people who see the address, and says who may check", () => {
    granted = ["orders.view"];
    const checked = piece({ left: 1, checks: [done({ fine: false, why: "worn", photo: true })] });
    render(<ReturnCheckPart order={order} request={request({ state: "arrived", pieces: [checked] })} onDone={() => {}} />);
    expect(screen.getByText(/^1 piece kept out of stock: worn\. By Harman/)).toBeInTheDocument();
    expect(screen.getByText("Only people who see the address see the photo.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Check this piece/ })).toBeNull();
    expect(screen.getByText("Only owners, admins and operations check a returned piece.")).toBeInTheDocument();
  });

  it("shows nothing before the request is approved", () => {
    granted = ["orders.fulfil"];
    const { container } = render(<ReturnCheckPart order={order} request={request({ state: "asked" })} onDone={() => {}} />);
    expect(container).toBeEmptyDOMElement();
  });
});
