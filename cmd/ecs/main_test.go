package main

import "testing"

func TestMainBuilds(t *testing.T) {
	// ensure package main builds; do not call main()
}

// Intentionally do not call main() from tests — it starts the full FX app.
