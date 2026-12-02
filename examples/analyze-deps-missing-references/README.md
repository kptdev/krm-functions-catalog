---
parent_function: "analyze-deps"
---
# analyze-deps: Missing References

### Overview

This example demonstrates how [`analyze-deps`] reports references to resources
that the package doesn't contain.

### Fetch the example package

Get the example package by running the following commands:

```shell
$ kpt pkg get https://github.com/kptdev/krm-functions-catalog/tree/main/examples/analyze-deps-missing-references
```

The following is the `Kptfile` in this example:

```yaml
apiVersion: kpt.dev/v1
kind: Kptfile
metadata:
  name: example
  annotations:
    config.kubernetes.io/local-config: "true"
pipeline:
  validators:
    - image: ghcr.io/kptdev/krm-functions-catalog/analyze-deps:latest
```

The package has a namespace `app`, a Secret `db-secret`, and a Deployment `web`.
The Deployment refers to:

- the ConfigMap `app-config`, through `envFrom`, which is not in the package
- the ConfigMap `settings` and the Secret `db-secret`, through the
  `config.kubernetes.io/depends-on` annotation. The ConfigMap `settings` is not
  in the package.

### Function invocation

Run the function:

```shell
$ kpt fn render analyze-deps-missing-references --results-dir /tmp
```

### Expected result

The function fails. Let's take a look at the structured results in
`/tmp/results.yaml`:

```yaml
apiVersion: kpt.dev/v1
kind: FunctionResultList
metadata:
  name: fnresults
exitCode: 1
items:
  - image: ghcr.io/kptdev/krm-functions-catalog/analyze-deps:latest
    stderr: 'failed to evaluate function: error: function failure'
    exitCode: 1
    results:
      - message: ConfigMap "app-config" in namespace "app" not found in the package, but referenced by Deployment "web" in namespace "app"
        severity: error
        resourceRef:
          apiVersion: apps/v1
          kind: Deployment
          name: web
          namespace: app
        file:
          path: resources.yaml
          index: 2
      - message: ConfigMap "settings" in namespace "app" not found in the package, but referenced by Deployment "web" in namespace "app"
        severity: error
        resourceRef:
          apiVersion: apps/v1
          kind: Deployment
          name: web
          namespace: app
        file:
          path: resources.yaml
          index: 2
```

Each missing reference is reported, so both errors are listed.

To pass validation, add the ConfigMaps `app-config` and `settings` to
`resources.yaml`, in namespace `app`. Rerun the command, and it will succeed.

[`analyze-deps`]: https://github.com/kptdev/krm-functions-catalog/tree/main/functions/go/analyze-deps
