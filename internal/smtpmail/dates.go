package smtpmail

import (
	"fmt"
	"time"
)

const hoursBehindUTC = 3

func inBrasilia(moment time.Time) time.Time {
	return moment.In(time.FixedZone("BRT", -hoursBehindUTC*int(time.Hour/time.Second)))
}

func date(moment time.Time) string {
	months := [...]string{
		"janeiro", "fevereiro", "março", "abril", "maio", "junho",
		"julho", "agosto", "setembro", "outubro", "novembro", "dezembro",
	}
	local := inBrasilia(moment)
	return fmt.Sprintf("%d de %s de %d", local.Day(), months[local.Month()-time.January], local.Year())
}

func hour(moment time.Time) string {
	return inBrasilia(moment).Format("15:04")
}
