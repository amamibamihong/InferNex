package assets

import (
	"testing"
)

func TestLoadManagedComponent(t *testing.T) {
	t.Parallel()

	t.Run("known component loads with template", func(t *testing.T) {
		t.Parallel()
		spec, err := LoadManagedComponent("cache-indexer")
		if err != nil {
			t.Fatalf("LoadManagedComponent(cache-indexer) error: %v", err)
		}
		if spec == nil || spec.Template == nil {
			t.Fatal("expected non-nil component template")
		}
		if len(spec.Template.Spec.Containers) == 0 {
			t.Fatal("expected template to contain containers")
		}
	})

	t.Run("unknown component returns error", func(t *testing.T) {
		t.Parallel()
		_, err := LoadManagedComponent("unknown-component")
		if err == nil {
			t.Fatal("expected error for unknown component")
		}
	})

	t.Run("all bundled components load", func(t *testing.T) {
		t.Parallel()
		for name := range componentTemplateFiles {
			spec, err := LoadManagedComponent(name)
			if err != nil {
				t.Fatalf("LoadManagedComponent(%q) error: %v", name, err)
			}
			if spec == nil || spec.Template == nil || len(spec.Template.Spec.Containers) == 0 {
				t.Fatalf("expected valid template for %q, got %#v", name, spec)
			}
		}
	})

	t.Run("proxy-server template includes proxy container", func(t *testing.T) {
		t.Parallel()
		spec, err := LoadManagedComponent("proxy-server")
		if err != nil {
			t.Fatalf("LoadManagedComponent(proxy-server) error: %v", err)
		}
		found := false
		for _, c := range spec.Template.Spec.Containers {
			if c.Name == "proxy-server" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected proxy-server container in template, got %#v", spec.Template.Spec.Containers)
		}
	})

	t.Run("component template file map covers bundled assets", func(t *testing.T) {
		t.Parallel()
		if len(componentTemplateFiles) != 8 {
			t.Fatalf("expected 8 bundled components, got %d", len(componentTemplateFiles))
		}
		for _, file := range componentTemplateFiles {
			if file == "" {
				t.Fatal("expected non-empty template file path")
			}
		}
	})
}

