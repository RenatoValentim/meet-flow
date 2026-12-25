import {
  IonAlert,
  IonButton,
  IonIcon,
  IonItem,
  IonLabel,
  IonList,
} from "@ionic/react";
import { logOutOutline, phonePortraitOutline, swapHorizontalOutline } from "ionicons/icons";
import { useNavigate } from "react-router-dom";
import { organizationPath } from "../auth/RequireSession.tsx";
import { useSession } from "../auth/useSession.ts";
import { useSignOutFlow } from "../auth/useSignOutFlow.ts";
import { InstallBanner, installPath } from "../install/InstallBanner.tsx";
import { currentDeviceNeedsIosInstall } from "../install/iosInstall.ts";
import { MeetingList } from "../meetings/MeetingList.tsx";
import { describeCode, messages, uploadProgress } from "../messages.ts";
import { ThemeItem } from "../theme/ThemeItem.tsx";
import { PageShell } from "./PageShell.tsx";

export function HomePage() {
  const session = useSession();
  const navigate = useNavigate();
  const { stage, uploads, request, sendFirst, cancel, dismissed, signOut, error, pending } = useSignOutFlow();
  const text = messages.home;

  const organizations = session.data?.organizations ?? [];
  const active = organizations.find((organization) => organization.id === session.data?.active_organization_id);

  return (
    <PageShell
      title={text.title}
      end={
        <>
          {currentDeviceNeedsIosInstall() && (
            <IonButton onClick={() => void navigate(installPath)} aria-label={messages.install.menu}>
              <IonIcon slot="icon-only" icon={phonePortraitOutline} />
            </IonButton>
          )}
          <IonButton onClick={request} disabled={pending} aria-label={messages.signOut.action}>
            <IonIcon slot="icon-only" icon={logOutOutline} />
          </IonButton>
        </>
      }
    >
      <InstallBanner />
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
        <ThemeItem />
      </IonList>
      {active !== undefined && <MeetingList organizationId={active.id} />}
      {error !== null && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
      {stage === "sending" && (
        <section aria-label={messages.signOut.audioWaitingTitle}>
          <p role="status">{`${messages.signOut.sendingBeforeLeaving} ${uploadProgress(uploads.total - uploads.waiting, uploads.total)}`}</p>
          {uploads.retrying && (
            <p role="status" className="form-warning">
              {messages.recording.uploadOffline}
            </p>
          )}
          {uploads.blocked !== null && (
            <p role="alert" className="form-error">
              {`${messages.recording.uploadBlocked} ${describeCode(uploads.blocked)}`}
            </p>
          )}
          <IonButton expand="block" fill="outline" onClick={cancel}>
            {messages.signOut.stopWaiting}
          </IonButton>
          <IonButton expand="block" color="danger" onClick={() => void signOut()}>
            {messages.signOut.leaveAnyway}
          </IonButton>
        </section>
      )}
      <IonAlert
        isOpen={stage === "confirming"}
        header={messages.signOut.confirmTitle}
        message={messages.signOut.confirmBody}
        onDidDismiss={dismissed}
        buttons={[
          { text: messages.signOut.cancel, role: "cancel" },
          { text: messages.signOut.confirm, role: "destructive", handler: () => void signOut() },
        ]}
      />
      <IonAlert
        isOpen={stage === "warning"}
        header={messages.signOut.audioWaitingTitle}
        message={messages.signOut.audioWaitingBody}
        onDidDismiss={dismissed}
        buttons={[
          { text: messages.signOut.sendFirst, handler: sendFirst },
          { text: messages.signOut.leaveAnyway, role: "destructive", handler: () => void signOut() },
          { text: messages.signOut.cancel, role: "cancel" },
        ]}
      />
    </PageShell>
  );
}
