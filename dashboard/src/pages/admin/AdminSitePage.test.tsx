import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { AdminSitePage } from "./AdminSitePage";

const mutate = vi.fn();
const query = { data: undefined as unknown, isLoading: false };

vi.mock("../../api/admin-hooks", () => ({ useUpdateSite: () => ({ mutate, isPending: false }) }));
vi.mock("../../api/hooks", () => ({ useSite: () => query }));
vi.mock("../../components/ui/toast", () => ({ useToast: () => ({ toast: vi.fn() }) }));

const page = () => render(<MemoryRouter><AdminSitePage /></MemoryRouter>);

beforeEach(() => {
  mutate.mockClear();
  query.data = {
    name: "", logo: "", accent_color: "", default_theme: "system", home_content: "", footer_text: "",
    registration_open: true, team_max_size: 4,
  };
});

describe("AdminSitePage", () => {
  it("sends only the fields that were edited", () => {
    page();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    fireEvent.change(screen.getByLabelText("Site name"), { target: { value: "Acme CTF" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(mutate.mock.calls[0]?.[0]).toEqual({ name: "Acme CTF" });
  });

  it("does not show an editable form when the settings failed to load", () => {
    query.data = undefined;
    page();
    expect(screen.queryByLabelText("Site name")).not.toBeInTheDocument();
    expect(screen.getByText(/could not be loaded/)).toBeInTheDocument();
  });
});
