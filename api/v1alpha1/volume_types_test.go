/*
Copyright (c) Amazon Web Services
Distributed under the terms of the MIT license
*/

package v1alpha1

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"
)

// TestTemplateVolumeSpecMatchesVolumeSpec pins TemplateVolumeSpec to VolumeSpec. The conversion in
// TemplateVolumeSpec.VolumeSpec already needs the same fields, in the same order, with the same types;
// this also holds their tags, which the conversion ignores, to each other.
func TestTemplateVolumeSpecMatchesVolumeSpec(t *testing.T) {
	workspace, template := reflect.TypeOf(VolumeSpec{}), reflect.TypeOf(TemplateVolumeSpec{})
	for i := range workspace.NumField() {
		if w, tv := workspace.Field(i), template.Field(i); w.Tag != tv.Tag {
			t.Errorf("field %s: VolumeSpec has tag `%s`, TemplateVolumeSpec `%s`", w.Name, w.Tag, tv.Tag)
		}
	}

	volume := TemplateVolumeSpec{Name: "data", EmptyDir: &corev1.EmptyDirVolumeSource{}}
	if converted := volume.VolumeSpec(); converted.EmptyDir == volume.EmptyDir {
		t.Error("VolumeSpec() shares EmptyDir with the template")
	}
}

// TestTemplateVolumeSchemaMatchesVolumeSchema pins the generated CRD schema of a template's
// defaultVolumes to that of a workspace's volumes, descriptions aside, except for subPath's pattern:
// a workspace's subPath may not hold "{{", a template's may.
func TestTemplateVolumeSchemaMatchesVolumeSchema(t *testing.T) {
	workspace := volumeItemsSchema(t, "workspace.jupyter.org_workspaces.yaml", "volumes")
	template := volumeItemsSchema(t, "workspace.jupyter.org_workspacetemplates.yaml", "defaultVolumes")
	for _, schema := range []map[string]any{workspace, template} {
		subPath := schema["properties"].(map[string]any)["subPath"].(map[string]any)
		if subPath["pattern"] == nil {
			t.Fatal("subPath has no pattern")
		}
		delete(subPath, "pattern")
	}
	if !reflect.DeepEqual(workspace, template) {
		t.Errorf("defaultVolumes items differ from volumes items:\nworkspace: %v\ntemplate:  %v", workspace, template)
	}
}

// volumeItemsSchema returns the items schema of a spec list in a generated CRD, without descriptions.
func volumeItemsSchema(t *testing.T, file, field string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "config", "crd", "bases", file))
	if err != nil {
		t.Fatal(err)
	}
	var crd map[string]any
	if err := yaml.Unmarshal(data, &crd); err != nil {
		t.Fatal(err)
	}
	node := any(crd)
	for _, key := range []string{"spec", "versions", "0", "schema", "openAPIV3Schema", "properties", "spec",
		"properties", field, "items"} {
		switch n := node.(type) {
		case map[string]any:
			node = n[key]
		case []any:
			node = n[0]
		}
		if node == nil {
			t.Fatalf("%s: no %s in the schema path of %s", file, key, field)
		}
	}
	return stripDescriptions(node).(map[string]any)
}

func stripDescriptions(node any) any {
	switch n := node.(type) {
	case map[string]any:
		delete(n, "description")
		for k, v := range n {
			n[k] = stripDescriptions(v)
		}
	case []any:
		for i, v := range n {
			n[i] = stripDescriptions(v)
		}
	}
	return node
}
