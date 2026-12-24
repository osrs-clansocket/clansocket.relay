package converters

import "testing"

func TestANonIconIsRefused(t *testing.T) {
	if _, err := SmallIcon([]byte("not an icon")); err == nil {
		t.Fatal("a non-icon file was accepted")
	}
}
