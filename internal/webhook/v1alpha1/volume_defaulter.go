/*
Copyright (c) Amazon Web Services
Distributed under the terms of the MIT license
*/

package v1alpha1

import (
	workspacev1alpha1 "github.com/jupyter-infra/jupyter-k8s/api/v1alpha1"
)

// applyVolumeDefaults applies default volumes from template to workspace
func applyVolumeDefaults(workspace *workspacev1alpha1.Workspace, template *workspacev1alpha1.WorkspaceTemplate) {
	if len(workspace.Spec.Volumes) > 0 || len(template.Spec.DefaultVolumes) == 0 {
		return
	}
	// The IdentityDefaulter applies default volumes with subPath templates, resolved for the workspace,
	// later in the same request; it fails the request if it cannot.
	if template.Spec.HasVolumeTemplates() {
		return
	}

	workspace.Spec.Volumes = make([]workspacev1alpha1.VolumeSpec, len(template.Spec.DefaultVolumes))
	for i := range template.Spec.DefaultVolumes {
		workspace.Spec.Volumes[i] = template.Spec.DefaultVolumes[i].VolumeSpec()
	}
}
