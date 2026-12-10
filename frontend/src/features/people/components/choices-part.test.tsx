import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { choicesSchema } from "../api/schemas";
import { ChoicesPart } from "./choices-part";

const line = (i: number, over: Record<string, unknown> = {}) => ({
  id: `c${i}`,
  channel: "offers",
  yes: i % 2 === 0,
  place: "account",
  words: `Words ${i}`,
  at: `2026-12-0${i + 1}T10:00:00Z`,
  ...over,
});

describe("Message choices on a person", () => {
  it("shows where each choice stands and the words shown, a Notify me yes by the piece's name", () => {
    const choices = choicesSchema.parse({
      new_batches: true,
      new_batches_at: "2026-12-04T10:00:00Z",
      offers: false,
      history: [line(0, { channel: "list", place: "notify", list_name: "Ranch Hat", words: "We use this only to tell you." })],
    });
    render(<ChoicesPart choices={choices} />);
    expect(screen.getByText("Yes, since 4 Dec 2026")).toBeInTheDocument();
    expect(screen.getByText("No")).toBeInTheDocument();
    expect(screen.getByText("Yes to Ranch Hat")).toBeInTheDocument();
    expect(screen.getByText(/^with Notify me,/)).toBeInTheDocument();
    expect(screen.getByText("We use this only to tell you.")).toBeInTheDocument();
  });

  it("shows a no given by the unsubscribe link in an email", () => {
    const choices = choicesSchema.parse({ history: [line(1, { yes: false, place: "email", words: "Unsubscribed from news and offers by the link in an email." })] });
    render(<ChoicesPart choices={choices} />);
    expect(screen.getByText("No to offers")).toBeInTheDocument();
    expect(screen.getByText(/^by the link in an email,/)).toBeInTheDocument();
  });

  it("shows review requests on by default, and a no to them in the record", () => {
    const fresh = render(<ChoicesPart choices={choicesSchema.parse({})} />);
    expect(screen.getByText("Review requests").nextElementSibling).toHaveTextContent(/^Yes$/);
    fresh.unmount();
    const choices = choicesSchema.parse({
      reviews: false,
      reviews_at: "2026-12-10T10:00:00Z",
      history: [line(1, { channel: "reviews", yes: false, place: "email", words: "Unsubscribed from review requests by the link in an email." })],
    });
    render(<ChoicesPart choices={choices} />);
    expect(screen.getByText("Review requests").nextElementSibling).toHaveTextContent(/^No$/);
    expect(screen.getByText("No to review requests")).toBeInTheDocument();
  });

  it("shows the newest three, then all on asking", async () => {
    render(<ChoicesPart choices={choicesSchema.parse({ history: [0, 1, 2, 3, 4].map((i) => line(i)) })} />);
    expect(screen.getAllByRole("listitem")).toHaveLength(3);
    await userEvent.click(screen.getByRole("button", { name: "Show all 5" }));
    expect(screen.getAllByRole("listitem")).toHaveLength(5);
  });

  it("says when nothing was recorded", () => {
    render(<ChoicesPart choices={choicesSchema.parse({})} />);
    expect(screen.getByText("No choices recorded yet.")).toBeInTheDocument();
  });
});
