package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/RenatoValentim/meet-flow/internal/audiofiles"
	"github.com/RenatoValentim/meet-flow/internal/directory"
	"github.com/RenatoValentim/meet-flow/internal/httpapi"
	"github.com/RenatoValentim/meet-flow/internal/identity"
	"github.com/RenatoValentim/meet-flow/internal/meetings"
	"github.com/RenatoValentim/meet-flow/internal/organizations"
	"github.com/RenatoValentim/meet-flow/internal/passwordhash"
	"github.com/RenatoValentim/meet-flow/internal/postgres"
	"github.com/RenatoValentim/meet-flow/internal/secretbox"
	"github.com/RenatoValentim/meet-flow/internal/transcripts"
)

const maxConcurrentPasswordHashes = 2

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now()
}

type handlerDependencies struct {
	pool            *pgxpool.Pool
	secondFactorKey []byte
	clock           identity.Clock
	logger          *slog.Logger
	baseURL         string
	mailer          mailer
	trustedProxy    string
	audio           audioSettings
	transcriptKey   []byte
	speech          transcripts.SpeechService
}

type mailer interface {
	directory.Mailer
	identity.LoginCodeSender
	identity.RecoveryMailer
	directory.GovernanceMailer
}

func newHandler(ctx context.Context, deps handlerDependencies) (http.Handler, error) {
	box, err := secretbox.New(deps.secondFactorKey, rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("create secret box: %w", err)
	}
	store := postgres.NewStore(deps.pool)
	hasher := passwordhash.New(maxConcurrentPasswordHashes, rand.Reader)
	service, err := newIdentity(ctx, deps, store, hasher, box)
	if err != nil {
		return nil, fmt.Errorf("create identity service: %w", err)
	}
	organizationService := organizations.NewService(organizations.Dependencies{
		Clock: deps.clock, Randomness: rand.Reader, Admins: store, Store: store, Statuses: store,
	})
	invitations := newDirectory(deps, store, hasher, box, service)
	meetingOptions, err := newMeetingOptions(deps, store)
	if err != nil {
		return nil, err
	}
	return httpapi.NewHandler(service, organizationService, deps.logger, append(meetingOptions,
		httpapi.WithInvitations(invitations, invitations, invitations),
		httpapi.WithMemberInvitations(invitations),
		httpapi.WithDepartmentPeople(invitations),
		httpapi.WithOrganizationRoles(invitations),
		httpapi.WithMembershipLifecycle(invitations),
		httpapi.WithAuthenticatorEnrolment(service),
		httpapi.WithPasswordRecovery(service),
		httpapi.WithLostFactorRecovery(service, invitations),
		httpapi.WithGovernance(invitations),
		httpapi.WithPlatformAdmins(service),
		httpapi.WithUserBlocks(service),
		httpapi.WithTrustedProxy(deps.trustedProxy),
		httpapi.WithPublicOrigin(deps.baseURL),
		httpapi.WithOrganizationAccess(service, organizations.NewReader(store)),
		httpapi.WithOrganizationAdministration(organizations.NewAdministration(organizations.AdministrationDependencies{
			Clock: deps.clock, Randomness: rand.Reader, Store: store, Statuses: store,
		})))...), nil
}

func newMeetingOptions(deps handlerDependencies, store *postgres.Store) ([]httpapi.Option, error) {
	meetingService, err := newMeetingService(deps, store)
	if err != nil {
		return nil, err
	}
	transcriptService, err := newTranscriptService(deps, store, meetingService)
	if err != nil {
		return nil, err
	}
	return []httpapi.Option{
		httpapi.WithTranscripts(transcriptService),
		httpapi.WithTurnCorrections(transcriptService),
		httpapi.WithMeetings(meetingService),
		httpapi.WithMeetingParticipants(meetingService),
		httpapi.WithMeetingRecording(meetingService),
		httpapi.WithMeetingAudio(meetingService),
		httpapi.WithMeetingListening(meetingService),
		httpapi.WithRecordingFinish(meetingService),
		httpapi.WithAudioDiscard(meetingService),
		httpapi.WithRecordingNotices(meetings.NewNoticeService(meetings.NoticeDependencies{
			Clock: deps.clock, Randomness: rand.Reader, PlatformAdmins: store, OrganizationAdmins: store, Actors: store, Store: store,
		})),
	}, nil
}

func newDirectory(
	deps handlerDependencies, store *postgres.Store, hasher *passwordhash.Hasher, box *secretbox.Box, sessions *identity.Service,
) *directory.Service {
	return directory.NewService(directory.Dependencies{
		Clock: deps.clock, Randomness: rand.Reader, BaseURL: deps.baseURL, Admins: store, Mailer: deps.mailer,
		Issuer: store, Finder: store, Limiter: store, Codes: store, Accounts: store, Hasher: hasher,
		Sealer: box, Opener: box, Stager: store, Acceptor: store, Sessions: sessions, OrganizationAdmins: store, Members: store, Logins: store,
		Actors: store, Assignments: store, Profiles: store, Roles: store, Lifecycle: store, Holds: store,
		Governance: store, Notices: deps.mailer,
	})
}

func newIdentity(
	ctx context.Context, deps handlerDependencies, store *postgres.Store, hasher *passwordhash.Hasher, box *secretbox.Box,
) (*identity.Service, error) {
	return identity.NewService(ctx, identity.Dependencies{
		Clock: deps.clock, Randomness: rand.Reader, Hasher: hasher, Secrets: box, Sealer: box,
		Credentials: store, Attempts: store, Sessions: store, Access: store, Enrolments: store,
		Mailer: deps.mailer, BaseURL: deps.baseURL, Recoveries: store, RecoveryMail: deps.mailer, Holds: store,
		LostFactors: store, Platform: store, PlatformRecovery: store, Blocks: store, Limits: store,
	})
}

func newMeetingService(deps handlerDependencies, store *postgres.Store) (*meetings.Service, error) {
	audioBox, err := secretbox.New(deps.audio.key, rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("create audio secret box: %w", err)
	}
	return meetings.NewService(meetings.Dependencies{
		Clock: deps.clock, Randomness: rand.Reader, Actors: store, Store: store, Roster: store, Recording: store,
		Chunks: store, Finishing: store, Discarding: store, Expiry: store, AutoStops: store, Audio: audiofiles.New(deps.audio.directory), Sealer: audioBox, Limits: store,
		TranscribeRecordings: deps.speech != nil,
	}), nil
}
