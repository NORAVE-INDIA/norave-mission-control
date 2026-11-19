import { describe, expect, it } from "vitest";

import { emailText, engineText, ordersQuery, paymentText, piecesText, statusText } from "./orders";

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
  });
  it("says how each order email went", () => {
    expect(emailText("cancelled", "sent")).toBe("Cancelled and refunded email sent");
    expect(emailText("paid", "not_set_up")).toBe("Order confirmed email not sent, email is not set up on the store");
    expect(emailText("unfilled", "failed")).toBe("Could not be filled email could not be sent");
  });
});
