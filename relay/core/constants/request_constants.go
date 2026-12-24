package constants

const (
	TypeDataRequest          = "data_request"
	TypeDataRequestCancelled = "data_request_cancelled"
	TypeDataRequestResponse  = "data_request_response"
	TypeDataRequestItems     = "data_request_items"
)

const (
	FieldRequester     = "requester"
	FieldSwitches      = "switches"
	FieldSwitch        = "switch"
	FieldMode          = "mode"
	FieldSeconds       = "seconds"
	FieldItems         = "items"
	FieldSent          = "sent"
	FieldMissing       = "missing"
	FieldPluginVersion = "pluginVersion"
)

const (
	ModeSnapshot = "snapshot"
	ModeWindow   = "window"
	ActionStop   = "stop"
)

const (
	ReasonNotConnected = "not_connected"
	ReasonDeclined     = "declined"
)

const (
	DataRequestSecondsMin = 1
	DataRequestSecondsMax = 300
	DataRequestBytesMax   = 4 << 20
)

const DataRequestPluginVersion = "1.1.0"
