package main

const (
	envAudioKey       = "MEET_FLOW_AUDIO_KEY"
	envAudioDirectory = "MEET_FLOW_AUDIO_DIRECTORY"
)

type audioSettings struct {
	key       []byte
	directory string
}

func audioConfig(getenv func(string) string) (audioSettings, error) {
	key, err := base64Key(getenv, envAudioKey)
	if err != nil {
		return audioSettings{}, err
	}
	directory, err := requireSetting(getenv, envAudioDirectory)
	if err != nil {
		return audioSettings{}, err
	}
	return audioSettings{key: key, directory: directory}, nil
}
