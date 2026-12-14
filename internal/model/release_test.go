package model

import "testing"

func TestReleaseChecklistExplicitBlank(t *testing.T) {
	c := ReleaseChecklist{}
	for _, k := range ReleaseKeys {
		c[k] = ReleaseItem{Text: "done"}
	}
	for _, k := range ReleaseKeys {
		for _, item := range []ReleaseItem{{}, {Text: " \n"}, {Text: "done", Blank: true}} {
			c[k] = item
			if c.Validate() == nil {
				t.Fatalf("accepted invalid item %s: %+v", k, item)
			}
		}
		c[k] = ReleaseItem{Blank: true}
		if err := c.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}
