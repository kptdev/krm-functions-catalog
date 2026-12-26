// Copyright 2022-2026 The kpt Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package set_namespace

import (
	"fmt"
	"strings"

	fnresult "github.com/kptdev/kpt/api/fnresult/v1"
	"github.com/kptdev/kpt/api/kubeobject"
	schema "github.com/kptdev/kpt/api/schema/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
)

// Run provides the main workflow to update the ResourceList.Items "namespace" value.
func Run(rl *kubeobject.ResourceList) (bool, error) {
	tc := SetNamespace{}
	// Get "namespace" arguments from FunctionConfig
	err := tc.Config(rl.FunctionConfig)
	if err != nil {
		rl.Results = append(rl.Results, kubeobject.ErrorConfigObjectResult(err, rl.FunctionConfig))
		return false, nil
	}
	// Update "namespace" to the proper resources.
	results := tc.Transform(rl.Items)
	rl.Results = append(rl.Results, results...)
	return true, nil
}

// TODO: Define TypeMeta and ObjectMeta in go/fn module. This types could be merged with fn.ResourceIdentifier.
type TypeMeta struct {
	// APIVersion is the apiVersion field of a Resource
	APIVersion string `json:"apiVersion,omitempty" yaml:"apiVersion,omitempty"`
	// Kind is the kind field of a Resource
	Kind string `json:"kind,omitempty" yaml:"kind,omitempty"`
}

type ObjectMeta struct {
	// Name is the metadata.name field of a Resource
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
	// Namespace is the metadata.namespace field of a Resource
	Namespace string `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	// Labels is the metadata.labels field of a Resource
	Labels map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`
	// Annotations is the metadata.annotations field of a Resource.
	Annotations map[string]string `json:"annotations,omitempty" yaml:"annotations,omitempty"`
}

