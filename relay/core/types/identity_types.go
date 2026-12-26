package types

type Identity struct {
	AccountHash   string `json:"accountHash"`
	RSN           string `json:"rsn"`
	ClanName      string `json:"clanName"`
	ClanRank      string `json:"clanRank"`
	PluginVersion string `json:"pluginVersion"`
	LoggedIn      bool   `json:"loggedIn"`
	ObservedAt    int64  `json:"observedAt"`
}
