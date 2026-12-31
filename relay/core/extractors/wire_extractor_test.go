package extractors

import (
	"encoding/json"
	"testing"
)

func TestASourceWithNoPayloadCallIsRefused(t *testing.T) {
	files := map[string]string{
		JavaRoot + "com/example/SocketConstants.java": "public static final int PROTOCOL_VERSION = 1;\n",
		JavaRoot + "com/example/Observer.java":        "batcher.enqueue(new EventPayload(\"loot\", \"items\", items));\n",
	}
	if _, err := Extract(files); err == nil {
		t.Fatal("a source with no payload call extracted a contract")
	}
}

func TestAFrameIsToldByItsTypeWhereverItIsBuilt(t *testing.T) {
	s := &scan{
		constants: map[string]string{"WS_TYPE_GRANTS": "grants", "WS_FIELD_IDS": "ids", "EVENT_LOOT": "loot"},
		sends:     map[string]map[string]bool{}, events: map[string]map[string]bool{},
	}
	for _, body := range []string{
		`return new MessageTypes(SocketConstants.WS_TYPE_GRANTS, SocketConstants.WS_FIELD_IDS, held);`,
		`socket.send(new MessageTypes("grants", "account", hash));`,
		`socket.send(new MessageTypes("loot", "items", items));`,
		`return new MessageTypes(SocketConstants.EVENT_LOOT, "source", source);`,
	} {
		if err := s.readPayloads(body); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.sends) != 1 || !s.sends["grants"]["ids"] || !s.sends["grants"]["account"] {
		t.Errorf("the frames read %v", s.sends)
	}
	if len(s.events) != 1 || !s.events["loot"]["items"] || !s.events["loot"]["source"] {
		t.Errorf("the events read %v", s.events)
	}
}

func TestAMessageWithNoFieldsEncodesAnEmptyList(t *testing.T) {
	by := map[string]map[string]bool{}
	record(by, "clan_config_request", nil)
	record(by, "hello", []string{"token", "protocolVersion"})
	encoded, err := json.Marshal(messages(by))
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"type":"clan_config_request","fields":[]},{"type":"hello","fields":["protocolVersion","token"]}]`
	if string(encoded) != want {
		t.Fatalf("encoded %s, want %s", encoded, want)
	}
}
