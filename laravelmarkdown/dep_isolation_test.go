package laravelmarkdown

import (
	"os/exec"
	"strings"
	"testing"
)

func TestLaravelDependencyIsolation(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for _, dependency := range strings.Fields(string(out)) {
		const goblade = "github.com/bowerbird-si/goblade"
		if dependency == goblade || strings.HasPrefix(dependency, goblade+"/") {
			t.Errorf("unexpected goblade dependency %s", dependency)
		}
	}
}
