package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
)

const (
	settingPlatformScope      = "meet_flow.platform_scope"
	settingActiveOrganization = "meet_flow.active_organization"
	settingActingUser         = "meet_flow.acting_user"
	settingAudioExpiryScope   = "meet_flow.audio_expiry_scope"
	settingTranscriptionScope = "meet_flow.transcription_scope"
	platformScopeOn           = "on"
	applyScope                = `SELECT set_config($1, $2, true)`
)

type scope struct {
	setting string
	value   string
}

func platformScope() scope {
	return scope{setting: settingPlatformScope, value: platformScopeOn}
}

func audioExpiryScope() scope {
	return scope{setting: settingAudioExpiryScope, value: platformScopeOn}
}

func transcriptionScope() scope {
	return scope{setting: settingTranscriptionScope, value: platformScopeOn}
}

func (s *Store) inScope(ctx context.Context, current scope, work func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, applyScope, current.setting, current.value); err != nil {
			return err
		}
		return work(tx)
	})
}
