import { IonBackButton } from "@ionic/react";
import { messages } from "../messages.ts";
import { PageShell } from "./PageShell.tsx";

export function InstallPage() {
  const text = messages.install;
  return (
    <PageShell title={text.title} start={<><IonBackButton defaultHref="/" text={text.back} /></>}>
      <h1>{text.title}</h1>
      <p>{text.intro}</p>
      <ol>
        {text.steps.map((step) => (
          <li key={step}>{step}</li>
        ))}
      </ol>
      <p>{text.requirement}</p>
        </PageShell>
  );
}
