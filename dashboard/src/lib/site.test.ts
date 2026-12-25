import { afterEach, describe, expect, it } from "vitest";
import { applyBranding, readableOn, readLogo } from "./site";

const accent = () => document.documentElement.style.getPropertyValue("--primary");

afterEach(() => { applyBranding({ name: "", accent_color: "" }); });

describe("site branding", () => {
  it("applies the name and accent, and restores the defaults when blank", () => {
    applyBranding({ name: "Acme CTF", accent_color: "#ff8800" });
    expect(document.title).toBe("Acme CTF");
    expect(accent()).toBe("#ff8800");

    applyBranding({ name: "", accent_color: "" }, "Spring Event");
    expect(document.title).toBe("Spring Event");
    expect(accent()).toBe("");
  });

  it("keeps button text readable on light and dark accents", () => {
    expect(readableOn("#ffee00")).toBe("#000000");
    expect(readableOn("#1e1b4b")).toBe("#ffffff");
  });

  it("rejects files the server would refuse", async () => {
    await expect(readLogo(new File(["x"], "a.gif", { type: "image/gif" }))).rejects.toThrow(/PNG/);
    const big = new File([new Uint8Array(128 * 1024 + 1)], "a.png", { type: "image/png" });
    await expect(readLogo(big)).rejects.toThrow(/128 KB/);
    await expect(readLogo(new File(["x"], "a.png", { type: "image/png" }))).resolves.toBe("data:image/png;base64,eA==");
  });
});
