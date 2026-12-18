import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { RoleSelect, rolesFor } from "./role-select";

describe("RoleSelect", () => {
  it("shows the roles a person may give as cards saying what each is for", async () => {
    const onChange = vi.fn();
    render(<RoleSelect id="r" value="viewer" onChange={onChange} allowed={rolesFor("admin")} />);
    expect(screen.queryByRole("radio", { name: /Owner/ })).not.toBeInTheDocument();
    expect(screen.getByRole("radio", { name: /Editor/ })).toHaveTextContent("Edits the store's content.");
    expect(screen.getByRole("radio", { name: /Viewer/ })).toHaveAttribute("aria-checked", "true");
    await userEvent.click(screen.getByRole("radio", { name: /Operations/ }));
    expect(onChange).toHaveBeenCalledWith("operations");
  });
});
