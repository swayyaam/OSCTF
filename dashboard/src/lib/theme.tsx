import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { useSite } from "../api/hooks";

type Theme = "light" | "dark";

interface ThemeContext {
  theme: Theme;
  toggle: () => void;
}

const Ctx = createContext<ThemeContext | null>(null);

function storedTheme(): Theme | null {
  const stored = localStorage.getItem("osctf-theme");
  return stored === "light" || stored === "dark" ? stored : null;
}

function deviceTheme(): Theme {
  return window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  // The visitor's own choice wins; otherwise the site default, then the device setting.
  const [chosen, setChosen] = useState<Theme | null>(storedTheme);
  const { data: site } = useSite();
  const siteTheme = site && site.default_theme !== "system" ? site.default_theme : null;
  const theme = chosen ?? siteTheme ?? deviceTheme();

  useEffect(() => {
    document.documentElement.classList.toggle("dark", theme === "dark");
  }, [theme]);

  const toggle = () => {
    const next = theme === "dark" ? "light" : "dark";
    localStorage.setItem("osctf-theme", next);
    setChosen(next);
  };

  return <Ctx.Provider value={{ theme, toggle }}>{children}</Ctx.Provider>;
}

// eslint-disable-next-line react-refresh/only-export-components
export function useTheme(): ThemeContext {
  const ctx = useContext(Ctx);
  if (!ctx) throw new Error("useTheme must be used within ThemeProvider");
  return ctx;
}
