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
	"strings"
	"testing"

	"github.com/kptdev/kpt/api/kubeobject"
)

const deploymentWithEnv = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: app
spec:
  template:
    spec:
      containers:
        - name: web
          image: nginx
          env:
            - name: DB_PASSWORD
              valueFrom:
                secretKeyRef:
                  name: db-secret
                  key: password
          envFrom:
            - configMapRef:
                name: app-config
`

const namespaceApp = `apiVersion: v1
kind: Namespace
metadata:
  name: app
`

const configMapAppConfig = `apiVersion: v1
kind: ConfigMap
metadata:
  name: app-config
  namespace: app
`

const secretDBSecret = `apiVersion: v1
kind: Secret
metadata:
  name: db-secret
  namespace: app
`

// runAnalyze parses the input and returns the results of one run, and whether
// the run succeeded.
func runAnalyze(t *testing.T, input string, cfg AnalyzeDeps) (kubeobject.Results, bool) {
	t.Helper()
	items, err := kubeobject.ParseKubeObjects([]byte(input))
	if err != nil {
		t.Fatalf("parse input: %v", err)
	}
	results := &kubeobject.Results{}
	transformer := &cfg
	ok := transformer.Run(nil, nil, kubeobject.KubeObjects(items), results)
	return *results, ok
}

func TestAnalyzeDeps(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		config   AnalyzeDeps
		wantMsgs []string
	}{
		{
			name:     "all references present",
			input:    strings.Join([]string{namespaceApp, configMapAppConfig, secretDBSecret, deploymentWithEnv}, "---\n"),
			wantMsgs: nil,
		},
		{
			name:  "missing ConfigMap from envFrom and Secret from env",
			input: strings.Join([]string{namespaceApp, deploymentWithEnv}, "---\n"),
			wantMsgs: []string{
				`Secret "db-secret" in namespace "app" not found`,
				`ConfigMap "app-config" in namespace "app" not found`,
			},
		},
		{
			name:  "missing Namespace, one warning per resource in it",
			input: strings.Join([]string{configMapAppConfig, secretDBSecret, deploymentWithEnv}, "---\n"),
			wantMsgs: []string{
				`Namespace "app" not found`,
				`Namespace "app" not found`,
				`Namespace "app" not found`,
			},
		},
		{
			name: "optional references are skipped",
			input: strings.Join([]string{namespaceApp, `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: app
spec:
  template:
    spec:
      containers:
        - name: web
          image: nginx
          envFrom:
            - configMapRef:
                name: app-config
                optional: true
`}, "---\n"),
			wantMsgs: nil,
		},
		{
			name: "init container references are checked",
			input: strings.Join([]string{namespaceApp, `apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: db
  namespace: app
spec:
  template:
    spec:
      initContainers:
        - name: init
          image: busybox
          envFrom:
            - secretRef:
                name: init-secret
`}, "---\n"),
			wantMsgs: []string{`Secret "init-secret" in namespace "app" not found`},
		},
		{
			name: "depends-on with several references, one missing",
			input: strings.Join([]string{`apiVersion: v1
kind: ConfigMap
metadata:
  name: a
  namespace: app
  annotations:
    config.kubernetes.io/depends-on: /namespaces/app/ConfigMap/b, rbac.authorization.k8s.io/ClusterRole/read
`, namespaceApp, configMapAppConfig}, "---\n"),
			wantMsgs: []string{
				`ConfigMap "b" in namespace "app" not found`,
				`ClusterRole "read" not found`,
			},
		},
		{
			name: "depends-on with a malformed reference",
			input: strings.Join([]string{namespaceApp, `apiVersion: v1
kind: ConfigMap
metadata:
  name: a
  namespace: app
  annotations:
    config.kubernetes.io/depends-on: not-a-reference
`}, "---\n"),
			wantMsgs: []string{`invalid config.kubernetes.io/depends-on reference "not-a-reference"`},
		},
		{
			name: "depends-on core group uses the empty string",
			input: strings.Join([]string{namespaceApp, `apiVersion: v1
kind: Pod
metadata:
  name: pod-b
  namespace: app
  annotations:
    config.kubernetes.io/depends-on: /namespaces/app/Pod/pod-a
`}, "---\n"),
			wantMsgs: []string{`Pod "pod-a" in namespace "app" not found`},
		},
		{
			name: "built-in namespace default is not checked",
			input: `apiVersion: v1
kind: ConfigMap
metadata:
  name: plain
  namespace: default
`,
			wantMsgs: nil,
		},
		{
			name:     "skipNamespaceCheck turns off the Namespace check",
			input:    strings.Join([]string{configMapAppConfig, secretDBSecret, deploymentWithEnv}, "---\n"),
			config:   AnalyzeDeps{SkipNamespaceCheck: true},
			wantMsgs: nil,
		},
		{
			name:     "severity warning reports findings without failing",
			input:    strings.Join([]string{namespaceApp, deploymentWithEnv}, "---\n"),
			config:   AnalyzeDeps{Severity: severityWarning},
			wantMsgs: []string{`Secret "db-secret"`, `ConfigMap "app-config"`},
		},
		{
			name: "one missing target referred to several times by one resource is reported once",
			input: strings.Join([]string{namespaceApp, `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: app
  annotations:
    config.kubernetes.io/depends-on: /namespaces/app/Secret/db-secret
