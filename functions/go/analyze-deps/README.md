# analyze-deps

## Overview

<!--mdtogo:Short-->

The `analyze-deps` function reports resources that the package refers to but
does not contain. It never changes resources.

<!--mdtogo-->

Missing resources usually break a package only when it is applied, so it's
useful to find them earlier. Every finding is an error, so the function fails and
a validation pipeline stops.

<!--mdtogo:Long-->

## Usage

This function can be used with any KRM function orchestrator (e.g. kpt). It
doesn't take a functionConfig.

```shell
$ kpt fn render my-pkg --image ghcr.io/kptdev/krm-functions-catalog/analyze-deps:latest
```

### What it checks

- **Namespace:** A resource in a namespace needs a `Namespace` resource with
  that name in the package.
- **ConfigMap and Secret in Deployments and StatefulSets:** A Deployment or
  StatefulSet container, or init container, that reads a ConfigMap or Secret
  through `env` `valueFrom` or `envFrom` needs that ConfigMap or Secret in the
  same namespace. References marked `optional: true` are skipped.
- **`config.kubernetes.io/depends-on`:** Each reference in the annotation needs
  a resource in the package. The annotation is a comma-delimited list, and
  surrounding spaces around each reference are ignored.

A resource reference in `depends-on` has one of these forms. The core group is
written as an empty string:

| Resource scope | Format |
| -------------- | ------ |
| namespace-scoped | `<group>/namespaces/<namespace>/<kind>/<name>` |
| cluster-scoped   | `<group>/<kind>/<name>` |

A `depends-on` entry that doesn't match either form is reported as an error.

### FunctionConfig

The functionConfig is optional. Without one, the function uses the defaults. To
change them, give it a custom resource of kind `AnalyzeDeps`:

- `skipNamespaceCheck`: `true` turns off the check that a resource's namespace
  has a `Namespace` resource in the package. Defaults to `false`. Built-in
  namespaces (`default`, `kube-system`, `kube-public`, `kube-node-lease`) are
  never checked.
- `severity`: `error` (the default) or `warning`. With `warning`, each finding is
  reported as a warning, and the function succeeds.

Every reference is checked, and every finding is reported, before the function
returns. One bad reference doesn't stop the others.

```yaml
apiVersion: fn.kpt.dev/v1alpha1
kind: AnalyzeDeps
metadata:
  name: my-config
skipNamespaceCheck: true
severity: warning
```

<!--mdtogo-->

## Examples

<!--mdtogo:Examples-->

A Deployment in namespace `app` reads the ConfigMap `app-config`, and depends on
the ConfigMap `settings`. If the package contains neither ConfigMap, or a
`Namespace` named `app`, the function fails with three errors:

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: app
  annotations:
    config.kubernetes.io/depends-on: /namespaces/app/ConfigMap/settings
spec:
  template:
    spec:
      containers:
        - name: web
          image: nginx
          envFrom:
            - configMapRef:
                name: app-config
```

<!--mdtogo-->
