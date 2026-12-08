package releaseinfo

import "testing"

func TestCatalogsFollowReleaseOrder(t *testing.T) {
	published := Releases()
	if len(published) == 0 || published[0].Version != "0.4.0" || published[0].Date != "2026-12-08" || published[0].Summary == "" {
		t.Fatalf("latest release = %#v", published)
	}
	planned := Roadmap()
	if len(planned) == 0 || planned[0].Version != "0.5.0" || planned[0].Date != "" {
		t.Fatalf("next planned release = %#v", planned)
	}
}
