# Bounds

Templates can enforce constraints that prevent workspace users from creating or updating a workspace that exceeds resource limits or uses unauthorized configurations.

Note that these bounds only apply to a workspace that references the template.

To prevent workspace users from creating arbitrary workspaces, cluster administrators can combine two mechanisms:

1. **Shared namespace with a default template** — configure a {ref}`default template <default-template-resolution>` in the shared namespace. The [workspace mutating webhook](../../dive-deeper/webhooks/workspace-defaults.md) automatically assigns it to any workspace created without an explicit `templateRef`. This is the recommended approach for enterprise clusters.

2. **ValidationAdmissionPolicy** — for stricter enforcement, write a [ValidatingAdmissionPolicy](https://kubernetes.io/docs/reference/access-authn-authz/validating-admission-policy/) that rejects any workspace without a `templateRef`. This is a more DIY approach that gives administrators full control over the validation logic using CEL expressions.

The two approaches can be combined: the default template covers the common case, while the admission policy acts as a safety net rejecting workspaces that attempt to bypass the mutating webhook.

## Resource bounds

The `resourceBounds` field defines min/max ranges for any Kubernetes resource type:

```yaml
spec:
  resourceBounds:
    resources:
      cpu:
        min: "500m"
        max: "8"
      memory:
        min: "1Gi"
        max: "32Gi"
      nvidia.com/gpu:
        min: "0"
        max: "4"
```

If a workspace requests resources outside these ranges, the **[workspace validating webhook](../../dive-deeper/webhooks/workspace-validation.md)** rejects the request.

## Image restrictions

| Field | Effect |
|-------|--------|
| `allowedImages` | Only images in this list are accepted |
| `allowCustomImages: true` | Any image is accepted (overrides the list) |
| Neither set | Only `defaultImage` is allowed |

## Security restrictions

| Field | Effect when `false` |
|-------|--------|
| `allowCustomAccessType` | `spec.accessType` must equal `defaultAccessType` |
| `allowCustomOwnershipType` | `spec.ownershipType` must equal `defaultOwnershipType` |
| `podSecurityContextOverrides.allow` | `spec.podSecurityContext` must equal `defaultPodSecurityContext`, or be unset if the template has none |
| `containerSecurityContextOverrides.allow` | `spec.containerSecurityContext` must equal `defaultContainerSecurityContext`, or be unset if the template has none |

```{note}
`defaultAccessType` and `defaultOwnershipType` both default to `Public`. To keep workspaces private, set both defaults to `OwnerOnly` and pin them.
```

```yaml
spec:
  defaultAccessType: OwnerOnly
  defaultOwnershipType: OwnerOnly
  allowCustomAccessType: false
  allowCustomOwnershipType: false
```

Identity fields that a template's security context defaults set with a Go template must always equal their resolved values, whatever these policies allow; see [POSIX identity](posix-identity.md).

```{note}
The security context pins apply to the main container only. Init containers carry their own `securityContext`, so templates relying on these pins should keep `allowCustomInitContainers: false`.
```

## Storage bounds

```yaml
spec:
  primaryStorage:
    minSize: 5Gi
    maxSize: 100Gi
```

## Idle shutdown bounds

```yaml
spec:
  idleShutdownOverrides:
    allow: true
    minIdleTimeoutInMinutes: 15
    maxIdleTimeoutInMinutes: 480
```

`allow` controls whether workspace users may disable idle shutdown.
- when set to `false`: the workspace idle shutdown config must match the template's defaults exactly, except that `idleTimeoutInMinutes` may vary within certain bounds (see below).
- when set to `true`: workspaces may disable idle shutdown, or vary any field of `idleShutdown`.

```{note}
`idleShutdown.detection` settings are deeply tied to the application running in the workspace. Misconfiguring the `idleShutdown.detection` field of a workspace may prevent the operator from shutting down idle workspaces. If workspace users are not familiar with such settings, it is safer to set `allow: false`.
```

The `minIdleTimeoutInMinutes` and `maxIdleTimeoutInMinutes` are always enforced:
- with `allow: false`: a workspace may set its own idle timeout within these bounds; if `min` and/or `max` is omitted, the implicit lower or upper bound is the template's default.
- with `allow: true`: a workspace that enables idle shutdown must set its timeout within these bounds; if `min` and/or `max` is omitted, that side is unbounded.

## Environment and label requirements

Templates can require specific environment variables or labels with regex validation:

```yaml
spec:
  envRequirements:
    - name: TEAM_ID
      required: true
      regex: "^team-[a-z0-9]+$"
  labelRequirements:
    - key: cost-center
      required: true
```

## Shared memory

A template's `sharedMemoryOverrides` controls whether workspaces may change the `/dev/shm` setting that `defaultSharedMemory` gives them (`allow`). With `allow: false` a workspace must keep the template's setting.

```{note}
Volumes that an access strategy or integration template mounts at `/dev/shm` are not subject to template bounds and take precedence over the volume of **Jupyter K8s**.
```

See [Shared memory](../../dive-deeper/workspace-storage/shared-memory.md).

## Volumes

A template's `volumeOverrides` controls whether workspaces may drop or change the volumes that `defaultVolumes` gives them (`allow`). With `allow: false` a workspace must keep every default volume unchanged, with `subPath` templates resolved for the workspace.

To prevent workspace users from bypassing this lock:

- set `allowSecondaryStorages: false`, since otherwise a workspace can add its own volume on a default volume's claim, for example without the `subPath`;
- keep `allowCustomInitContainers: false`, since an init container mounts any pod volume at any `subPath`.

See [Locking shared volumes](../../dive-deeper/workspace-storage/index.md#locking-shared-volumes).

## Enforcement model

The **[workspace validating webhook](../../dive-deeper/webhooks/workspace-validation.md)** enforces the bounds **lazily** — only during workspace CREATE and UPDATE operations.

Said another way, template changes do not trigger proactive re-validation of running workspaces.

```{note}
It is **always** possible to stop a workspace, even if the `workspace.spec` no longer respects the latest bounds of the template it references.
```
