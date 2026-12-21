import {
  IonAlert,
  IonButton,
  IonButtons,
  IonContent,
  IonHeader,
  IonIcon,
  IonItem,
  IonLabel,
  IonList,
  IonPage,
  IonTitle,
  IonToolbar,
} from "@ionic/react";
import { logOutOutline, swapHorizontalOutline } from "ionicons/icons";
import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { organizationPath } from "../auth/RequireSession.tsx";
import { useSession, useSignOut } from "../auth/useSession.ts";
import { MeetingList } from "../meetings/MeetingList.tsx";
import { messages } from "../messages.ts";

export function HomePage() {
  const session = useSession();
  const navigate = useNavigate();
  const { signOut, error, pending } = useSignOut();
  const [confirming, setConfirming] = useState(false);
  const text = messages.home;

  const organizations = session.data?.organizations ?? [];
  const active = organizations.find((organization) => organization.id === session.data?.active_organization_id);

  return (
    <IonPage>
      <IonHeader>
        <IonToolbar>
          <IonTitle>{text.title}</IonTitle>
          <IonButtons slot="end">
            <IonButton onClick={() => setConfirming(true)} disabled={pending} aria-label={messages.signOut.action}>
              <IonIcon slot="icon-only" icon={logOutOutline} />
            </IonButton>
          </IonButtons>
        </IonToolbar>
      </IonHeader>
      <IonContent className="ion-padding">
        <div className="page-narrow">
          <IonList inset>
            <IonItem>
              <IonLabel>
                <p>{text.organization}</p>
                <h2>{active?.name ?? text.noOrganization}</h2>
              </IonLabel>
            </IonItem>
            {organizations.length > 1 && (
              <IonItem button detail onClick={() => void navigate(organizationPath)}>
                <IonIcon slot="start" icon={swapHorizontalOutline} />
                <IonLabel>{text.changeOrganization}</IonLabel>
              </IonItem>
            )}
          </IonList>
          {active !== undefined && <MeetingList organizationId={active.id} />}
          {error !== null && (
            <p role="alert" className="form-error">
              {error}
            </p>
          )}
        </div>
        <IonAlert
          isOpen={confirming}
          header={messages.signOut.confirmTitle}
          message={messages.signOut.confirmBody}
          onDidDismiss={() => setConfirming(false)}
          buttons={[
            { text: messages.signOut.cancel, role: "cancel" },
            { text: messages.signOut.confirm, role: "destructive", handler: () => void signOut() },
          ]}
        />
      </IonContent>
    </IonPage>
  );
}
