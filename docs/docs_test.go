package docs

import "testing"

func TestSwaggerInfo_registered(t *testing.T) {
	if SwaggerInfo == nil {
		t.Fatalf("SwaggerInfo nil")
	}
}
