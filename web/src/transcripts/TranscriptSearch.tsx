import { IonButton, IonIcon } from "@ionic/react";
import { chevronDownOutline, chevronUpOutline } from "ionicons/icons";
import { messages } from "../messages.ts";
import type { useTranscriptSearch } from "./useTranscriptSearch.ts";

const text = messages.transcript;
const enter = "Enter";

function countLabel({ searching, results, current }: ReturnType<typeof useTranscriptSearch>): string {
  if (!searching) {
    return "";
  }
  return current === undefined ? text.noResults : `${text.result} ${results.indexOf(current) + 1} de ${results.length}`;
}

/** The search field of a Transcript, how many results there are, and the buttons that move between them. */
export function TranscriptSearch({ search }: { search: ReturnType<typeof useTranscriptSearch> }) {
  const canMove = search.results.length > 1;
  return (
    <div className="transcript-search" role="search" data-searching={search.searching}>
      <input
        type="search"
        className="text-control"
        aria-label={text.search}
        placeholder={text.search}
        enterKeyHint="search"
        autoComplete="off"
        value={search.words}
        onChange={(event) => search.search(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === enter) {
            search.move(event.shiftKey ? -1 : 1);
          }
        }}
      />
      <div className="transcript-search-results" hidden={!search.searching}>
        <p role="status">{countLabel(search)}</p>
        <IonButton fill="clear" aria-label={text.previousResult} disabled={!canMove} onClick={() => search.move(-1)}>
          <IonIcon slot="icon-only" icon={chevronUpOutline} />
        </IonButton>
        <IonButton fill="clear" aria-label={text.nextResult} disabled={!canMove} onClick={() => search.move(1)}>
          <IonIcon slot="icon-only" icon={chevronDownOutline} />
        </IonButton>
      </div>
    </div>
  );
}
