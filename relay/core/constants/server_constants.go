package constants

import "time"

const (
	GrantLifetime   = 180 * 24 * time.Hour
	ConsentWait     = 60 * time.Second
	ConsentBurst    = 5
	ConsentRefill   = 0.1
	PromptBurst     = 3
	PromptRefill    = 1.0 / 30.0
	AddressBits     = 32
	NetworkBits     = 64
	WideAddressBits = 24
	WideNetworkBits = 48
	UpgradeBurst    = 20
	UpgradeRefill   = 20.0 / 60.0
	LimiterIdle     = 9 * time.Minute
	BatchWindow     = 10 * time.Minute
	PruneInterval   = 30 * time.Second
	LimiterKeys     = 16384
	RSNLength       = 12
	StatsBurst      = 30
	StatsRefill     = 1
	StatsInterval   = time.Second
	StatsReaders    = 256
	StatsPerAddress = 4
	StatsKeepalive  = 30 * time.Second
	FingerprintSize = 16
	DevFlag         = "-dev"
	DevHost         = "127.0.0.1"
	DevPort         = "18787"
	DevPortLeast    = 1024
	DevSeedBytes    = 32
)
