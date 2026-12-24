package fixtures

import (
	"io"
	"net/http"
)

func Drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}
