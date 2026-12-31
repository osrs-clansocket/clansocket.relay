package constants

type CommandShape struct {
	Fields  []string
	Wrapped bool
}

var ConsumerCommands = map[string]CommandShape{
	TypeBroadcast:      {Fields: []string{FieldMessage}},
	TypeClanReminder:   {Fields: []string{FieldReason, FieldClanName}},
	TypeClanConfigPush: {Fields: []string{FieldPayload}, Wrapped: true},
}

func IsConsumerCommand(frameType string) bool {
	_, ok := ConsumerCommands[frameType]
	return ok
}

func IsPlayerCommand(frameType string) bool {
	return frameType == TypeBroadcast
}
