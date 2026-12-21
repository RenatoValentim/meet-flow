import { IonApp, IonRouterOutlet } from "@ionic/react";
import { IonReactRouter } from "@ionic/react-router";
import { Navigate, Route } from "react-router-dom";
import { organizationPath, RequireSession } from "./auth/RequireSession.tsx";
import { HomePage } from "./pages/HomePage.tsx";
import { InstallPage } from "./pages/InstallPage.tsx";
import { InvitationPage } from "./pages/InvitationPage.tsx";
import { LoginPage } from "./pages/LoginPage.tsx";
import { RecoveryLinkPage } from "./pages/RecoveryLinkPage.tsx";
import { RecoveryRequestPage } from "./pages/RecoveryRequestPage.tsx";
import { OrganizationChoicePage } from "./pages/OrganizationChoicePage.tsx";
import { MeetingPage } from "./pages/MeetingPage.tsx";
import { NewMeetingPage } from "./pages/NewMeetingPage.tsx";
import { ResumeUploads } from "./recording/ResumeUploads.tsx";

export function App() {
  return (
    <IonApp>
      <ResumeUploads />
      <IonReactRouter>
        <IonRouterOutlet>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/install" element={<InstallPage />} />
          <Route path="/password-recovery" element={<RecoveryRequestPage />} />
          <Route path="/password-recovery/:token" element={<RecoveryLinkPage />} />
          <Route path="/invitations/:token" element={<InvitationPage />} />
          <Route
            path={organizationPath}
            element={
              <RequireSession path={organizationPath} needsActiveOrganization={false}>
                <OrganizationChoicePage />
              </RequireSession>
            }
          />
          <Route
            path="/"
            element={
              <RequireSession path="/">
                <HomePage />
              </RequireSession>
            }
          />
          <Route
            path="/meetings/new"
            element={
              <RequireSession path="/meetings/new">
                <NewMeetingPage />
              </RequireSession>
            }
          />
          <Route
            path="/meetings/:meetingId"
            element={
              <RequireSession path="/meetings/:meetingId">
                <MeetingPage />
              </RequireSession>
            }
          />
          <Route path="*" element={<Navigate to="/" replace />} />
        </IonRouterOutlet>
      </IonReactRouter>
    </IonApp>
  );
}
