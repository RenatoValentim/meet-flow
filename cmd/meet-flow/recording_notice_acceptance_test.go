package main

import (
	"net/http"
	"strings"
	"testing"
)

const (
	platformNoticesPath = "/platform/recording-notices"
	noticeNotFound      = "recording_notice_not_found"
	invalidNotice       = "invalid_recording_notice"
	defaultNotice       = `{"text":"This meeting is recorded."}`
	ownNotice           = `{"text":"Gravação para a ata."}`
)

func (m *member) noticesPath() string { return organizationURL + m.organization + "/recording-notices" }

func (m *member) readNotice(session string) apiResponse {
	return m.h.request(http.MethodGet, organizationURL+m.organization+"/recording-notice", session, "")
}

func TestAcceptanceThePlatformDefaultNoticeIsInEffectUntilTheOrganizationPublishesItsOwn(t *testing.T) {
	s := newMeetingSetting(t)
	if res := s.m.readNotice(s.collaborator.session); res.status != http.StatusNotFound || res.errorCode(t) != noticeNotFound {
		t.Fatalf("before any publication: %d %s", res.status, res.body)
	}

	if res := s.m.h.request(http.MethodPost, platformNoticesPath, s.m.platform, defaultNotice); res.status != http.StatusCreated ||
		!strings.Contains(string(res.body), `"version":1,`) {
		t.Fatalf("publish default: %d %s", res.status, res.body)
	}
	fallback := s.m.readNotice(s.collaborator.session)
	if fallback.status != http.StatusOK || fallback.field(t, "text") != "This meeting is recorded." ||
		fallback.field(t, "source") != "platform" {
		t.Fatalf("default in effect: %d %s", fallback.status, fallback.body)
	}

	if res := s.m.h.request(http.MethodPost, s.m.noticesPath(), s.admin, ownNotice); res.status != http.StatusCreated || !strings.Contains(string(res.body), `"version":1,`) {
		t.Fatalf("publish own: %d %s", res.status, res.body)
	}
	second := s.m.h.request(http.MethodPost, s.m.noticesPath(), s.admin, `{"text":"Gravação para a ata, v2."}`)
	own := s.m.readNotice(s.manager.session)
	if !strings.Contains(string(second.body), `"version":2,`) || own.status != http.StatusOK || own.field(t, "text") != "Gravação para a ata, v2." ||
		own.field(t, "source") != "organization" || !strings.Contains(string(own.body), `"version":2,`) {
		t.Fatalf("own in effect: %d %s", own.status, own.body)
	}
	if s.m.platformAuditActions(t, "default_recording_notice_published") != 1 {
		t.Error("the default publication left no Audit Record")
	}
}

func TestAcceptanceOnlyTheRightAdminsPublishAndOnlyWhoCreatesMeetingsReads(t *testing.T) {
	s := newMeetingSetting(t)

	for name, session := range map[string]string{"organization admin": s.admin, "collaborator": s.collaborator.session} {
		if res := s.m.h.request(http.MethodPost, platformNoticesPath, session, defaultNotice); res.status != http.StatusForbidden {
			t.Errorf("%s publishing the default: %d %s", name, res.status, res.body)
		}
	}
	for name, session := range map[string]string{"platform admin": s.m.platform, "manager": s.manager.session, "collaborator": s.collaborator.session} {
		if res := s.m.h.request(http.MethodPost, s.m.noticesPath(), session, ownNotice); res.status < http.StatusBadRequest ||
			res.status >= http.StatusInternalServerError {
			t.Errorf("%s publishing an Organization notice: %d %s", name, res.status, res.body)
		}
	}
	s.m.h.request(http.MethodPost, platformNoticesPath, s.m.platform, defaultNotice)
	for name, session := range map[string]string{"reader": s.reader.session, "auditor": s.auditor.session} {
		if res := s.m.readNotice(session); res.status != http.StatusForbidden || res.errorCode(t) != accessDenied {
			t.Errorf("%s reading: %d %s", name, res.status, res.body)
		}
	}
}

func TestAcceptanceAnotherOrganizationNeitherReadsNorChangesTheNotice(t *testing.T) {
	s := newMeetingSetting(t)
	s.m.h.request(http.MethodPost, s.m.noticesPath(), s.admin, ownNotice)
	other := s.m.joinAnotherOrganization(t, "Câmara de Exemplo")
	if res := s.m.choose(s.admin, other); res.status != http.StatusOK {
		t.Fatalf("choose the other Organization: %d %s", res.status, res.body)
	}

	read := s.m.h.request(http.MethodGet, organizationURL+s.m.organization+"/recording-notice", s.admin, "")
	publish := s.m.h.request(http.MethodPost, s.m.noticesPath(), s.admin, ownNotice)
	ownRead := s.m.h.request(http.MethodGet, organizationURL+other+"/recording-notice", s.admin, "")

	for name, res := range map[string]apiResponse{"read": read, "publish": publish} {
		if res.status != http.StatusNotFound || res.errorCode(t) != organizationMissing {
			t.Errorf("foreign %s: %d %s", name, res.status, res.body)
		}
	}
	if ownRead.status == http.StatusOK {
		t.Errorf("the other Organization reads a notice it never had: %s", ownRead.body)
	}
}

func TestAcceptanceNoticeSizeIsLimitedAndStated(t *testing.T) {
	s := newMeetingSetting(t)
	publish := func(text string) apiResponse {
		return s.m.h.request(http.MethodPost, s.m.noticesPath(), s.admin, `{"text":"`+text+`"}`)
	}

	cases := map[string]struct {
		res  apiResponse
		want int
	}{
		"20,000":  {publish(strings.Repeat("é", 20000)), http.StatusCreated},
		"20,001":  {publish(strings.Repeat("a", 20001)), http.StatusBadRequest},
		"blank":   {publish("  "), http.StatusBadRequest},
		"too big": {publish(strings.Repeat("a", 200<<10)), http.StatusRequestEntityTooLarge},
	}
	for name, c := range cases {
		if c.res.status != c.want {
			t.Errorf("%s: %d %s", name, c.res.status, c.res.body)
		}
	}
	if res := cases["20,001"].res; res.errorCode(t) != invalidNotice {
		t.Errorf("error code %s", res.body)
	}
}
