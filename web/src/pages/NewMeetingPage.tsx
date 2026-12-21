import {
  IonButton,
  IonButtons,
  IonContent,
  IonHeader,
  IonInput,
  IonItem,
  IonList,
  IonPage,
  IonSelect,
  IonSelectOption,
  IonSpinner,
  IonTitle,
  IonToolbar,
} from "@ionic/react";
import { useState, type SubmitEventHandler } from "react";
import { useNavigate } from "react-router-dom";
import { useSession } from "../auth/useSession.ts";
import { departmentsThatCanCreate } from "../meetings/meetingsApi.ts";
import { meetingPath } from "../meetings/MeetingList.tsx";
import { useCreateMeeting, useProfile } from "../meetings/useMeetings.ts";
import { describeError, messages } from "../messages.ts";
import { FailurePage } from "./StatusPage.tsx";

const maxTitleLength = 200;

function NewMeetingForm({ organizationId }: { organizationId: string }) {
  const profile = useProfile(organizationId);
  const create = useCreateMeeting(organizationId);
  const navigate = useNavigate();
  const [title, setTitle] = useState("");
  const [chosen, setChosen] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const text = messages.meetings;

  if (profile.isError) {
    return <FailurePage text={describeError(profile.error)} onRetry={() => void profile.refetch()} />;
  }
  if (profile.data === undefined) {
    return (
      <div className="ion-text-center ion-padding" role="status" aria-label={messages.loading}>
        <IonSpinner />
      </div>
    );
  }

  const departments = departmentsThatCanCreate(profile.data);
  if (departments.length === 0) {
    return (
      <p role="alert" className="form-error">
        {text.noDepartment}
      </p>
    );
  }
  const departmentId = chosen ?? (departments.length === 1 ? (departments[0]?.id ?? null) : null);

  const submit: SubmitEventHandler<HTMLFormElement> = (event) => {
    event.preventDefault();
    const trimmed = title.trim();
    if (trimmed === "") {
      setFormError(text.titleRequired);
    } else if (trimmed.length > maxTitleLength) {
      setFormError(text.titleTooLong);
    } else if (departmentId === null) {
      setFormError(text.departmentRequired);
    } else {
      setFormError(null);
      create.mutate(
        { departmentId, title: trimmed },
        { onSuccess: (meeting) => void navigate(meetingPath(meeting.id), { replace: true }) },
      );
    }
  };

  const shownError = formError ?? (create.isError ? describeError(create.error) : null);

  return (
    <form onSubmit={submit} noValidate>
      <p>{text.requirements}</p>
      <IonList inset>
        <IonItem>
          <IonInput
            label={text.titleLabel}
            labelPlacement="stacked"
            name="title"
            maxlength={maxTitleLength}
            value={title}
            onIonInput={(event) => setTitle(event.detail.value ?? "")}
          />
        </IonItem>
        {departments.length > 1 && (
          <IonItem>
            <IonSelect
              label={text.departmentLabel}
              labelPlacement="stacked"
              interface="action-sheet"
              value={departmentId}
              onIonChange={(event) => setChosen(String(event.detail.value))}
            >
              {departments.map((department) => (
                <IonSelectOption key={department.id} value={department.id}>
                  {department.name}
                </IonSelectOption>
              ))}
            </IonSelect>
          </IonItem>
        )}
      </IonList>
      {shownError !== null && (
        <p role="alert" className="form-error">
          {shownError}
        </p>
      )}
      <IonButton type="submit" expand="block" disabled={create.isPending}>
        {text.submit}
      </IonButton>
    </form>
  );
}

export function NewMeetingPage() {
  const session = useSession();
  const navigate = useNavigate();
  const organizationId = session.data?.active_organization_id;
  const text = messages.meetings;

  return (
    <IonPage>
      <IonHeader>
        <IonToolbar>
          <IonButtons slot="start">
            <IonButton onClick={() => void navigate(-1)}>{text.cancel}</IonButton>
          </IonButtons>
          <IonTitle>{text.newTitle}</IonTitle>
        </IonToolbar>
      </IonHeader>
      <IonContent className="ion-padding">
        <div className="page-narrow">
          {organizationId === undefined ? (
            <p role="alert" className="form-error">
              {messages.home.noOrganization}
            </p>
          ) : (
            <NewMeetingForm organizationId={organizationId} />
          )}
        </div>
      </IonContent>
    </IonPage>
  );
}
