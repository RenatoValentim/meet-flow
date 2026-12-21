import { IonApp, IonRouterOutlet } from "@ionic/react";
import { IonReactRouter } from "@ionic/react-router";
import { Navigate, Route } from "react-router-dom";
import { organizationPath, RequireSession } from "./auth/RequireSession.tsx";
import { HomePage } from "./pages/HomePage.tsx";
import { LoginPage } from "./pages/LoginPage.tsx";
import { RecoveryLinkPage } from "./pages/RecoveryLinkPage.tsx";
import { RecoveryRequestPage } from "./pages/RecoveryRequestPage.tsx";
import { OrganizationChoicePage } from "./pages/OrganizationChoicePage.tsx";

export function App() {
  return (
    <IonApp>
      <IonReactRouter>
        <IonRouterOutlet>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/password-recovery" element={<RecoveryRequestPage />} />
          <Route path="/password-recovery/:token" element={<RecoveryLinkPage />} />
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
          <Route path="*" element={<Navigate to="/" replace />} />
        </IonRouterOutlet>
      </IonReactRouter>
    </IonApp>
  );
}
