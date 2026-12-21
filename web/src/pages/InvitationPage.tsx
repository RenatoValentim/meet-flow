import { IonButton, IonContent, IonHeader, IonInput, IonItem, IonList, IonPage, IonRadio, IonRadioGroup, IonTitle, IonToolbar } from "@ionic/react";
import { useState, type ReactNode, type SubmitEventHandler } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { ApiError } from "../api/client.ts";
import { describeError, messages } from "../messages.ts";
import type { InvitationView, Profile } from "../invitations/invitationApi.ts";
import { QrCode } from "../invitations/QrCode.tsx";
import { useInvitationAcceptance } from "../invitations/useInvitationAcceptance.ts";
import type { SecondFactor } from "../auth/sessionApi.ts";
import { FailurePage, LoadingPage } from "./StatusPage.tsx";

const codeLength = 6;
const text = messages.invitation;

function Shell({ children }: { children: ReactNode }) {
  return (
    <IonPage>
      <IonHeader>
        <IonToolbar>
          <IonTitle>{text.title}</IonTitle>
        </IonToolbar>
      </IonHeader>
      <IonContent className="ion-padding">
        <div className="page-narrow">{children}</div>
      </IonContent>
    </IonPage>
  );
}

function ErrorLine({ message }: { message: string | null }) {
  return message === null ? null : (
    <p role="alert" className="form-error">
      {message}
    </p>
  );
}

function Summary({ invitation }: { invitation: InvitationView }) {
  const expires = new Date(invitation.expires_at).toLocaleDateString("pt-BR");
  return (
    <IonList inset>
      <IonItem>
        <p>
          {text.organization}: <strong>{invitation.organization_name}</strong>
        </p>
      </IonItem>
      {invitation.department_name !== undefined && (
        <IonItem>
          <p>
            {text.department}: <strong>{invitation.department_name}</strong>
          </p>
        </IonItem>
      )}
      <IonItem>
        <p>
          {text.role}: <strong>{text.roles[invitation.role] ?? invitation.role}</strong>
        </p>
      </IonItem>
      <IonItem>
        <p>
          {text.invitedBy}: <strong>{invitation.invited_by}</strong>
        </p>
      </IonItem>
      <IonItem>
        <p>
          {text.expiresAt}: <strong>{expires}</strong>
        </p>
      </IonItem>
    </IonList>
  );
}

interface CodeFormProps {
  hint: string;
  label: string;
  submit: string;
  error: string | null;
  pending: boolean;
  onSubmit: (code: string) => void;
  extra?: ReactNode;
  above?: ReactNode;
}

function CodeForm({ hint, label, submit, error, pending, onSubmit, extra, above }: CodeFormProps) {
  const [code, setCode] = useState("");
  const [formError, setFormError] = useState<string | null>(null);
  const handle: SubmitEventHandler<HTMLFormElement> = (event) => {
    event.preventDefault();
    const digits = code.replace(/\s/g, "");
    if (digits.length !== codeLength) {
      setFormError(text.codeRequired);
    } else {
      setFormError(null);
      onSubmit(digits);
    }
  };
  return (
    <form onSubmit={handle} noValidate>
      <p>{hint}</p>
      {above}
      <IonList inset>
        <IonItem>
          <IonInput
            label={label}
            labelPlacement="stacked"
            name="code"
            inputmode="numeric"
            autocomplete="one-time-code"
            maxlength={codeLength}
            value={code}
            onIonInput={(event) => setCode(event.detail.value ?? "")}
          />
        </IonItem>
      </IonList>
      <ErrorLine message={formError ?? error} />
      <IonButton type="submit" expand="block" disabled={pending}>
        {submit}
      </IonButton>
      {extra}
    </form>
  );
}

interface ProfileFormProps {
  hasLogin: boolean;
  error: string | null;
  pending: boolean;
  onCreate: (profile: Profile, factor: SecondFactor) => void;
  onJoin: (profile: Profile, code: string) => void;
}

