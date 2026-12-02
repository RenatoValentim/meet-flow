package main

import (
	"fmt"
	"net/url"

	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/smtpmail"
)

const (
	envPublicBaseURL = "MEET_FLOW_PUBLIC_BASE_URL"
	envSMTPAddress   = "MEET_FLOW_SMTP_ADDRESS"
	envMailFrom      = "MEET_FLOW_MAIL_FROM"
	envSMTPUsername  = "MEET_FLOW_SMTP_USERNAME"
	envSMTPPassword  = "MEET_FLOW_SMTP_PASSWORD"

	schemeHTTP  = "http"
	schemeHTTPS = "https"
	pathRoot    = "/"
)

func publicBaseURL(getenv func(string) string) (string, error) {
	raw, err := requireSetting(getenv, envPublicBaseURL)
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(raw)
	if err != nil || !isOrigin(parsed) {
		return "", fmt.Errorf("%s must be an http or https origin such as https://meet.example", envPublicBaseURL)
	}
	return parsed.Scheme + "://" + parsed.Host, nil
}

func isOrigin(parsed *url.URL) bool {
	webScheme := parsed.Scheme == schemeHTTP || parsed.Scheme == schemeHTTPS
	rootPath := parsed.Path == "" || parsed.Path == pathRoot
	return webScheme && parsed.Host != "" && parsed.User == nil && rootPath && parsed.RawQuery == "" && parsed.Fragment == ""
}

func mailConfig(getenv func(string) string) (smtpmail.Config, error) {
	address, err := requireSetting(getenv, envSMTPAddress)
	if err != nil {
		return smtpmail.Config{}, err
	}
	rawFrom, err := requireSetting(getenv, envMailFrom)
	if err != nil {
		return smtpmail.Config{}, err
	}
	from, err := identity.ParseEmail(rawFrom)
	if err != nil {
		return smtpmail.Config{}, fmt.Errorf("%s must be one email address", envMailFrom)
	}
	config := smtpmail.Config{
		Address: address, From: string(from), Username: getenv(envSMTPUsername), Password: getenv(envSMTPPassword),
	}
	if config.Username != "" && config.Password == "" {
		return smtpmail.Config{}, fmt.Errorf("%s is required when %s is set", envSMTPPassword, envSMTPUsername)
	}
	if config.Password != "" && config.Username == "" {
		return smtpmail.Config{}, fmt.Errorf("%s is required when %s is set", envSMTPUsername, envSMTPPassword)
	}
	return config, nil
}
