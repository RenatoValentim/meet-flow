import { IonButton, IonContent, IonHeader, IonInput, IonItem, IonList, IonPage, IonTitle, IonToolbar } from "@ionic/react";
import { useState, type SubmitEventHandler } from "react";
import { useRequestRecovery } from "../recovery/useRequestRecovery.ts";
import { messages } from "../messages.ts";

export function RecoveryRequestPage() {
  const recovery = useRequestRecovery();
  const [email, setEmail] = useState("");
  const [formError, setFormError] = useState<string | null>(null);
  const text = messages.recovery;
  const shownError = formError ?? recovery.error;

  const submit: SubmitEventHandler<HTMLFormElement> = (event) => {
    event.preventDefault();
    if (email.trim() === "") {
      setFormError(messages.login.emailRequired);
    } else {
      setFormError(null);
      void recovery.request(email.trim());
    }
  };

  return (
    <IonPage>
      <IonHeader>
        <IonToolbar>
          <IonTitle>{text.requestTitle}</IonTitle>
        </IonToolbar>
      </IonHeader>
      <IonContent className="ion-padding">
        <div className="page-narrow">
          {recovery.sentTo === null ? (
            <form onSubmit={submit} noValidate>
              <p>{text.requestHint}</p>
              <IonList inset>
                <IonItem>
                  <IonInput
                    label={messages.login.email}
                    labelPlacement="stacked"
                    type="email"
                    name="email"
                    autocomplete="username"
                    inputmode="email"
                    value={email}
                    onIonInput={(event) => setEmail(event.detail.value ?? "")}
                  />
                </IonItem>
              </IonList>
              {shownError !== null && (
                <p role="alert" className="form-error">
                  {shownError}
                </p>
              )}
              <IonButton type="submit" expand="block" disabled={recovery.pending}>
                {text.send}
              </IonButton>
              <IonButton expand="block" fill="clear" routerLink="/login">
                {text.backToLogin}
              </IonButton>
            </form>
          ) : (
            <div role="status">
              <h2>{text.sentTitle}</h2>
              <p>{text.sentBody(recovery.sentTo)}</p>
              <IonButton expand="block" fill="outline" onClick={recovery.reset}>
                {text.sendAgain}
              </IonButton>
              <IonButton expand="block" fill="clear" routerLink="/login">
                {text.backToLogin}
              </IonButton>
            </div>
          )}
        </div>
      </IonContent>
    </IonPage>
  );
}
