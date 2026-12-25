const storageKey = "meet-flow.theme";
const darkPaletteClass = "ion-palette-dark";
const deviceIsDark = "(prefers-color-scheme: dark)";

export const themeChoices = ["automatic", "light", "dark"] as const;
export type ThemeChoice = (typeof themeChoices)[number];

/** The theme the User chose on this device, or automatic when there is no valid choice. */
export function storedThemeChoice(): ThemeChoice {
  const stored = localStorage.getItem(storageKey);
  return themeChoices.find((choice) => choice === stored) ?? "automatic";
}

function applyTheme(): void {
  const choice = storedThemeChoice();
  const dark = choice === "automatic" ? window.matchMedia(deviceIsDark).matches : choice === "dark";
  document.documentElement.classList.toggle(darkPaletteClass, dark);
  document.documentElement.style.colorScheme = dark ? "dark" : "light";
}

/** Keeps the choice on this device and shows it at once. */
export function chooseTheme(choice: ThemeChoice): void {
  localStorage.setItem(storageKey, choice);
  applyTheme();
}

/** Shows the chosen theme and, while the choice is automatic, follows the device. Call once, before the first render. */
export function startTheme(): void {
  applyTheme();
  window.matchMedia(deviceIsDark).addEventListener("change", applyTheme);
}