function ProfileForm({ hasLogin, error, pending, onCreate, onJoin }: ProfileFormProps) {
  const [name, setName] = useState("");
  const [jobTitle, setJobTitle] = useState("");
  const [password, setPassword] = useState("");
  const [factor, setFactor] = useState<SecondFactor>("authenticator_app");
  const [code, setCode] = useState("");
  const [formError, setFormError] = useState<string | null>(null);

  const missing = (): string | null => {
    if (name.trim() === "") return text.nameRequired;
    if (jobTitle.trim() === "") return text.jobTitleRequired;
    if (password === "") return text.passwordRequired;
    if (hasLogin && code.replace(/\s/g, "").length !== codeLength) return text.codeRequired;
    return null;
  };

  const handle: SubmitEventHandler<HTMLFormElement> = (event) => {
    event.preventDefault();
    const problem = missing();
    setFormError(problem);
    if (problem !== null) return;
    const profile = { name: name.trim(), jobTitle: jobTitle.trim(), password };
    if (hasLogin) onJoin(profile, code.replace(/\s/g, ""));
    else onCreate(profile, factor);
  };

  return (
    <form onSubmit={handle} noValidate>
      <p>{hasLogin ? text.existingHint : text.profileHint}</p>
      <IonList inset>
        <IonItem>
          <IonInput label={text.name} labelPlacement="stacked" name="name" autocomplete="name" value={name} onIonInput={(e) => setName(e.detail.value ?? "")} />
        </IonItem>
        <IonItem>
          <IonInput label={text.jobTitle} labelPlacement="stacked" name="job-title" autocomplete="organization-title" value={jobTitle} onIonInput={(e) => setJobTitle(e.detail.value ?? "")} />
        </IonItem>
        <IonItem>
          <IonInput
            label={text.password}
            labelPlacement="stacked"
            type="password"
            name="password"
            autocomplete={hasLogin ? "current-password" : "new-password"}
            value={password}
            onIonInput={(e) => setPassword(e.detail.value ?? "")}
          />
        </IonItem>
        {hasLogin && (
          <IonItem>
            <IonInput
              label={text.existingCode}
              labelPlacement="stacked"
              name="code"
              inputmode="numeric"
              autocomplete="one-time-code"
              maxlength={codeLength}
              value={code}
              onIonInput={(e) => setCode(e.detail.value ?? "")}
            />
          </IonItem>
        )}
      </IonList>
      {!hasLogin && (
        <IonRadioGroup value={factor} onIonChange={(e) => setFactor(e.detail.value as SecondFactor)} aria-label={text.factorLabel}>
          <p>{text.factorLabel}</p>
          <IonItem>
            <IonRadio value="authenticator_app">{text.factorAuthenticator}</IonRadio>
          </IonItem>
          <IonItem>
            <IonRadio value="email_code">{text.factorEmail}</IonRadio>
          </IonItem>
        </IonRadioGroup>
      )}
      <ErrorLine message={formError ?? error} />
      <IonButton type="submit" expand="block" disabled={pending}>
        {hasLogin ? text.join : text.createAccount}
      </IonButton>
    </form>
  );
}

export function InvitationPage() {
  const { token = "" } = useParams();
  const navigate = useNavigate();
  const flow = useInvitationAcceptance(token);
  const { invitation, step } = flow;

  if (invitation.isPending) {
    return <LoadingPage />;
  }
  if (invitation.isError) {
    const code = invitation.error instanceof ApiError ? invitation.error.code : "";
    if (code === "invitation_unavailable" || code === "invitation_expired") {
      return (
        <Shell>
          <h2>{text.unavailableTitle}</h2>
          <p role="alert" className="form-error">
            {describeError(invitation.error)}
          </p>
        </Shell>
      );
    }
    return <FailurePage text={describeError(invitation.error)} onRetry={() => void invitation.refetch()} />;
  }

  switch (step.name) {
    case "welcome":
      return (
        <Shell>
          <h2>{text.invitedTo}</h2>
          <Summary invitation={invitation.data} />
          <p>{text.emailStepHint}</p>
          <ErrorLine message={flow.error} />
          <IonButton expand="block" disabled={flow.pending} onClick={() => void flow.sendEmailCode()}>
            {text.sendCode}
          </IonButton>
        </Shell>
      );
    case "email-code":
      return (
        <Shell>
          <CodeForm
            hint={text.codeHint}
            label={text.code}
            submit={text.confirmCode}
            error={flow.error}
            pending={flow.pending}
            onSubmit={(code) => void flow.confirmEmailCode(code)}
            extra={
              <IonButton type="button" expand="block" fill="clear" disabled={flow.pending} onClick={() => void flow.sendEmailCode()}>
                {text.resendCode}
              </IonButton>
            }
          />
        </Shell>
      );
    case "profile":
      return (
        <Shell>
          <ProfileForm
            hasLogin={step.hasLogin}
            error={flow.error}
            pending={flow.pending}
            onCreate={(profile, factor) => void flow.createAccount(profile, factor)}
            onJoin={(profile, code) => void flow.joinWithLogin(profile, code)}
          />
          {flow.error !== null && (
            <IonButton type="button" expand="block" fill="clear" onClick={flow.restart}>
              {text.startOver}
            </IonButton>
          )}
        </Shell>
      );
    case "authenticator":
      return (
        <Shell>
          <CodeForm
            hint={text.authenticatorHint}
            label={text.code}
            submit={text.finish}
            error={flow.error}
            pending={flow.pending}
            onSubmit={(code) => void flow.registerAuthenticator(code)}
            above={
              <>
                <QrCode text={step.uri} label={text.qrLabel} />
                <p>{text.manualKeyHint}</p>
                <p>
                  <code data-testid="manual-key">{step.manualKey}</code>
                </p>
              </>
            }
          />
        </Shell>
      );
    case "done":
      return (
        <Shell>
          <h2>{text.doneTitle}</h2>
          <p>{text.doneBody}</p>
          <IonButton expand="block" onClick={() => void navigate("/login", { replace: true })}>
            {text.goToLogin}
          </IonButton>
        </Shell>
      );
  }
}
