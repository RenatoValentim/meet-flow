package transcripts

import (
	"fmt"
	"slices"
)

// IdentifiedVoice is a voice of a Transcript and who a person said it is. Name is empty until then: the platform
// never suggests one.
type IdentifiedVoice struct {
	Voice Voice
	Name  string
}

func (s *Service) openVoices(of Waiting, stored StoredTranscript) ([]IdentifiedVoice, error) {
	names := make(map[Voice]string, len(stored.VoiceNames))
	for _, sealed := range stored.VoiceNames {
		name, err := s.Sealer.Open(sealed.SealedName, voiceOwner(of.Organization, of.Meeting, sealed.Voice))
		if err != nil {
			return nil, fmt.Errorf("open name of voice %d: %w", sealed.Voice, err)
		}
		names[sealed.Voice] = string(name)
	}
	heard := make([]Voice, 0, len(stored.Turns))
	for _, turn := range stored.Turns {
		heard = append(heard, turn.Voice)
	}
	slices.Sort(heard)
	heard = slices.Compact(heard)
	voices := make([]IdentifiedVoice, 0, len(heard))
	for _, voice := range heard {
		voices = append(voices, IdentifiedVoice{Voice: voice, Name: names[voice]})
	}
	return voices, nil
}

func findVoice(voices []IdentifiedVoice, label string) (IdentifiedVoice, error) {
	wanted, err := ParseVoice(label)
	if err != nil {
		return IdentifiedVoice{}, err
	}
	at := slices.IndexFunc(voices, func(voice IdentifiedVoice) bool { return voice.Voice == wanted })
	if at < 0 {
		return IdentifiedVoice{}, ErrVoiceNotFound
	}
	return voices[at], nil
}
