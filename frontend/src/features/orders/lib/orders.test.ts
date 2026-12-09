import { describe, expect, it } from "vitest";

import { emailText, engineText, ordersQuery, paymentText, piecesText, refundToSend, returnRowText, statusText, waited } from "./orders";

describe("order words", () => {
  it("says how the payment went", () => {
    expect(paymentText("captured", "upi")).toBe("Paid by UPI");
    expect(paymentText("captured", "")).toBe("Paid");
    expect(paymentText("captured", "test")).toBe("Paid by the simulator");
    expect(paymentText("failed", "card")).toBe("Payment failed");
    expect(paymentText("created", "")).toBe("Payment started");
    expect(paymentText("", "")).toBe("No payment yet");
  });
  it("names the engine and the piece numbers", () => {
    expect(engineText("razorpay", "test")).toBe("Razorpay test");
    expect(engineText("razorpay", "live")).toBe("Razorpay");
    expect(engineText("simulator", "test")).toBe("Simulator");
    expect(piecesText([7])).toBe("Piece 07");
    expect(piecesText([7, 12])).toBe("Pieces 07, 12");
    expect(piecesText([])).toBe("");
    expect(statusText("pending_payment")).toBe("Waiting for payment");
  });
  it("builds the address part, leaving out an unknown status", () => {
    expect(ordersQuery({ q: " NRV-10 ", status: "paid", page: 2, size: 50 })).toBe("page=2&size=50&q=NRV-10&status=paid");
    expect(ordersQuery({ q: "", status: "lost", page: 1, size: 20 })).toBe("page=1&size=20");
    expect(ordersQuery({ q: "", status: "refunds", page: 1, size: 20 })).toBe("page=1&size=20&status=refunds");
    // The tabs that are lists of their own reach the server too (they were dropped before S10a1-2).
    expect(ordersQuery({ q: "", status: "held", page: 1, size: 20 })).toBe("page=1&size=20&status=held");
    expect(ordersQuery({ q: "", status: "cancel_requested", page: 1, size: 20 })).toBe("page=1&size=20&status=cancel_requested");
  });
  it("says how each order email went", () => {
    expect(emailText("cancelled", "sent")).toBe("Cancelled and refunded email sent");
    expect(emailText("paid", "not_set_up")).toBe("Order confirmed email not sent, email is not set up on the store");
    expect(emailText("return_asked", "sent")).toBe("Return or exchange received email sent");
    expect(emailText("ticket_reply", "failed")).toBe("Help reply email could not be sent");
    expect(emailText("unfilled", "failed")).toBe("Could not be filled email could not be sent");
  });
});

describe("pack and dispatch words", () => {
  it("reads today in IST and calls an order late only after its day", async () => {
    const { isLate, todayIst } = await import("./orders");
    const at = new Date("2026-11-20T19:00:00Z"); // 21 Nov 12:30 AM IST
    expect(todayIst(at)).toBe("2026-11-21");
    expect(isLate("2026-11-20", at)).toBe(true);
    expect(isLate("2026-11-21", at)).toBe(false);
    expect(isLate("", at)).toBe(false);
  });
});

describe("refund to send", () => {
  const paid = [{ status: "captured" }];
  it("is sent again only when no refund went through or is on its way", () => {
    expect(refundToSend({ payments: paid, refunds: [] })).toBe(true);
    expect(refundToSend({ payments: paid, refunds: [{ status: "failed", provider_refund_id: "rfnd_1" }] })).toBe(true);
    expect(refundToSend({ payments: paid, refunds: [{ status: "pending", provider_refund_id: "" }] })).toBe(true);
    expect(refundToSend({ payments: paid, refunds: [{ status: "pending", provider_refund_id: "rfnd_1" }] })).toBe(false);
    expect(refundToSend({ payments: paid, refunds: [{ status: "processed", provider_refund_id: "rfnd_1" }] })).toBe(false);
    expect(refundToSend({ payments: [{ status: "failed" }], refunds: [] })).toBe(false);
  });
});

describe("waited", () => {
  it("counts the wait in days", () => {
    expect([0, 1, 12].map(waited)).toEqual(["today", "yesterday", "12 days ago"]);
  });
});

describe("a return on the orders list", () => {
  it("says where it stands, and when it is back with us", () => {
    expect(returnRowText("asked", true)).toBe("Asked to exchange");
    expect(returnRowText("on_its_way", false)).toBe("Return in progress");
    expect(returnRowText("arrived", false)).toBe("Back with us");
  });
});
