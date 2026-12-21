import { IonItem, IonLabel, IonList } from "@ionic/react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { safeReturnPath } from "../auth/returnPath.ts";
import { useChooseOrganization, useSession } from "../auth/useSession.ts";
import { messages } from "../messages.ts";
import { PageShell } from "./PageShell.tsx";

export function OrganizationChoicePage() {
  const session = useSession();
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const { choose, error, pending } = useChooseOrganization();
  const text = messages.organizationChoice;

  const organizations = session.data?.organizations ?? [];

  const pick = (organizationId: string) => {
    void choose(organizationId).then((accepted) => {
      if (accepted) {
        void navigate(safeReturnPath(params.get("next")), { replace: true });
      }
    });
  };

  return (
    <PageShell title={text.title}>
      <p>{text.hint}</p>
      <IonList inset>
        {organizations.map((organization) => (
          <IonItem
            key={organization.id}
            button
            detail
            disabled={pending}
            onClick={() => pick(organization.id)}
          >
            <IonLabel>{organization.name}</IonLabel>
          </IonItem>
        ))}
      </IonList>
      {error !== null && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
        </PageShell>
  );
}
