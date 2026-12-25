import { IonIcon, IonItem, IonSelect, IonSelectOption } from "@ionic/react";
import { contrastOutline } from "ionicons/icons";
import { useState } from "react";
import { messages } from "../messages.ts";
import { chooseTheme, storedThemeChoice, themeChoices } from "./theme.ts";

/** A list row where the User chooses the light, dark, or automatic theme for this device. */
export function ThemeItem() {
  const [chosen, setChosen] = useState(storedThemeChoice);
  const text = messages.theme;
  const choose = (value: string): void => {
    const choice = themeChoices.find((known) => known === value);
    if (choice !== undefined) {
      chooseTheme(choice);
      setChosen(choice);
    }
  };
  return (
    <IonItem>
      <IonIcon slot="start" icon={contrastOutline} aria-hidden="true" />
      <IonSelect
        label={text.label}
        interface="action-sheet"
        interfaceOptions={{ header: text.label }}
        cancelText={text.cancel}
        value={chosen}
        onIonChange={(event) => choose(String(event.detail.value))}
      >
        {themeChoices.map((choice) => (
          <IonSelectOption key={choice} value={choice}>
            {text.choices[choice]}
          </IonSelectOption>
        ))}
      </IonSelect>
    </IonItem>
  );
}
