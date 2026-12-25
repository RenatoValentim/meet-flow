package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

const (
	maxBodyBytes      = 4 << 10
	contentTypeHeader = "Content-Type"
	contentTypeJSON   = "application/json"
)

type requestBody interface {
	*credentialsRequest | *secondFactorRequest | *organizationRequest | *inviteRequest | *confirmCodeRequest |
		*accountRequest | *acceptRequest | *chooseOrganizationRequest | *settingsRequest | *departmentRequest |
		*memberInvitationRequest | *loginAcceptanceRequest | *assignRequest |
		*membershipStatusRequest | *endDateRequest | *recoveryRequest | *completeRecoveryRequest |
		*lostFactorRequest | *departureRequest | *platformAccountRequest | *blockRequest | *meetingRequest |
		*participantRequest | *noticeRequest | *startRequest | *meetingChangeRequest | *finishRequest | *voiceNameRequest |
		*turnTextRequest | *turnVoiceRequest | *turnSplitRequest | *turnJoinRequest | *reviewRequest | *discardRequest
}

func decodeStrict[T requestBody](w http.ResponseWriter, r *http.Request, target T) bool {
	return decodeStrictUpTo(w, r, target, maxBodyBytes)
}

func decodeStrictUpTo[T requestBody](w http.ResponseWriter, r *http.Request, target T, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()

	err := decoder.Decode(target)
	if err == nil {
		err = expectEnd(decoder)
	}
	if err == nil {
		return true
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, requestTooLargeError())
		return false
	}
	writeError(w, invalidRequestError())
	return false
}

func expectEnd(decoder *json.Decoder) error {
	_, err := decoder.Token()
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	return errors.New("trailing data after JSON body")
}

func writeJSON[T tokenResponse | sessionResponse | organizationResponse | auditRecordsResponse | errorBody |
	invitationSentResponse | invitationViewResponse | proofResponse | authenticatorResponse |
	memberSessionResponse | departmentResponse | departmentsResponse | assignmentResponse | peopleResponse |
	profileResponse | organizationRoleResponse | membershipStatusResponse | endDateResponse |
	recoveryAcceptedResponse | recoveryViewResponse | holdResponse | appointmentViewResponse | platformAdminsResponse | meetingResponse | meetingListResponse |
	participantResponse | participantsResponse | noticeResponse | confirmationResponse | chunkResponse | takeOverResponse | transcriptResponse](w http.ResponseWriter, status int, body T) {
	w.Header().Set(contentTypeHeader, contentTypeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
