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
