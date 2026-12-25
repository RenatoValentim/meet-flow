import { formatDate } from "../meetings/meetingText.ts";
import { messages } from "../messages.ts";
import type { Transcript } from "./transcriptApi.ts";

const text = messages.transcript;

interface ReviewNoteProps {
  transcript: Pick<Transcript, "review" | "needs_new_review" | "can_correct">;
  timeZone: string;
}

/** How far a reader can rely on the text: who reviewed it and when, or that it still needs a review. */
export function ReviewNote({ transcript: { review, needs_new_review, can_correct }, timeZone }: ReviewNoteProps) {
  if (review !== undefined) {
    const by = review.by === undefined ? "" : ` ${text.reviewedBy} ${review.by}`;
    return (
      <p className="form-success" role="note" aria-live="polite">
        {`${text.reviewed}${by} ${text.reviewedAt} ${formatDate(review.at, timeZone)}.`}
        {can_correct && ` ${text.changesRemoveReview}`}
      </p>
    );
  }
  return (
    <p className="form-warning" role="note" aria-live="polite">
      {needs_new_review ? text.needsNewReview : text.notReviewed}
      {can_correct && ` ${text.reviewAtTheEnd}`}
    </p>
  );
}
