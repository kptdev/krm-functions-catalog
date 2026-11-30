// Copyright 2026 The kpt Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package transformer

import (
	"fmt"
	"strings"

	"github.com/kptdev/kpt/api/kubeobject"
	"github.com/kptdev/krm-functions-sdk/go/fn"
)

// dependsOnAnnotation holds a comma-delimited list of resource references.
const dependsOnAnnotation = "config.kubernetes.io/depends-on"

// Values of AnalyzeDeps.Severity.
const (
	severityError   = "error"
	severityWarning = "warning"
)

// builtinNamespaces exist in every cluster, so a resource in one of them never
// needs a Namespace resource in the package.
var builtinNamespaces = map[string]bool{
	"default":         true,
	"kube-system":     true,
	"kube-public":     true,
	"kube-node-lease": true,
}

var _ fn.Runner = &AnalyzeDeps{}

// AnalyzeDeps reports references from the input resources to resources that are
// not in the input. It never changes a resource. The functionConfig is optional.
// By default every finding is an error, so the function fails and a validation
// pipeline stops. A functionConfig of kind AnalyzeDeps can change that.
type AnalyzeDeps struct {
	// SkipNamespaceCheck turns off the check that a resource's namespace has a
	// Namespace resource in the package. Built-in namespaces are never checked.
	SkipNamespaceCheck bool `json:"skipNamespaceCheck,omitempty" yaml:"skipNamespaceCheck,omitempty"`
	// Severity is the severity of each finding: "error" (the default) or "warning".
	// A warning does not fail the function.
	Severity string `json:"severity,omitempty" yaml:"severity,omitempty"`
}

// resourceKey identifies a resource by group, kind, namespace and name. Cluster
// scoped resources have an empty namespace.
type resourceKey struct {
	group     string
	kind      string
	namespace string
	name      string
}

// Run implements fn.Runner. It checks every resource and reports every finding
// before it returns, so one bad reference does not hide the others.
func (a *AnalyzeDeps) Run(_ *fn.Context, _ *kubeobject.KubeObject, items kubeobject.KubeObjects, results *kubeobject.Results) bool {
	severity, err := a.findingSeverity()
	if err != nil {
		results.ErrorE(err)
		return false
	}

	objects := items.WhereNot(kubeobject.IsLocalConfig)

	present := map[resourceKey]bool{}
	for _, o := range objects {
		present[keyOf(o)] = true
	}

	for _, o := range objects {
		refs, malformed := references(o, a.SkipNamespaceCheck)
		for _, ref := range refs {
			if present[ref] {
				continue
			}
			*results = append(*results, kubeobject.ConfigObjectResult(
				fmt.Sprintf("%s not found in the package, but referenced by %s", describeKey(ref), describe(o)),
				o, severity))
		}
		for _, s := range malformed {
			*results = append(*results, kubeobject.ConfigObjectResult(
				fmt.Sprintf("invalid %s reference %q, expected <group>/namespaces/<namespace>/<kind>/<name> or <group>/<kind>/<name>",
					dependsOnAnnotation, s),
				o, severity))
		}
	}
	return results.ExitCode() != 1
}

// findingSeverity returns the severity for findings, from the Severity field.
func (a *AnalyzeDeps) findingSeverity() (kubeobject.Severity, error) {
	switch a.Severity {
	case "", severityError:
		return kubeobject.Error, nil
	case severityWarning:
		return kubeobject.Warning, nil
	}
	return "", fmt.Errorf("invalid severity %q, expected %q or %q", a.Severity, severityError, severityWarning)
}

// references returns the resources that o refers to, and the depends-on entries
// that could not be parsed.
func references(o *kubeobject.KubeObject, skipNamespaceCheck bool) (refs []resourceKey, malformed []string) {
	if ns := o.GetNamespace(); ns != "" && !skipNamespaceCheck && !builtinNamespaces[ns] {
		refs = append(refs, resourceKey{kind: "Namespace", name: ns})
	}
	refs = append(refs, podTemplateRefs(o)...)

	for _, s := range strings.Split(o.GetAnnotation(dependsOnAnnotation), ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		key, ok := parseDependsOn(s)
		if !ok {
			malformed = append(malformed, s)
			continue
		}
		refs = append(refs, key)
	}
	return refs, malformed
}

