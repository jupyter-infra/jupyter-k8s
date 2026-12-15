/*
Copyright (c) Amazon Web Services
Distributed under the terms of the MIT license
*/

package ciworkflows

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

const workflowsDir = "../../.github/workflows"

const setupHelmAction = "azure/setup-helm@"

// releaseChartWorkflows must each install Helm: they package, test and promote the same
// chart artifact, so they must agree on the Helm version. Release e2e (release-e2e.yml)
// runs its tests through the reusable e2e-shards.yml, which installs Helm.
var releaseChartWorkflows = []string{
	"release-stage-chart.yml",
	"e2e-shards.yml",
	"release-promote-chart.yml",
}

var (
	pinnedHelmVersion = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
	// Helm v4 rejects OCI references ending with "/" ("invalid repository").
	ociTrailingSlash = regexp.MustCompile(`oci://(\$\{\{[^}]*\}\}|\S)*/(\s|$)`)
)

type workflow struct {
	Jobs map[string]struct {
		Steps []step `json:"steps"`
	} `json:"jobs"`
}

type step struct {
	Name string         `json:"name"`
	Uses string         `json:"uses"`
	Run  string         `json:"run"`
	With map[string]any `json:"with"`
}

func loadWorkflows(t *testing.T) map[string]workflow {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(workflowsDir, "*.yml"))
	require.NoError(t, err)
	require.NotEmpty(t, paths, "no workflows found under %s", workflowsDir)

	workflows := make(map[string]workflow, len(paths))
	for _, p := range paths {
		data, err := os.ReadFile(p)
		require.NoError(t, err)
		var wf workflow
		require.NoError(t, yaml.Unmarshal(data, &wf), "parsing %s", p)
		workflows[filepath.Base(p)] = wf
	}
	return workflows
}

func allSteps(wf workflow) []step {
	jobNames := make([]string, 0, len(wf.Jobs))
	for name := range wf.Jobs {
		jobNames = append(jobNames, name)
	}
	sort.Strings(jobNames)

	var steps []step
	for _, name := range jobNames {
		steps = append(steps, wf.Jobs[name].Steps...)
	}
	return steps
}

func installsHelm(s step) bool {
	return strings.HasPrefix(s.Uses, setupHelmAction) || strings.Contains(s.Run, "install-helm")
}

// TestReleaseWorkflowsPinTheSameHelmVersion guards against the release chart workflows
// running different Helm versions, e.g. staging pushing with the runner's Helm v3 while
// promotion pulls the latest Helm v4.
func TestReleaseWorkflowsPinTheSameHelmVersion(t *testing.T) {
	workflows := loadWorkflows(t)

	versions := map[string][]string{} // helm version -> "file: step"
	for _, file := range releaseChartWorkflows {
		wf, ok := workflows[file]
		require.True(t, ok, "missing workflow %s", file)

		found := false
		for _, s := range allSteps(wf) {
			if !installsHelm(s) {
				continue
			}
			found = true
			where := file + ": " + s.Name

			if !assert.True(t, strings.HasPrefix(s.Uses, setupHelmAction),
				"%s must install Helm with %s and a pinned version, not %q", where, setupHelmAction, s.Run) {
				continue
			}
			version, _ := s.With["version"].(string)
			if !assert.Regexp(t, pinnedHelmVersion, version,
				"%s must pin an exact Helm version (vX.Y.Z)", where) {
				continue
			}
			versions[version] = append(versions[version], where)
		}
		assert.True(t, found, "%s must install Helm", file)
	}

	assert.Len(t, versions, 1, "release workflows must pin the same Helm version, got %v", versions)
}

// TestWorkflowsHaveNoTrailingSlashOCIRefs guards against `helm push <chart> oci://.../charts/`,
// which Helm v4 rejects.
func TestWorkflowsHaveNoTrailingSlashOCIRefs(t *testing.T) {
	for file, wf := range loadWorkflows(t) {
		for _, s := range allSteps(wf) {
			for _, match := range ociTrailingSlash.FindAllString(s.Run, -1) {
				assert.Fail(t, "OCI reference ends with '/'",
					"%s: step %q: %q", file, s.Name, strings.TrimSpace(match))
			}
		}
	}
}
