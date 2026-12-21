import { IonBackButton, IonButtons, IonContent, IonHeader, IonPage, IonTitle, IonToolbar } from "@ionic/react";
import { messages } from "../messages.ts";

export function InstallPage() {
  const text = messages.install;
  return (
    <IonPage>
      <IonHeader>
        <IonToolbar>
          <IonButtons slot="start">
            <IonBackButton defaultHref="/" text={text.back} />
          </IonButtons>
          <IonTitle>{text.title}</IonTitle>
        </IonToolbar>
      </IonHeader>
      <IonContent className="ion-padding">
        <div className="page-narrow">
          <h1>{text.title}</h1>
          <p>{text.intro}</p>
          <ol>
            {text.steps.map((step) => (
              <li key={step}>{step}</li>
            ))}
          </ol>
          <p>{text.requirement}</p>
        </div>
      </IonContent>
    </IonPage>
  );
}