// podTemplateRefs returns the ConfigMaps and Secrets that the containers of a
// Deployment or StatefulSet read through env and envFrom. Optional references
// are skipped, because Kubernetes allows them to be missing.
func podTemplateRefs(o *kubeobject.KubeObject) []resourceKey {
	group, _ := kubeobject.ParseGroupVersion(o.GetAPIVersion())
	if group != "apps" || (o.GetKind() != "Deployment" && o.GetKind() != "StatefulSet") {
		return nil
	}
	spec := o.GetMap("spec")
	if spec == nil {
		return nil
	}
	template := spec.GetMap("template")
	if template == nil {
		return nil
	}
	podSpec := template.GetMap("spec")
	if podSpec == nil {
		return nil
	}

	ns := o.GetNamespace()
	var refs []resourceKey
	for _, list := range []kubeobject.SliceSubObjects{podSpec.GetSlice("containers"), podSpec.GetSlice("initContainers")} {
		for _, c := range list {
			if c == nil {
				continue
			}
			for _, env := range c.GetSlice("env") {
				if env == nil {
					continue
				}
				valueFrom := env.GetMap("valueFrom")
				if valueFrom == nil {
					continue
				}
				refs = appendIfSet(refs, valueFrom.GetMap("configMapKeyRef"), "ConfigMap", ns)
				refs = appendIfSet(refs, valueFrom.GetMap("secretKeyRef"), "Secret", ns)
			}
			for _, envFrom := range c.GetSlice("envFrom") {
				if envFrom == nil {
					continue
				}
				refs = appendIfSet(refs, envFrom.GetMap("configMapRef"), "ConfigMap", ns)
				refs = appendIfSet(refs, envFrom.GetMap("secretRef"), "Secret", ns)
			}
		}
	}
	return refs
}

// appendIfSet adds a reference to a ConfigMap or Secret, unless the reference is
// optional or has no name.
func appendIfSet(refs []resourceKey, ref *kubeobject.SubObject, kind, namespace string) []resourceKey {
	if ref == nil || ref.GetBool("optional") {
		return refs
	}
	name := ref.GetString("name")
	if name == "" {
		return refs
	}
	return append(refs, resourceKey{kind: kind, namespace: namespace, name: name})
}

// parseDependsOn parses one depends-on reference. The namespaced form is
// <group>/namespaces/<namespace>/<kind>/<name>, and the cluster scoped form is
// <group>/<kind>/<name>. The core group is written as an empty string.
func parseDependsOn(s string) (resourceKey, bool) {
	parts := strings.Split(s, "/")
	switch {
	case len(parts) == 5 && parts[1] == "namespaces":
		key := resourceKey{group: parts[0], namespace: parts[2], kind: parts[3], name: parts[4]}
		return key, key.namespace != "" && key.kind != "" && key.name != ""
	case len(parts) == 3:
		key := resourceKey{group: parts[0], kind: parts[1], name: parts[2]}
		return key, key.kind != "" && key.name != ""
	}
	return resourceKey{}, false
}

// keyOf returns the key that identifies a resource in the input.
func keyOf(o *kubeobject.KubeObject) resourceKey {
	group, _ := kubeobject.ParseGroupVersion(o.GetAPIVersion())
	return resourceKey{group: group, kind: o.GetKind(), namespace: o.GetNamespace(), name: o.GetName()}
}

// describeKey returns a human readable form of a reference, for messages.
func describeKey(k resourceKey) string {
	s := fmt.Sprintf("%s %q", k.kind, k.name)
	if k.namespace != "" {
		s += fmt.Sprintf(" in namespace %q", k.namespace)
	}
	return s
}

// describe returns a human readable form of a resource, for messages.
func describe(o *kubeobject.KubeObject) string {
	return describeKey(keyOf(o))
}
