# Workspace Storage

A workspace mounts its own claim, a memory-backed `/dev/shm`, and optionally claims it shares with other workspaces. On a shared claim, a template can mount a directory per user or per namespace.

| Page | Covers |
|------|--------|
| [Primary storage](primary) | The workspace's own claim: size, class, template bounds |
| [Per-user storage](per-user) | A private directory per user on a claim every user shares |
| [Per-namespace storage](per-namespace) | A team directory per namespace on a shared claim |
| [Shared memory](shared-memory) | The `/dev/shm` volume and its template policy |

## Locking shared volumes

A workspace allowed to add volumes or init containers can mount any claim of its namespace, at any `subPath`, as any uid its security context allows. A template that offers a shared claim safely closes each of these paths:

| Setting | Effect |
|---------|--------|
| `volumeOverrides: {allow: false}` | Workspaces keep each of the template's `defaultVolumes` unchanged |
| `allowSecondaryStorages: false` | Workspaces add no volume beyond the template's |
| `allowCustomInitContainers: false` | Only the template's `defaultInitContainers` run, and they mount what the template says |
| `podSecurityContextOverrides` and `containerSecurityContextOverrides` with `allow: false` | Workspaces run as the template's uid and groups |

```{warning}
A lock covers the template's own workspaces only. Apply the same settings to every template a namespace's workspaces can reference, and reject workspaces without a `templateRef`, for example with a ValidatingAdmissionPolicy as described in [Bounds](../../concepts/templates/bounds.md).
```

The admission webhook enforces locks lazily, on workspace create and update. A template edit does not change existing workspaces: the webhook rejects their next update, other than a stop, until it matches the template.

```{toctree}
:hidden:

primary
per-user
per-namespace
shared-memory
```
