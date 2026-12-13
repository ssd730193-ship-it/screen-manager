package screen

import (
	"errors"
	"strings"
	"testing"
)

func TestDraftAndVersions(t *testing.T) {
	s, err := New("editor", "home", []Component{{Type: "text", Text: "First"}})
	if err != nil {
		t.Fatal(err)
	}
	s.Publish()
	s.Components[0].Text = "Second"
	if s.Versions[0].Components[0].Text != "First" {
		t.Fatal("draft changes leaked into published screen")
	}
	s.Publish()
	if err := s.Restore(1); err != nil {
		t.Fatal(err)
	}
	if s.Components[0].Text != "First" || s.Versions[0].Components[0].Text != "Second" {
		t.Fatal("restore must only change the draft")
	}
	s.Publish()
	if s.Versions[0].Number != 3 || s.Versions[0].Components[0].Text != "First" {
		t.Fatal("publishing a restored draft must create a new version")
	}
	for range historyLimit {
		s.Publish()
	}
	if len(s.Versions) != historyLimit || s.Versions[0].Number != historyLimit+3 {
		t.Fatal("unexpected history after reaching the limit")
	}
	if err := s.Restore(1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("restore removed version: %v", err)
	}
}

func TestComponents(t *testing.T) {
	valid := []Component{
		{Type: "banner", Text: "Discount", ImageURL: "https://example.com/sale.png", URL: "/sale"},
		{Type: "text", Text: "Welcome"},
		{Type: "button", Text: "Shop", URL: "/catalog"},
	}
	s, err := New("editor", "home-1", valid)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []Component{
		{Type: "video", Text: "Unknown"},
		{Type: "banner", Text: "No image"},
		{Type: "text", Text: "   "},
		{Type: "button", Text: "Shop", URL: "javascript:alert(1)"},
		{Type: "button", Text: "Shop", URL: "//example.org"},
		{Type: "text", Text: strings.Repeat("я", 501)},
	} {
		if !errors.Is(s.Edit([]Component{c}), ErrInvalid) {
			t.Errorf("accepted %+v", c)
		}
	}
	if len(s.Components) != 3 {
		t.Fatal("invalid edit changed the draft")
	}
	if _, err := New("editor", "bad slug", valid); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted invalid slug")
	}
	if !errors.Is(s.Edit(nil), ErrInvalid) {
		t.Fatal("accepted empty screen")
	}
}
