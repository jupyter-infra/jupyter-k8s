# Dive Deeper

Technical details on the internals of **Jupyter K8s**.

| Section | Covers |
|---------|--------|
| [Workspace Lifecycle](workspace-lifecycle/index) | Conditions, status fields, access probes, idle shutdown |
| [Workspace Storage](workspace-storage/index) | Primary, per-user and per-namespace storage, shared memory |
| [Extension API](extension-api/index) | Architecture, routes, bearer tokens, key rotation |
| [Auth Middleware](authmiddleware/index) | Architecture, routes, JWT cookies, key rotation |
| [Webhooks](webhooks/index) | Defaulting, validation, template constraints, pod exec |

```{toctree}
:hidden:

workspace-lifecycle/index
workspace-storage/index
extension-api/index
authmiddleware/index
webhooks/index
```
