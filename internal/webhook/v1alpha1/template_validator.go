/*
Copyright (c) Amazon Web Services
Distributed under the terms of the MIT license
*/

package v1alpha1

import (
	"context"
	"fmt"

	"sigs.k8s.io/controller-runtime/pkg/client"

	workspacev1alpha1 "github.com/jupyter-infra/jupyter-k8s/api/v1alpha1"
	"github.com/jupyter-infra/jupyter-k8s/internal/posixidentity"
	workspaceutil "github.com/jupyter-infra/jupyter-k8s/internal/workspace"
)

// TemplateValidator handles template validation for webhooks
type TemplateValidator struct {
	resolver                 *workspaceutil.TemplateResolver
	defaultTemplateNamespace string
	// identity resolves templated identities; nil skips identity validation
	identity *posixidentity.Resolver
}

// NewTemplateValidator creates a new TemplateValidator
func NewTemplateValidator(k8sClient client.Client, defaultTemplateNamespace string) *TemplateValidator {
	return &TemplateValidator{
		resolver:                 workspaceutil.NewTemplateResolver(k8sClient, defaultTemplateNamespace),
		defaultTemplateNamespace: defaultTemplateNamespace,
	}
}

// WithIdentityResolver makes the validator hold workspaces to their template's resolved identity.
func (tv *TemplateValidator) WithIdentityResolver(identity *posixidentity.Resolver) *TemplateValidator {
	tv.identity = identity
	return tv
}

// fetchTemplate retrieves a template using centralized resolver
func (tv *TemplateValidator) fetchTemplate(ctx context.Context, templateRef *workspacev1alpha1.TemplateRef, workspaceNamespace string) (*workspacev1alpha1.WorkspaceTemplate, error) {
	return tv.resolver.ResolveTemplate(ctx, templateRef, workspaceNamespace)
}

// validateTemplateNamespace checks that templateRef.namespace targets an allowed namespace.
// Workspaces can only reference templates from their own namespace or the shared namespace
func (tv *TemplateValidator) validateTemplateNamespace(workspace *workspacev1alpha1.Workspace) error {
	templateNamespace := workspace.Spec.TemplateRef.Namespace
	workspaceNamespace := workspace.Namespace

	if templateNamespace == "" || templateNamespace == workspaceNamespace {
		return nil
	}

	if tv.defaultTemplateNamespace == "" {
		return fmt.Errorf(
			"templateRef.namespace %q is not allowed: templates must be in the workspace namespace %q",
			templateNamespace, workspaceNamespace,
		)
	}

	if templateNamespace == tv.defaultTemplateNamespace {
		return nil
	}

	return fmt.Errorf(
		"templateRef.namespace %q is not allowed: templates must be in the workspace namespace %q or the shared namespace %q",
		templateNamespace, workspaceNamespace, tv.defaultTemplateNamespace,
	)
}

// ValidateNamespaceScope checks only that the workspace's templateRef targets an allowed
// namespace, without fetching the template or evaluating its constraints. The mutating webhook
// uses this to confirm the reference is in scope before stamping a protection finalizer on the
// template, so a finalizer is never added to a template the workspace may not reference. This
// mirrors how the template webhook namespace-checks an access strategy before finalizing it.
func (tv *TemplateValidator) ValidateNamespaceScope(workspace *workspacev1alpha1.Workspace) error {
	if workspace.Spec.TemplateRef == nil {
		return nil
	}
	return tv.validateTemplateNamespace(workspace)
}

// ValidateCreateWorkspace validates workspace against template constraints
func (tv *TemplateValidator) ValidateCreateWorkspace(ctx context.Context, workspace *workspacev1alpha1.Workspace) error {
	if workspace.Spec.TemplateRef == nil {
		return nil
	}

	// Reject templateRef.namespace if it targets a namespace other than the workspace's own ns
	if err := tv.validateTemplateNamespace(workspace); err != nil {
		return err
	}

	template, err := tv.fetchTemplate(ctx, workspace.Spec.TemplateRef, workspace.Namespace)
	if err != nil {
		return err
	}

	var violations []TemplateViolation

	// Validate image
	if workspace.Spec.Image != "" {
		if violation := validateImageAllowed(workspace.Spec.Image, template); violation != nil {
			violations = append(violations, *violation)
		}
	}

	// Validate resources
	if workspace.Spec.Resources != nil {
		if resourceViolations := validateResourceBounds(*workspace.Spec.Resources, template); len(resourceViolations) > 0 {
			violations = append(violations, resourceViolations...)
		}
	}

	// Only validate storage if it changed
	if workspace.Spec.Storage != nil && !workspace.Spec.Storage.Size.IsZero() {
		if violation := validateStorageSize(workspace.Spec.Storage.Size, template); violation != nil {
			violations = append(violations, *violation)
		}
	}

	// Resolve the template's identity templates for the workspace's owner and namespace: the security
	// contexts below, and the default volumes' subPaths here.
	identity, identityViolations := tv.resolveIdentity(ctx, workspace, template)

	// Validate secondary storage volumes, and volumes against the template's default volumes when the
	// template locks them, both against the default volumes as resolved for the workspace. A template
	// with subPath templates that do not resolve has no default volumes to compare with: the identity
	// violations reject the workspace.
	if defaults, ok := resolvedDefaultVolumes(template, identity); ok {
		if violation := validateSecondaryStoragesAgainst(workspace.Spec.Volumes, template, defaults); violation != nil {
			violations = append(violations, *violation)
		}
		violations = append(violations, validateLockedVolumesAgainst(workspace, template, defaults)...)
	}

	// Validate shared memory against the template's override policy, for the operator's volume and for
	// any volume the workspace mounts at /dev/shm itself
	if sharedMemoryViolations := validateSharedMemory(workspace, template); len(sharedMemoryViolations) > 0 {
		violations = append(violations, sharedMemoryViolations...)
	}
	if volumeViolations := validateSharedMemoryVolumes(workspace, template); len(volumeViolations) > 0 {
		violations = append(violations, volumeViolations...)
	}

	// Validate access type, ownership type and security contexts against the template's pins
	violations = append(violations, validatePinnedSharingTypes(workspace, template)...)
	if identity != nil {
		violations = append(violations, validatePinnedSecurityContextsAgainst(workspace, template, identity.Pod, identity.Container)...)
		violations = append(violations, validateIdentity(workspace, identity)...)
	} else if len(identityViolations) > 0 {
		violations = append(violations, identityViolations...)
	} else {
		violations = append(violations, validatePinnedSecurityContexts(workspace, template)...)
	}

	// Validate init containers
	if violation := validateInitContainers(workspace.Spec.InitContainers, template); violation != nil {
		violations = append(violations, *violation)
	}

	// Validate label requirements
	if labelViolations := validateLabelRequirements(workspace, template); len(labelViolations) > 0 {
		violations = append(violations, labelViolations...)
	}

	// Validate env requirements
	if envViolations := validateEnvRequirements(workspace, template); len(envViolations) > 0 {
		violations = append(violations, envViolations...)
	}

	// Validate idle shutdown against the template's override policy
	if idleViolations := validateIdleShutdownOverrides(workspace, template); len(idleViolations) > 0 {
		violations = append(violations, idleViolations...)
	}

	if len(violations) > 0 {
		return fmt.Errorf("workspace violates template '%s' constraints: %s", workspace.Spec.TemplateRef.Name, formatViolations(violations))
	}

	return nil
}

