import { IonButton, IonContent, IonHeader, IonInput, IonItem, IonList, IonPage, IonTitle, IonToolbar } from "@ionic/react";
import { useState, type SubmitEventHandler } from "react";
import { Navigate, useMatch, useSearchParams } from "react-router-dom";
import { loginPath, safeReturnPath } from "../auth/returnPath.ts";
import { useLogin } from "../auth/useLogin.ts";
import { useSession } from "../auth/useSession.ts";
import { InstallBanner } from "../install/InstallBanner.tsx";
import { messages } from "../messages.ts";

const codeLength = 6;

export function LoginPage() {
  const session = useSession();
  const [params] = useSearchParams();
  const onScreen = useMatch(loginPath) !== null;
  const login = useLogin();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [formError, setFormError] = useState<string | null>(null);

  if (onScreen && session.data) {
    return <Navigate to={safeReturnPath(params.get("next"))} replace />;
  }

  const shownError = formError ?? login.error;
  const text = messages.login;

  const submitCredentials: SubmitEventHandler<HTMLFormElement> = (event) => {
    event.preventDefault();
    if (email.trim() === "") {
      setFormError(text.emailRequired);
    } else if (password === "") {
      setFormError(text.passwordRequired);
    } else {
      setFormError(null);
      void login.submitCredentials(email.trim(), password);
    }
  };

  const submitCode: SubmitEventHandler<HTMLFormElement> = (event) => {
    event.preventDefault();
    const digits = code.replace(/\s/g, "");
    if (digits.length !== codeLength) {
      setFormError(text.codeRequired);
    } else {
      setFormError(null);
      void login.submitCode(digits);
    }
  };

  const goBack = () => {
    setFormError(null);
    setCode("");
    login.back();
  };

  return (
    <IonPage>
      <IonHeader>
        <IonToolbar>
          <IonTitle>{text.title}</IonTitle>
        </IonToolbar>
      </IonHeader>
      <IonContent className="ion-padding">
        <div className="page-narrow">
          <InstallBanner />
          {login.step.name === "credentials" ? (
            <form onSubmit={submitCredentials} noValidate>
              <p>{text.credentialsHint}</p>
              <IonList inset>
                <IonItem>
                  <IonInput
                    label={text.email}
                    labelPlacement="stacked"
                    type="email"
                    name="email"
                    autocomplete="username"
                    inputmode="email"
                    value={email}
                    onIonInput={(event) => setEmail(event.detail.value ?? "")}
                  />
                </IonItem>
                <IonItem>
                  <IonInput
                    label={text.password}
                    labelPlacement="stacked"
                    type="password"
                    name="password"
                    autocomplete="current-password"
                    value={password}
                    onIonInput={(event) => setPassword(event.detail.value ?? "")}
                  />
                </IonItem>
              </IonList>
              {shownError !== null && (
                <p role="alert" className="form-error">
                  {shownError}
                </p>
              )}
              <IonButton type="submit" expand="block" disabled={login.pending}>
                {text.continue}
              </IonButton>
              <IonButton expand="block" fill="clear" routerLink="/password-recovery">
                {text.forgotPassword}
              </IonButton>
            </form>
          ) : (
            <form onSubmit={submitCode} noValidate>
              <p>{login.step.factor === "email_code" ? text.emailCodeHint : text.authenticatorHint}</p>
              <IonList inset>
                <IonItem>
                  <IonInput
                    label={text.code}
                    labelPlacement="stacked"
                    type="text"
                    name="code"
                    inputmode="numeric"
                    autocomplete="one-time-code"
                    maxlength={codeLength}
                    value={code}
                    onIonInput={(event) => setCode(event.detail.value ?? "")}
                  />
                </IonItem>
              </IonList>
              {shownError !== null && (
                <p role="alert" className="form-error">
                  {shownError}
                </p>
              )}
              <IonButton type="submit" expand="block" disabled={login.pending}>
                {text.confirm}
              </IonButton>
              <IonButton type="button" expand="block" fill="clear" onClick={goBack}>
                {text.back}
              </IonButton>
            </form>
          )}
        </div>
      </IonContent>
    </IonPage>
  );
}
