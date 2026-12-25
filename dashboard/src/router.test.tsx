import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router-dom";
import { routes } from "./router";

const shell = { crash: false };

vi.mock("./api/hooks", async (original) => ({
  ...(await original<object>()),
  useMe: () => ({ data: null }),
  useEvent: () => ({ data: undefined }),
  useSite: () => ({ data: undefined }),
  useLogout: () => ({ mutate: vi.fn() }),
}));
vi.mock("./lib/theme", () => ({
  useTheme: () => {
    if (shell.crash) throw new Error("shell secret detail");
    return { theme: "dark", toggle: vi.fn() };
  },
}));
vi.mock("./pages/LandingPage", () => ({
  LandingPage: () => { throw new Error("page secret detail"); },
}));
vi.mock("./pages/ScoreboardPage", () => ({ ScoreboardPage: () => <p>scores</p> }));

const open = () => render(<RouterProvider router={createMemoryRouter(routes, { initialEntries: ["/"] })} />);

describe("a crashing page", () => {
  beforeEach(() => { vi.spyOn(console, "error").mockImplementation(() => undefined); });
  afterEach(() => { shell.crash = false; vi.restoreAllMocks(); });

  it("shows the error page, keeps the menu, and recovers on navigation", async () => {
    open();
    expect(screen.getByRole("heading", { name: "Something went wrong" })).toBeInTheDocument();
    expect(screen.queryByText(/secret detail/)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("link", { name: "Scoreboard" }));
    expect(await screen.findByText("scores")).toBeInTheDocument();
    expect(screen.queryByText("Something went wrong")).not.toBeInTheDocument();
  });

  it("still shows the error page when the menu itself crashes", () => {
    shell.crash = true;
    open();
    expect(screen.getByRole("heading", { name: "Something went wrong" })).toBeInTheDocument();
    expect(screen.queryByText(/secret detail/)).not.toBeInTheDocument();
  });
});