// ValidateUpdateWorkspace validates entire spec when any spec field changes (Kubernetes best practice)
// Handles templateRef lifecycle: added, deleted, changed, unchanged
func (tv *TemplateValidator) ValidateUpdateWorkspace(ctx context.Context, oldWorkspace, newWorkspace *workspacev1alpha1.Workspace) error {
	oldTemplateRef := oldWorkspace.Spec.TemplateRef
	newTemplateRef := newWorkspace.Spec.TemplateRef

	// Detect templateRef transitions
	templateRefDeleted := oldTemplateRef != nil && newTemplateRef == nil
	templateRefAdded := oldTemplateRef == nil && newTemplateRef != nil
	templateRefChanged := oldTemplateRef != nil && newTemplateRef != nil && oldTemplateRef.Name != newTemplateRef.Name

	// Case 1: TemplateRef deleted (template → standalone)
	// Removing constraints is always safe - no validation needed
	if templateRefDeleted {
		workspacelog.Info("TemplateRef deleted, allowing transition to standalone workspace", "workspace", newWorkspace.Name)
		return nil
	}

	// Case 2: TemplateRef changed (template A → template B)
	// Must validate entire spec against NEW template
	if templateRefChanged {
		workspacelog.Info("TemplateRef changed, validating against new template",
			"workspace", newWorkspace.Name,
			"oldTemplate", oldTemplateRef.Name,
			"newTemplate", newTemplateRef.Name)
		return tv.ValidateCreateWorkspace(ctx, newWorkspace)
	}

	// Case 3: TemplateRef added (standalone → template)
	// Validate entire spec against template
	if templateRefAdded {
		workspacelog.Info("TemplateRef added, validating against template", "workspace", newWorkspace.Name)
		return tv.ValidateCreateWorkspace(ctx, newWorkspace)
	}

	// Case 4: No templateRef in both old and new
	// No template constraints to validate
	if newTemplateRef == nil {
		return nil
	}

	// Case 5: TemplateRef unchanged - check other conditions

	// Check if any spec field changed
	if !specChanged(&oldWorkspace.Spec, &newWorkspace.Spec) {
		// No spec changes - skip validation (metadata-only update)
		return nil
	}

	// Special case: If ONLY DesiredStatus changed to Stopped, allow without validation
	// This enables users to stop workspaces without validation (emergency shutdown, cost savings)
	// However, if other spec fields also changed, those changes must be validated
	if isStopOnly(oldWorkspace, newWorkspace) {
		workspacelog.Info("Allowing workspace stop without template validation (status-only change)", "workspace", newWorkspace.Name)
		return nil
	}

	// Spec changed with same template - validate ENTIRE spec against template
	// This follows Kubernetes best practices: admission webhooks validate desired state, not deltas
	// This includes cases where stopping + other changes occur simultaneously
	workspacelog.Info("Spec changed, validating entire workspace against template", "workspace", newWorkspace.Name)
	return tv.ValidateCreateWorkspace(ctx, newWorkspace)
}

// resolvedDefaultVolumes returns the template's default volumes as resolved for a workspace; false
// when their subPaths hold templates and identity is nil, unresolved.
func resolvedDefaultVolumes(
	template *workspacev1alpha1.WorkspaceTemplate, identity *posixidentity.Identity,
) ([]workspacev1alpha1.VolumeSpec, bool) {
	if !template.Spec.HasVolumeTemplates() {
		return templateDefaultVolumes(template), true
	}
	if identity == nil {
		return nil, false
	}
	return identity.Volumes, true
}

// formatViolations formats template violations into a readable error message
func formatViolations(violations []TemplateViolation) string {
	if len(violations) == 0 {
		return ""
	}
	if len(violations) == 1 {
		return violations[0].Message
	}

	msg := fmt.Sprintf("%d violations: ", len(violations))
	for i, v := range violations {
		if i > 0 {
			msg += "; "
		}
		msg += v.Message
	}
	return msg
}
