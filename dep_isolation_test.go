package markdown

import (
	"os/exec"
	"strings"
	"testing"
)

func TestRootDependencyIsolation(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f",
		"{{if and (not .Standard) .Module}}{{.Module.Path}}{{end}}", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for _, module := range strings.Fields(string(out)) {
		switch module {
		case "github.com/bowerbird-si/laravel-go-markdown", "github.com/yuin/goldmark":
		default:
			t.Errorf("unexpected root package dependency %s", module)
		}
	}
}
