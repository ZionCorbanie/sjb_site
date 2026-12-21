package templatetest

import (
	"bytes"
	"context"
	"testing"

	"github.com/a-h/templ"
)

func Render(t *testing.T, component templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := component.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render component: %v", err)
	}
	return buf.String()
}