spec:
  template:
    spec:
      containers:
        - name: web
          image: nginx
          env:
            - name: A
              valueFrom:
                secretKeyRef:
                  name: db-secret
                  key: a
            - name: B
              valueFrom:
                secretKeyRef:
                  name: db-secret
                  key: b
`}, "---\n"),
			wantMsgs: []string{`Secret "db-secret" in namespace "app" not found`},
		},
		{
			name: "one missing target referred to by two resources is reported once for each",
			input: strings.Join([]string{namespaceApp, `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: app
spec:
  template:
    spec:
      containers:
        - name: web
          image: nginx
          envFrom:
            - secretRef:
                name: db-secret
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: db
  namespace: app
spec:
  template:
    spec:
      containers:
        - name: db
          image: postgres
          envFrom:
            - secretRef:
                name: db-secret
`}, "---\n"),
			wantMsgs: []string{
				`Secret "db-secret" in namespace "app" not found`,
				`Secret "db-secret" in namespace "app" not found`,
			},
		},
		{
			name: "omitted namespace on the referrer matches explicit default on the target",
			input: `apiVersion: v1
kind: ConfigMap
metadata:
  name: settings
  namespace: default
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  template:
    spec:
      containers:
        - name: web
          image: nginx
          envFrom:
            - configMapRef:
                name: settings
`,
			wantMsgs: nil,
		},
		{
			name: "explicit default on the referrer matches omitted namespace on the target",
			input: `apiVersion: v1
kind: ConfigMap
metadata:
  name: settings
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: default
spec:
  template:
    spec:
      containers:
        - name: web
          image: nginx
          envFrom:
            - configMapRef:
                name: settings
`,
			wantMsgs: nil,
		},
		{
			name: "depends-on with explicit default matches a target with omitted namespace",
			input: `apiVersion: v1
kind: ConfigMap
metadata:
  name: a
  annotations:
    config.kubernetes.io/depends-on: /namespaces/default/ConfigMap/b
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: b
`,
			wantMsgs: nil,
		},
		{
			name: "missing target with omitted namespace is reported as default",
			input: `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  template:
    spec:
      containers:
        - name: web
          image: nginx
          envFrom:
            - configMapRef:
                name: app-config
`,
			wantMsgs: []string{`ConfigMap "app-config" in namespace "default" not found`},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			results, ok := runAnalyze(t, tc.input, tc.config)
			// Warnings do not fail the run, so only errors make it fail.
			wantOK := len(tc.wantMsgs) == 0 || tc.config.Severity == severityWarning
			if ok != wantOK {
				t.Errorf("Run returned %v, want %v", ok, wantOK)
			}
			wantSeverity := kubeobject.Error
			if tc.config.Severity == severityWarning {
				wantSeverity = kubeobject.Warning
			}
			if len(results) != len(tc.wantMsgs) {
				t.Fatalf("got %d results, want %d: %v", len(results), len(tc.wantMsgs), results)
			}
			for i, want := range tc.wantMsgs {
				if results[i].Severity != wantSeverity {
					t.Errorf("result %d severity = %v, want %v", i, results[i].Severity, wantSeverity)
				}
				if !strings.Contains(results[i].Message, want) {
					t.Errorf("result %d message = %q, want it to contain %q", i, results[i].Message, want)
				}
			}
		})
	}
}

func TestAnalyzeDepsIgnoresLocalConfig(t *testing.T) {
	input := `apiVersion: v1
kind: Namespace
metadata:
  name: app
  annotations:
    config.kubernetes.io/local-config: "true"
---
` + configMapAppConfig + `---
` + secretDBSecret + `---
` + deploymentWithEnv
	results, ok := runAnalyze(t, input, AnalyzeDeps{})
	if ok {
		t.Error("Run succeeded, want failure for the three resources with no Namespace input")
	}
	// The local-config Namespace is not an input, so each of the three resources
	// in namespace "app" gets an error.
	if len(results) != 3 {
		t.Fatalf("got %d results, want 3: %v", len(results), results)
	}
	for _, r := range results {
		if !strings.Contains(r.Message, `Namespace "app" not found`) {
			t.Errorf("message = %q, want the missing Namespace", r.Message)
		}
	}
}

func TestInvalidSeverityFails(t *testing.T) {
	results, ok := runAnalyze(t, namespaceApp, AnalyzeDeps{Severity: "fatal"})
	if ok {
		t.Error("Run succeeded with an invalid severity, want failure")
	}
	if len(results) != 1 || !strings.Contains(results[0].Message, `invalid severity "fatal"`) {
		t.Errorf("got %v, want one result reporting the invalid severity", results)
	}
}
