import { IonButton } from "@ionic/react";
import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { messages } from "../messages.ts";
import { currentDeviceNeedsIosInstall } from "./iosInstall.ts";

export const installPath = "/install";
const dismissedKey = "meet-flow.install-banner-dismissed";

/** Shows the iOS install invitation on an iPhone browser tab until the User dismisses it; the page stays reachable from the menu. */
export function InstallBanner() {
  const navigate = useNavigate();
  const [dismissed, setDismissed] = useState(() => localStorage.getItem(dismissedKey) === "yes");
  if (dismissed || !currentDeviceNeedsIosInstall()) {
    return null;
  }
  const dismiss = (): void => {
    localStorage.setItem(dismissedKey, "yes");
    setDismissed(true);
  };
  return (
    <section aria-label={messages.install.title} className="form-warning">
      <p>{messages.install.banner}</p>
      <IonButton size="small" onClick={() => void navigate(installPath)}>
        {messages.install.open}
      </IonButton>
      <IonButton size="small" fill="clear" onClick={dismiss}>
        {messages.install.dismiss}
      </IonButton>
    </section>
  );
}
