package main

import (
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/smtpmail"
)

func settingsFrom(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestPublicBaseURLAcceptsAnOriginAndDropsTheTrailingSlash(t *testing.T) {
	for raw, want := range map[string]string{
		"https://meet.example":      "https://meet.example",
		"https://meet.example/":     "https://meet.example",
		"http://localhost:8080":     "http://localhost:8080",
		"https://meet.example:8443": "https://meet.example:8443",
	} {
		got, err := publicBaseURL(settingsFrom(map[string]string{envPublicBaseURL: raw}))
		if err != nil || got != want {
			t.Errorf("%q: got %q, error %v", raw, got, err)
		}
	}
}

func TestPublicBaseURLRefusesAnythingButAnOrigin(t *testing.T) {
	for _, raw := range []string{
		"", "meet.example", "ftp://meet.example", "https://", "https://user:pass@meet.example",
		"https://meet.example/app", "https://meet.example?x=1", "https://meet.example/#top", "https://meet.example//",
	} {
		_, err := publicBaseURL(settingsFrom(map[string]string{envPublicBaseURL: raw}))
		if err == nil || !strings.Contains(err.Error(), envPublicBaseURL) {
			t.Errorf("%q: error = %v", raw, err)
		}
	}
}

func TestMailConfigReadsTheSMTPSettings(t *testing.T) {
	config, err := mailConfig(settingsFrom(map[string]string{
		envSMTPAddress: "mail.example:587", envMailFrom: "noreply@meet.example",
		envSMTPUsername: "mailer", envSMTPPassword: "secret",
	}))
	want := smtpmail.Config{Address: "mail.example:587", From: "noreply@meet.example", Username: "mailer", Password: "secret"}
	if err != nil || config != want {
		t.Errorf("config %+v, error %v", config, err)
	}
	anonymous, err := mailConfig(settingsFrom(map[string]string{envSMTPAddress: "localhost:25", envMailFrom: "a@b.example"}))
	if err != nil || anonymous.Username != "" {
		t.Errorf("anonymous config %+v, error %v", anonymous, err)
	}
}

func TestMailConfigNamesWhatIsMissingOrInconsistent(t *testing.T) {
	complete := map[string]string{envSMTPAddress: "mail.example:587", envMailFrom: "noreply@meet.example"}
	cases := map[string]struct {
		change   func(map[string]string)
		mentions string
	}{
		"no address":    {func(v map[string]string) { delete(v, envSMTPAddress) }, envSMTPAddress},
		"no sender":     {func(v map[string]string) { delete(v, envMailFrom) }, envMailFrom},
		"bad sender":    {func(v map[string]string) { v[envMailFrom] = "not an address" }, envMailFrom},
		"username only": {func(v map[string]string) { v[envSMTPUsername] = "mailer" }, envSMTPPassword},
		"password only": {func(v map[string]string) { v[envSMTPPassword] = "secret" }, envSMTPUsername},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			values := map[string]string{}
			for key, value := range complete {
				values[key] = value
			}
			test.change(values)
			_, err := mailConfig(settingsFrom(values))
			if err == nil || !strings.Contains(err.Error(), test.mentions) {
				t.Errorf("error = %v", err)
			}
		})
	}
}
