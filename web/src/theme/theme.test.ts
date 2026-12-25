import { beforeEach, describe, expect, it, vi } from "vitest";
import { chooseTheme, startTheme, storedThemeChoice } from "./theme.ts";

const darkClass = "ion-palette-dark";
const isDark = (): boolean => document.documentElement.classList.contains(darkClass);

function deviceIn(initial: "light" | "dark") {
  const query = Object.assign(new EventTarget(), { matches: initial === "dark" });
  vi.stubGlobal("matchMedia", () => query);
  return {
    switchTo: (scheme: "light" | "dark"): void => {
      query.matches = scheme === "dark";
      query.dispatchEvent(new Event("change"));
    },
  };
}

beforeEach(() => {
  localStorage.clear();
  document.documentElement.removeAttribute("class");
});

describe("theme", () => {
  it("follows the device until the User chooses", () => {
    const device = deviceIn("dark");
    startTheme();
    expect(storedThemeChoice()).toBe("automatic");
    expect(isDark()).toBe(true);

    device.switchTo("light");
    expect(isDark()).toBe(false);
  });

  it("keeps the chosen theme when the device changes and when the app opens again", () => {
    const device = deviceIn("dark");
    startTheme();
    chooseTheme("light");
    expect(isDark()).toBe(false);

    device.switchTo("light");
    device.switchTo("dark");
    expect(isDark()).toBe(false);

    document.documentElement.classList.add(darkClass);
    startTheme();
    expect(storedThemeChoice()).toBe("light");
    expect(isDark()).toBe(false);
  });

  it("follows the device again after choosing automatic", () => {
    deviceIn("light");
    startTheme();
    chooseTheme("dark");
    expect(isDark()).toBe(true);

    chooseTheme("automatic");
    expect(isDark()).toBe(false);
  });

  it("tells the browser which colors to use for its own controls", () => {
    deviceIn("light");
    startTheme();
    chooseTheme("dark");
    expect(document.documentElement.style.colorScheme).toBe("dark");

    chooseTheme("light");
    expect(document.documentElement.style.colorScheme).toBe("light");
  });

  it("follows the device when the stored choice is not one it knows", () => {
    deviceIn("dark");
    localStorage.setItem("meet-flow.theme", "purple");
    startTheme();
    expect(storedThemeChoice()).toBe("automatic");
    expect(isDark()).toBe(true);
  });
});
