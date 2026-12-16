package check

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The tables members.kt and receivers.kt write as Go are the ones they
// write as Kogo for selfhost/check, name for name.
func TestGeneratedKogo(t *testing.T) {
	row := regexp.MustCompile(`(?m)^    "(\w+)" to listOf\(listOf(?:<String>)?\((.*?)\), listOf(?:<String>)?\((.*?)\)\),$`)
	for file, want := range map[string]map[string][2][]string{"members_gen.kg": kotlinMembers, "receivers_gen.kg": kotlinReceivers} {
		text, err := os.ReadFile("../selfhost/check/" + file)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string][2][]string{}
		for _, m := range row.FindAllStringSubmatch(string(text), -1) {
			got[m[1]] = [2][]string{names(m[2]), names(m[3])}
		}
		if len(got) != len(want) {
			t.Errorf("%s has %d types, and the Go's table %d: write it again as members.kt and receivers.kt say", file, len(got), len(want))
		}
		for k, w := range want {
			if g := got[k]; strings.Join(g[0], ",") != strings.Join(w[0], ",") || strings.Join(g[1], ",") != strings.Join(w[1], ",") {
				t.Errorf("%s's %s differs from the Go's table: write it again as members.kt and receivers.kt say", file, k)
			}
		}
	}
}

func names(list string) []string {
	if list == "" {
		return nil
	}
	return strings.Split(strings.ReplaceAll(strings.ReplaceAll(list, `"`, ""), " ", ""), ",")
}
