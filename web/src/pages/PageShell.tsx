import { IonButtons, IonContent, IonHeader, IonPage, IonTitle, IonToolbar } from "@ionic/react";
import type { ReactNode } from "react";

interface PageShellProps {
  title: string;
  start?: ReactNode;
  end?: ReactNode;
  children: ReactNode;
}

/** The frame every screen shares: a toolbar with the title and optional buttons, and a narrow padded column. */
export function PageShell({ title, start, end, children }: PageShellProps) {
  return (
    <IonPage>
      <IonHeader>
        <IonToolbar>
          {start !== undefined && <IonButtons slot="start">{start}</IonButtons>}
          <IonTitle>{title}</IonTitle>
          {end !== undefined && <IonButtons slot="end">{end}</IonButtons>}
        </IonToolbar>
      </IonHeader>
      <IonContent className="ion-padding">
        <div className="page-narrow">{children}</div>
      </IonContent>
    </IonPage>
  );
}
