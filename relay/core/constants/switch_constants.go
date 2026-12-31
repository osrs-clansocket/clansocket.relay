package constants

var StreamSwitches = []string{
	"streamSkillsSnapshot",
	"streamXpGains",
	"streamLevelUps",
	"streamCombat",
	"streamDeath",
	"streamSlayer",
	"streamVitals",
	"streamPrayer",
	"streamBoosts",
	"streamStatusEffects",
	"streamLocation",
	"streamInventory",
	"streamBank",
	"streamRunePouch",
	"streamLoot",
	"streamPetDrops",
	"streamQuests",
	"streamDiaries",
	"streamClues",
	"streamCollectionLog",
	"streamCombatAchievements",
	"sendClanChat",
	"streamMenuActions",
	"streamFarming",
}

func IsStreamSwitch(name string) bool {
	for _, s := range StreamSwitches {
		if s == name {
			return true
		}
	}
	return false
}
