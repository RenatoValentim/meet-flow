import { IonApp, IonPage, IonRouterOutlet } from "@ionic/react";
import { IonReactRouter } from "@ionic/react-router";
import type { ReactNode } from "react";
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

/**
 * Gives a route the one page container Ionic animates. What a screen shows while it loads, fails, or is ready
 * changes inside it: a container replaced during the animation would stay invisible.
 */
const framed = (screen: ReactNode) => <IonPage>{screen}</IonPage>;

export function App() {
  return (
    <IonApp>
      <ResumeUploads />
      <IonReactRouter>
        <IonRouterOutlet>
          <Route path="/login" element={framed(<LoginPage />)} />
          <Route path="/install" element={framed(<InstallPage />)} />
          <Route path="/password-recovery" element={framed(<RecoveryRequestPage />)} />
          <Route path="/password-recovery/:token" element={framed(<RecoveryLinkPage />)} />
          <Route path="/invitations/:token" element={framed(<InvitationPage />)} />
          <Route
            path={organizationPath}
            element={framed(
              <RequireSession path={organizationPath} needsActiveOrganization={false}>
                <OrganizationChoicePage />
              </RequireSession>,
            )}
          />
          <Route
            path="/"
            element={framed(
              <RequireSession path="/">
                <HomePage />
              </RequireSession>,
            )}
          />
          <Route
            path="/meetings/new"
            element={framed(
              <RequireSession path="/meetings/new">
                <NewMeetingPage />
              </RequireSession>,
            )}
          />
          <Route
            path="/meetings/:meetingId"
            element={framed(
              <RequireSession path="/meetings/:meetingId">
                <MeetingPage />
              </RequireSession>,
            )}
          />
          <Route path="*" element={<Navigate to="/" replace />} />
        </IonRouterOutlet>
      </IonReactRouter>
    </IonApp>
  );
}
