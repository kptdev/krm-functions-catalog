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

package set_namespace

import (
	"slices"
	"testing"

	"github.com/kptdev/kpt/api/kubeobject"
)

func TestRunUpdatesBindingSubjects(t *testing.T) {
	t.Parallel()

	// noNamespace stands for a subject which does not have the "namespace" field.
	const noNamespace = "<none>"
	const replaceAll = `
apiVersion: v1
kind: ConfigMap
metadata:
  name: fn-config
data:
  namespace: prod
`
	const replaceMatching = `
apiVersion: v1
kind: ConfigMap
metadata:
  name: fn-config
data:
  namespace: prod
  namespaceMatcher: example
`

	testCases := map[string]struct {
		config                    string
		binding                   string
		expectedNamespace         string
		expectedSubjectNamespaces []string
	}{
		"RoleBinding": {
			config: replaceAll,
			binding: `
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: app
  namespace: example
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: app
subjects:
- kind: ServiceAccount
  name: app
  namespace: example
`,
			expectedNamespace:         "prod",
			expectedSubjectNamespaces: []string{"prod"},
		},
		"RoleBinding with a subject which has no namespace": {
			config: replaceAll,
			binding: `
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: app
  namespace: example
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: app
subjects:
- apiGroup: rbac.authorization.k8s.io
  kind: Group
  name: app-admins
- kind: ServiceAccount
  name: app
  namespace: example
`,
			expectedNamespace:         "prod",
			expectedSubjectNamespaces: []string{noNamespace, "prod"},
		},
		"RoleBinding with namespaceMatcher": {
			config: replaceMatching,
			binding: `
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: app
  namespace: example
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: app
subjects:
- kind: ServiceAccount
  name: app
  namespace: example
- kind: ServiceAccount
  name: prometheus
  namespace: monitoring
`,
			expectedNamespace:         "prod",
			expectedSubjectNamespaces: []string{"prod", "monitoring"},
		},
		"ClusterRoleBinding": {
			config: replaceAll,
			binding: `
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: app
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: app
subjects:
- kind: ServiceAccount
  name: app
  namespace: example
`,
			expectedNamespace:         "",
			expectedSubjectNamespaces: []string{"prod"},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			config, err := kubeobject.ParseKubeObject([]byte(tc.config))
			if err != nil {
				t.Fatalf("failed to parse functionConfig: %v", err)
			}
			binding, err := kubeobject.ParseKubeObject([]byte(tc.binding))
			if err != nil {
				t.Fatalf("failed to parse binding: %v", err)
			}
			rl := &kubeobject.ResourceList{
				Items:          kubeobject.KubeObjects{binding},
				FunctionConfig: config,
			}

			ok, err := Run(rl)
			if err != nil || !ok {
				t.Fatalf("Run failed: ok=%v, err=%v, results=%v", ok, err, rl.Results)
			}

			if got := binding.GetNamespace(); got != tc.expectedNamespace {
				t.Errorf("metadata.namespace: got %q, expected %q", got, tc.expectedNamespace)
			}
			var got []string
			for _, s := range binding.GetSlice("subjects") {
				namespace, found, _ := s.NestedString("namespace")
				if !found {
					namespace = noNamespace
				}
				got = append(got, namespace)
			}
			if !slices.Equal(got, tc.expectedSubjectNamespaces) {
				t.Errorf("subjects namespaces: got %q, expected %q", got, tc.expectedSubjectNamespaces)
			}
		})
	}
}
