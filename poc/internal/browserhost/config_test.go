// SPDX-License-Identifier: AGPL-3.0
package browserhost

import "testing"

func TestConfigOrigins(t *testing.T) {
	for _, row := range []struct {
		signal, viewer string
		ok             bool
	}{
		{"https://signal.example.org", "https://viewer.example.org/project/", true},
		{"https://signal.example.org/", "http://127.0.0.1:8089/", true},
		{"http://signal.example.org", "https://viewer.example.org/", false},
		{"https://signal.example.org/path", "https://viewer.example.org/", false},
		{"https://signal.example.org", "http://viewer.example.org/", false},
		{"https://signal.example.org", "ftp://localhost/", false},
		{"https://user:pass@signal.example.org", "https://viewer.example.org/", false},
	} {
		cfg := Config{Signal: row.signal, ViewerURL: row.viewer, Room: "test"}
		if err := cfg.Validate(); (err == nil) != row.ok {
			t.Errorf("%q %q: %v", row.signal, row.viewer, err)
		}
	}
}
