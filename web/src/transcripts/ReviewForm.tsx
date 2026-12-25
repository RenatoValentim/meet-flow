import { IonButton } from "@ionic/react";
import { describeError, messages } from "../messages.ts";
import type { Transcript } from "./transcriptApi.ts";
import { useReviewTranscript } from "./useTranscript.ts";

const text = messages.transcript;

interface ReviewFormProps {
  organizationId: string;
  meetingId: string;
  transcript: Transcript;
}

/** Marks the text on the screen as reviewed. Voices without a name are pointed out, but do not hold it back. */
export function ReviewForm({ organizationId, meetingId, transcript }: ReviewFormProps) {
  const review = useReviewTranscript(organizationId, meetingId);
  const unnamed = transcript.voices.filter((voice) => voice.name === undefined).map((voice) => `${text.voice} ${voice.voice}`);
  if (transcript.review !== undefined) {
    return null;
  }
  return (
    <section aria-labelledby="review-title">
      <h2 id="review-title">{text.reviewTitle}</h2>
      <p>{text.reviewHint}</p>
      {unnamed.length > 0 && (
        <p className="form-warning" role="note">
          {`${text.unnamedVoices} ${unnamed.join(", ")}. ${text.reviewAnyway}`}
        </p>
      )}
      {review.isError && (
        <p role="alert" className="form-error">
          {describeError(review.error)}
        </p>
      )}
      <IonButton expand="block" disabled={review.isPending} onClick={() => review.mutate(transcript.revision)}>
        {review.isPending ? text.markingReviewed : text.markReviewed}
      </IonButton>
    </section>
  );
}
