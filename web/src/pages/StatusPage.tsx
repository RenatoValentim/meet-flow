import { IonButton, IonContent, IonPage, IonSpinner } from "@ionic/react";
import { messages } from "../messages.ts";

export function LoadingPage() {
  return (
    <IonPage>
      <IonContent className="ion-padding">
        <div className="ion-text-center ion-padding" role="status" aria-label={messages.loading}>
          <IonSpinner />
        </div>
      </IonContent>
    </IonPage>
  );
}

export function FailurePage({ text, onRetry }: { text: string; onRetry: () => void }) {
  return (
    <IonPage>
      <IonContent className="ion-padding">
        <div className="page-narrow ion-padding">
          <p role="alert" className="form-error">
            {text}
          </p>
          <IonButton expand="block" onClick={onRetry}>
            {messages.retry}
          </IonButton>
        </div>
      </IonContent>
    </IonPage>
  );
}
