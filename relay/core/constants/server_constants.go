package constants

import "time"

const (
	GrantLifetime   = 180 * 24 * time.Hour
	ConsentWait     = 60 * time.Second
	ConsentBurst    = 5
	ConsentRefill   = 0.1
	UpgradeBurst    = 20
	UpgradeRefill   = 20.0 / 60.0
	LimiterIdle     = 10 * time.Minute
	LimiterKeys     = 16384
	RSNLength       = 12
	StatsBurst      = 30
	StatsRefill     = 1
	StatsInterval   = time.Second
	StatsReaders    = 256
	StatsKeepalive  = 30 * time.Second
	FingerprintSize = 16
)
