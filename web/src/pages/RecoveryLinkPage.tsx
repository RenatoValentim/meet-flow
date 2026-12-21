import { IonButton, IonContent, IonHeader, IonInput, IonItem, IonList, IonPage, IonRadio, IonRadioGroup, IonTitle, IonToolbar } from "@ionic/react";
import { useState, type ReactNode, type SubmitEventHandler } from "react";
import { useParams } from "react-router-dom";
import type { SecondFactor } from "../auth/sessionApi.ts";
import { useRecovery } from "../recovery/useRecovery.ts";
import { messages } from "../messages.ts";
import { FailurePage, LoadingPage } from "./StatusPage.tsx";

const codeLength = 6;
const minPasswordLength = 8;
const maxPasswordLength = 128;
const text = messages.recovery;

function Shell({ title, children }: { title: string; children: ReactNode }) {
  return (
    <IonPage>
      <IonHeader>
        <IonToolbar>
          <IonTitle>{title}</IonTitle>
        </IonToolbar>
      </IonHeader>
      <IonContent className="ion-padding">
        <div className="page-narrow">{children}</div>
      </IonContent>
    </IonPage>
  );
}

function passwordProblem(password: string): string | null {
  if (password === "") {
    return text.passwordRequired;
  }
  if (password.length < minPasswordLength) {
    return text.passwordTooShort;
  }
  return password.length > maxPasswordLength ? text.passwordTooLong : null;
}

function Problem({ message }: { message: string | null }) {
  return message === null ? null : (
    <p role="alert" className="form-error">
      {message}
    </p>
  );
}

interface FieldProps {
  label: string;
  value: string;
  onChange: (value: string) => void;
}

function PasswordField({ label, value, onChange }: FieldProps) {
  return (
    <IonItem>
      <IonInput
        label={label}
        labelPlacement="stacked"
        type="password"
        name="new-password"
        autocomplete="new-password"
        value={value}
        onIonInput={(event) => onChange(event.detail.value ?? "")}
      />
    </IonItem>
  );
}

function CodeField({ value, onChange }: Omit<FieldProps, "label">) {
  return (
    <IonItem>
      <IonInput
        label={text.code}
        labelPlacement="stacked"
        type="text"
        name="code"
        inputmode="numeric"
        autocomplete="one-time-code"
        maxlength={codeLength}
        value={value}
        onIonInput={(event) => onChange(event.detail.value ?? "")}
      />
    </IonItem>
  );
}

export function RecoveryLinkPage() {
  const { token = "" } = useParams();
  const recovery = useRecovery(token);
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [factor, setFactor] = useState<SecondFactor>("authenticator_app");
  const [formError, setFormError] = useState<string | null>(null);
  const shownError = formError ?? recovery.error;
  const step = recovery.step;

  const withValidPassword = (action: () => void) => {
    const problem = passwordProblem(password);
    setFormError(problem);
    if (problem === null) {
      action();
    }
  };
  const withValidCode = (action: (digits: string) => void) => {
    const digits = code.replace(/\s/g, "");
    setFormError(digits.length === codeLength ? null : text.codeRequired);
    if (digits.length === codeLength) {
      action(digits);
    }
  };

  if (step.name === "loading") {
    return <LoadingPage />;
  }
  if (step.name === "failed") {
    return <FailurePage text={step.message} onRetry={() => void recovery.retry()} />;
  }
  if (step.name === "unavailable") {
    return (
      <Shell title={text.unavailableTitle}>
        <p role="alert" className="form-error">
          {text.unavailableBody}
        </p>
        <IonButton expand="block" routerLink="/password-recovery">
          {text.requestNew}
        </IonButton>
        <IonButton expand="block" fill="clear" routerLink="/login">
          {text.backToLogin}
        </IonButton>
      </Shell>
    );
  }
  if (step.name === "done") {
    return (
      <Shell title={text.doneTitle}>
        <p role="status">{step.replacedFactor ? text.doneFactorBody : text.doneBody}</p>
        <IonButton expand="block" routerLink="/login">
          {text.signIn}
        </IonButton>
      </Shell>
    );
  }
  if (step.name === "enrol") {
    const submit: SubmitEventHandler<HTMLFormElement> = (event) => {
      event.preventDefault();
      withValidCode((digits) => void recovery.confirmFactor(digits));
    };
    return (
      <Shell title={text.enrolTitle}>
        <form onSubmit={submit} noValidate>
          <p>{text.enrolHint}</p>
          <p>
            {text.enrolKey}: <strong data-testid="setup-key">{step.key}</strong>
          </p>
          <IonButton expand="block" fill="outline" href={step.uri}>
            {text.enrolOpen}
          </IonButton>
          <IonList inset>
            <CodeField value={code} onChange={setCode} />
          </IonList>
          <Problem message={shownError} />
          <IonButton type="submit" expand="block" disabled={recovery.pending}>
            {text.confirm}
          </IonButton>
        </form>
      </Shell>
    );
  }
  if (step.name === "lost-factor") {
    const submit: SubmitEventHandler<HTMLFormElement> = (event) => {
      event.preventDefault();
      withValidPassword(() => void recovery.replaceFactor(password, factor));
    };
    return (
      <Shell title={text.lostFactorTitle}>
        <form onSubmit={submit} noValidate>
          <p>{text.lostFactorHint}</p>
          <IonList inset>
            <PasswordField label={text.newPassword} value={password} onChange={setPassword} />
          </IonList>
          <p>{text.passwordRule}</p>
          <IonRadioGroup value={factor} onIonChange={(event) => setFactor(event.detail.value as SecondFactor)}>
            <IonList inset>
              <IonItem>
                <IonRadio value="authenticator_app">{text.factorAuthenticator}</IonRadio>
              </IonItem>
              <IonItem>
                <IonRadio value="email_code">{text.factorEmail}</IonRadio>
              </IonItem>
            </IonList>
          </IonRadioGroup>
          <Problem message={shownError} />
          <IonButton type="submit" expand="block" disabled={recovery.pending}>
            {text.continue}
          </IonButton>
          <IonButton
            type="button"
            expand="block"
            fill="clear"
            onClick={() => {
              setFormError(null);
              recovery.backToForm();
            }}
          >
            {text.back}
          </IonButton>
        </form>
      </Shell>
    );
  }
  const submit: SubmitEventHandler<HTMLFormElement> = (event) => {
    event.preventDefault();
    const problem = passwordProblem(password);
    if (problem !== null) {
      setFormError(problem);
    } else {
      withValidCode((digits) => void recovery.complete(password, digits));
    }
  };
  return (
    <Shell title={text.linkTitle}>
      <form onSubmit={submit} noValidate>
        <p>{step.factor === "email_code" ? text.emailCodeHint : text.authenticatorHint}</p>
        <IonList inset>
          <PasswordField label={text.newPassword} value={password} onChange={setPassword} />
          <CodeField value={code} onChange={setCode} />
        </IonList>
        <p>{text.passwordRule}</p>
        <Problem message={shownError} />
        <IonButton type="submit" expand="block" disabled={recovery.pending}>
          {text.save}
        </IonButton>
        <IonButton type="button" expand="block" fill="clear" onClick={recovery.chooseLostFactor}>
          {text.lostFactor}
        </IonButton>
      </form>
    </Shell>
  );
}
