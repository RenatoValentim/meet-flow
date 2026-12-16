package meetings

func denialOf(action Action) error {
	switch action {
	case ActionEdit:
		return ErrEditDenied
	case ActionCancel:
		return ErrCancelDenied
	case ActionAddParticipant, ActionRemoveParticipant:
		return ErrParticipantsDenied
	default:
		return recordingDenialOf(action)
	}
}

func recordingDenialOf(action Action) error {
	switch action {
	case ActionStart:
		return ErrStartDenied
	case ActionPause:
		return ErrPauseDenied
	case ActionResume:
		return ErrResumeDenied
	case ActionFinish:
		return ErrFinishDenied
	case ActionDiscardAudio:
		return ErrDiscardAudioDenied
	case ActionTakeOver:
		return ErrTakeOverDenied
	case ActionSendAudio:
		return ErrSendAudioDenied
	default:
		return ErrAccessDenied
	}
}

func authorize(actor Actor, meeting Meeting, action Action) error {
	request := AccessRequest{Action: action, Department: meeting.Department, Organizer: meeting.Organizer}
	if !Allows(actor, request) {
		return denialOf(action)
	}
	return nil
}