// SetNamespace defines structs to parse KRM resource "SetNamespace" (the custom function config) and "ConfigMap" data.
// it provides the method "Config" to read the function configs from ResourceList.FunctionConfig
// it provides the method "Transform" to change the "namespace" and update the "config.kubernetes.io/depends-on" annotation.
type SetNamespace struct {
	TypeMeta         `json:",inline" yaml:",inline"`
	ObjectMeta       `json:"metadata,omitempty" yaml:"metadata,omitempty"`
	NewNamespace     string `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	NamespaceMatcher string `json:"namespaceMatcher,omitempty" yaml:"namespaceMatcher,omitempty"`
}

// Config gets the new namespace from FunctionConfig. It accepts three types of FunctionConfig:
// 1. A ConfigMap object's .data.namespace
// 2. A ConfigMap named "kptfile.kpt.dev" object's .data.name
// 3. A SetNamespace object's .namespace
func (p *SetNamespace) Config(o *kubeobject.KubeObject) error {
	switch {
	case o.IsEmpty():
		return fmt.Errorf("FunctionConfig is missing. Expect `ConfigMap.v1` or `%s.%s.%s`",
			fnConfigKind, fnConfigVersion, fnConfigGroup)
	case o.IsGroupVersionKind(schema.GroupVersionKind{Group: "", Version: "v1", Kind: "ConfigMap"}):
		var cm corev1.ConfigMap
		if o.As(&cm) != nil {
			return fmt.Errorf("failed to parse FunctionConfig as ConfigMap")
		}
		p.NamespaceMatcher = cm.Data["namespaceMatcher"]
		if cm.Data["namespace"] != "" {
			p.NewNamespace = cm.Data["namespace"]
			return nil
		}
		if cm.Data["name"] != "" && cm.Name == builtinConfigMapName {
			p.NewNamespace = cm.Data["name"]
			return nil
		}
		if p.Name == builtinConfigMapName {
			return fmt.Errorf("`data.name` should not be empty")
		}
		return fmt.Errorf("`data.namespace` should not be empty")
	case o.IsGroupVersionKind(schema.GroupVersionKind{
		Group: fnConfigGroup, Version: fnConfigVersion, Kind: fnConfigKind,
	}):
		if o.As(&p) != nil {
			return fmt.Errorf("failed to parse FunctionConfig as %s.%s.%s", fnConfigGroup, fnConfigVersion, fnConfigKind)
		}
		if p.NewNamespace == "" {
			return fmt.Errorf("`namespace` should not be empty")
		}
	default:
		return fmt.Errorf("unknown functionConfig Kind=%v ApiVersion=%v, expect `ConfigMap.v1` or `%s.%s.%s`",
			o.GetKind(), o.GetAPIVersion(), fnConfigKind, fnConfigVersion, fnConfigGroup)
	}
	return nil
}

// Transform contains two workflows to replace the "namespace" fields
// 1. replace a matching namespace via "namespaceMatcher" config
// 2. replace all namespaces with origin constraints.
func (p *SetNamespace) Transform(objects kubeobject.KubeObjects) []*fnresult.ResultItem {
	var results []*fnresult.ResultItem

	// Skip local resource which `kpt live apply` skips.
	objects = objects.WhereNot(func(o *kubeobject.KubeObject) bool { return o.IsLocalConfig() })

	// Store resources' GKNN before the namespace change. This map will be used to determine whether a resource which other
	// resources depends on has its namespace changes.
	dependsOnMap := MapGKNNBeforeChange(objects)

	// Only replace matching namespace. This allows the resourcelist.items to have more than one origin namespace value.
	if p.NamespaceMatcher != "" {
		return append(results, ReplaceNamespace(objects, p.NewNamespace, dependsOnMap, p.NamespaceMatcher)...)
	}

	// Replace all namespaces. This requires the resource origin namespace to be the same.
	results = append(results, ReplaceNamespace(objects, p.NewNamespace, dependsOnMap)...)
	return results
}

// ReplaceNamespace provides the actual workflow to replace the namespace, update depends-on anntations and
// add the result messages.
func ReplaceNamespace(objects kubeobject.KubeObjects, newNs string, dependsOnMap map[string]struct{}, nsMatcher ...string) []*fnresult.ResultItem {
	results, count, oldNss := WalkAndReplace(objects, newNs, nsMatcher...)
	results = AddSummaryResult(results, count, newNs, oldNss...)

	// Update the depends-on annotation.
	dependsOnCount, oldAnnoNss := UpdateAnnotation(objects, dependsOnMap, newNs, nsMatcher...)
	results = AddAnnotationResult(results, dependsOnCount, newNs, oldAnnoNss...)
	return results
}

// ListAllOrigins adds the constraints for general replacement.
// If a resource does not have upstream origin, it gives warnings (the resource will still be updated).
func ListAllOrigins(objects kubeobject.KubeObjects) ([]string, []*fnresult.ResultItem, error) {
	var results []*fnresult.ResultItem
	originNss := sets.NewString()
	for _, o := range objects {
		if o.HasUpstreamOrigin() {
			origin, err := o.GetOriginID()
			if err != nil {
				continue
			}
			if o.IsClusterScoped() {
				continue
			}
			if origin.Namespace == kubeobject.UnknownNamespace {
				// This should rarely happen.
				return nil, nil, fmt.Errorf("%v is namespace-scoped, but has cluster-scoped or unknown scoped origin %v",
					o.ShortString(), origin.String())
			}
			originNss.Insert(origin.Namespace)
		} else {
			results = append(results, kubeobject.GeneralResult(fmt.Sprintf(
				"%v does not have upstream origin.", o.ShortString()), framework.Warning))
		}
	}
	return originNss.List(), results, nil
}

// WalkAndReplace iterate each KRM resource and updates the "namespace" fields.
func WalkAndReplace(objects kubeobject.KubeObjects, newNs string, matchers ...string) ([]*fnresult.ResultItem, int, []string) {
	count := 0
	oldnss := sets.NewString()
	var results []*fnresult.ResultItem
	VisitAll(objects, func(origin string, currentPtr *string, idStr ...string) {
		// Skip if the resource is a cluster scoped or unknown scoped resource.
		if origin == kubeobject.UnknownNamespace {
			return
		}
		if *currentPtr == "" {
			*currentPtr = kubeobject.DefaultNamespace
		}
		if *currentPtr == newNs {
			return
		}
		// matcher not given, update all.
		change := false
		if len(matchers) == 0 {
			change = true
		} else {
			for i := range matchers {
				if matchers[i] == origin {
					results = append(
						results, kubeobject.GeneralResult(fmt.Sprintf("%s has matching origin %s", idStr, origin), framework.Info))
				}
				if matchers[i] == *currentPtr || matchers[i] == origin {
					change = true
				}
			}
		}
		if change {
			oldnss.Insert(*currentPtr)
			*currentPtr = newNs
			count += 1
		}
	})
	return results, count, oldnss.List()
}

// VisitAll applies "visitor" function to both namespace scoped and cluster scoped resource.
func VisitAll(objects kubeobject.KubeObjects, visitor func(origin string, currentPtr *string, idStr ...string)) {
	VisitSpecialClusterResource(objects, visitor)
	VisitBindingSubjects(objects, visitor)
	VisitNamespaceResource(objects, visitor)
}

// VisitSpecialClusterResource applies "visitor" function to some special cluster-scoped resource that
// have sub fields meaning "namespace".
func VisitSpecialClusterResource(objects kubeobject.KubeObjects, visitor func(origin string, currentPtr *string, idStr ...string)) {
	clusterScoped := objects.Where(func(o *kubeobject.KubeObject) bool { return o.IsClusterScoped() })
	for _, o := range clusterScoped {
		switch {
		case o.IsGroupVersionKind(schema.GroupVersionKind{Group: "", Version: "v1", Kind: "Namespace"}):
			nsPtr := new(o.GetName())
			origin, err := o.GetOriginID()
			if err != nil {
				origin.Name = ""
			}
			visitor(origin.Name, nsPtr, o.ShortString())
			_ = o.SetName(*nsPtr)
		case o.IsGroupVersionKind(schema.GroupVersionKind{
			Group: "apiextensions.k8s.io", Version: "v1", Kind: "CustomResourceDefinition",
		}):
			strategy, found, _ := o.NestedString("spec", "conversion", "strategy")
			if !found || strategy != "Webhook" {
				break
			}
			if _, found, _ := o.NestedString("spec", "conversion", "webhook", "clientConfig", "service", "name"); !found {
				break
			}
			nsPtr := new(NestedStringOrDie(o, "spec", "conversion", "webhook", "clientConfig", "service", "namespace"))
			visitor("", nsPtr)
			SetNestedStringOrDie(&o.SubObject, *nsPtr, "spec", "conversion", "webhook", "clientConfig", "service", "namespace")
		case o.IsGroupVersionKind(schema.GroupVersionKind{
			Group: "apiregistration.k8s.io", Version: "v1", Kind: "APIService",
		}):
			if _, found, _ := o.NestedString("spec", "service", "name"); !found {
				break
			}
			nsPtr := new(NestedStringOrDie(o, "spec", "service", "namespace"))
			visitor("", nsPtr)
			SetNestedStringOrDie(&o.SubObject, *nsPtr, "spec", "service", "namespace")
		default:
			// skip the cluster scoped resource
		}
	}
}

// VisitBindingSubjects applies "visitor" function to the "namespace" field of RoleBinding and ClusterRoleBinding
// subjects. A RoleBinding is namespace scoped, so the subjects are visited regardless of the resource scope.
func VisitBindingSubjects(objects kubeobject.KubeObjects, visitor func(origin string, currentPtr *string, idStr ...string)) {
	for _, o := range objects {
		if o.GetKind() != "ClusterRoleBinding" && o.GetKind() != "RoleBinding" {
			continue
		}
		subjects := o.GetSlice("subjects")
		for _, s := range subjects {
			if namespace, found, _ := s.NestedString("namespace"); found {
				nsPtr := &namespace
				visitor("", nsPtr)
				SetNestedStringOrDie(s, *nsPtr, "namespace")
			}
		}
	}
}

// VisitNamespaceResource applies "visitor" to namespace-scoped resource.
// We made a hypothesis here that if a unknown scoped resource has a non-empty metadata.namespace, the resource will be
// treated as namespace scoped.
func VisitNamespaceResource(objects kubeobject.KubeObjects, visitor func(origin string, currentPtr *string, idStr ...string)) {
	namespaceScoped := objects.Where(func(o *kubeobject.KubeObject) bool { return o.IsNamespaceScoped() })
	for _, o := range namespaceScoped {
		nsPtr := new(o.GetNamespace())
		origin, err := o.GetOriginID()
		if err != nil {
			origin.Namespace = kubeobject.UnknownNamespace
		}
		visitor(origin.Namespace, nsPtr, o.ShortString())
		_ = o.SetNamespace(*nsPtr)
	}
}

// MapGKNNBeforeChange stores each namespace-scoped resource's Group, Kind, Namespace and Name.
// This map will be used later to align the depends-on annotation.
func MapGKNNBeforeChange(objects kubeobject.KubeObjects) map[string]struct{} {
	dependsOnMap := map[string]struct{}{}
	for _, o := range objects {
		id := o.GetID()
		if id.Namespace == kubeobject.UnknownNamespace {
			continue
		}
		dependsOnMap[nsScopedDependsOnFromId(id)] = struct{}{}
	}
	return dependsOnMap
}

// hasDependsOnAnnotation checks whether a resource has namespace-scoped depends-on annotation.
func hasNamespaceScopedDependsOnAnnotation(o *kubeobject.KubeObject) bool {
	return o.GetAnnotations()[dependsOnAnnotation] != "" && namespacedResourcePattern.MatchString(
		o.GetAnnotations()[dependsOnAnnotation])
}

// UpdateAnnotation updates the depends-on annotations whose referred resources are updated.
func UpdateAnnotation(objects kubeobject.KubeObjects, dependsOnMap map[string]struct{}, newNs string, matchers ...string) (int, []string) {
	count := 0
	oldNss := sets.NewString()
	for _, o := range objects.Where(hasNamespaceScopedDependsOnAnnotation) {
		segments := strings.Split(o.GetAnnotations()[dependsOnAnnotation], "/")
		if _, ok := dependsOnMap[o.GetAnnotations()[dependsOnAnnotation]]; ok {
			if segments[namespaceIdx] == newNs {
				continue
			}
			change := false
			if len(matchers) == 0 {
				change = true
			} else {
				for i := range matchers {
					if matchers[i] == segments[namespaceIdx] {
						change = true
					}
				}
			}
			if change {
				oldNss.Insert(segments[namespaceIdx])
				segments[namespaceIdx] = newNs
				count += 1
				newAnnotation := strings.Join(segments, "/")
				_ = o.SetAnnotation(dependsOnAnnotation, newAnnotation)
			}
		}
	}
	return count, oldNss.List()
}

// AddSummaryResult provides a user friendly message to summarize the namespace change.
func AddSummaryResult(results []*fnresult.ResultItem, count int, newNs string, oldNss ...string) []*fnresult.ResultItem {
	if count == 0 {
		return append(results, kubeobject.GeneralResult(
			fmt.Sprintf("all matching namespaces are already %q. no value changed", newNs), framework.Info))
	}
	return append(results, kubeobject.GeneralResult(fmt.Sprintf("namespace %v updated to %q, %d value(s) changed",
		oldNss, newNs, count), framework.Info))
}

// AddAnnotationResult provides a user friendly message to summarize the depends-on annotation change.
func AddAnnotationResult(results []*fnresult.ResultItem, count int, newNs string, oldNss ...string) []*fnresult.ResultItem {
	if count == 0 {
		return append(results, kubeobject.GeneralResult(
			"all `depends-on` annotations are up-to-date. no `namespace` changed", framework.Info))
	}
	return append(results, kubeobject.GeneralResult(fmt.Sprintf("`depends-on` annotation namespace %v updated to %q, %d value(s) changed",
		oldNss, newNs, count), framework.Info))
}
