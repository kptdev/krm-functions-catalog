---
parent_function: "analyze-deps"
---
# analyze-deps: Simple Example

### Overview

This example demonstrates how to run the [`analyze-deps`] function to check that
a package contains everything its resources refer to.

### Fetch the example package

Get the example package by running the following commands:

```shell
$ kpt pkg get https://github.com/kptdev/krm-functions-catalog/tree/main/examples/analyze-deps-simple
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

The package has a `Deployment` named `web` in namespace `app`. It refers to:

- the namespace `app`, which is in the package
- the ConfigMap `app-config`, through `envFrom`
- the Secret `db-secret`, through `env`
- the ConfigMap `settings` and the Secret `db-secret`, through the
  `config.kubernetes.io/depends-on` annotation. The annotation is a
  comma-delimited list.

Every one of these exists in the package, so the function has nothing to report.

### Function invocation

Run the function:

```shell
$ kpt fn render analyze-deps-simple --results-dir /tmp
```

### Expected result

The function succeeds and reports no findings. The `/tmp/results.yaml` file has
no errors.

[`analyze-deps`]: https://github.com/kptdev/krm-functions-catalog/tree/main/functions/go/analyze-deps
