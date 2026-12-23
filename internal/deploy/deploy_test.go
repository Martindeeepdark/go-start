package deploy

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) (string, Spec) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	root := filepath.Join(dir, "deploy")
	if err := os.MkdirAll(filepath.Join(root, templates), 0755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"defaults.yaml": "registry: registry.example.org\nprefix: team-\npullSecret: registry-key\ndomain: example.org\nprofiles:\n  api: {port: 8080, health: /health}\n",
		"workload.yaml.tmpl": `apiVersion: apps/v1
kind: Deployment
metadata: {name: {{.Service}}}
spec:
  template:
    spec:
      containers:
        - name: {{.Service}}
          image: {{.Service}}
          ports: [{containerPort: {{.Port}}}]
          readinessProbe:
            httpGet: {path: {{.Health}}, port: {{.Port}}}
          livenessProbe:
            httpGet: {path: {{.Health}}, port: {{.Port}}}
---
apiVersion: v1
kind: Service
metadata: {name: {{.Service}}}
spec:
  ports: [{port: {{.Port}}}]
`,
		"ingress.yaml.tmpl": `apiVersion: networking.k8s.io/v1
kind: Ingress
metadata: {name: {{.Service}}}
spec:
  rules:
    - host: {{.Env}}-{{.Service}}.{{.Domain}}
`,
	} {
		if err := os.WriteFile(filepath.Join(root, templates, name), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root, Spec{Project: "shop", Service: "orders", Profile: "api", Tag: "sha-123", Environments: []string{"dev", "test"}, Ingress: true}
}
func generated(t *testing.T, root string, s Spec) *Plan {
	t.Helper()
	p, err := New(root, s)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Generate(); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestGenerate(t *testing.T) {
	root, s := fixture(t)
	p := generated(t, root, s)
	if err := p.Write(true, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{State, filepath.Join(root, "shop")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("dry-run wrote", path)
		}
	}
	if err := p.Write(false, io.Discard); err != nil {
		t.Fatal(err)
	}
	saved, err := Load()
	if err != nil || saved.Port != 8080 || saved.Health != "/health" {
		t.Fatal(saved, err)
	}
	again := generated(t, root, s)
	var diff bytes.Buffer
	if err = again.Write(false, &diff); err != nil || diff.Len() != 0 {
		t.Fatal(err, diff.String())
	}
	s.Service = "catalog"
	s.Tag = "sha-456"
	next := generated(t, root, s)
	for _, env := range s.Environments {
		data := string(next.Files[next.overlay(env)+"kustomization.yaml"])
		if !strings.Contains(data, "sha-123") || !strings.Contains(data, "sha-456") {
			t.Fatal(data)
		}
		if !bytes.Contains(next.Files[next.overlay(env)+"catalog-ingress.yaml"], []byte(env+"-catalog.example.org")) {
			t.Fatal(env)
		}
	}
	s.Environments = []string{"dev"}
	partial, err := New(root, s)
	if err != nil || partial.Generate() == nil {
		t.Fatal("shared base changed without all environments")
	}
	if err = os.WriteFile(filepath.Join(root, "shop/apps/base/orders.yaml"), []byte("custom"), 0644); err != nil {
		t.Fatal(err)
	}
	if err = p.Generate(); err == nil {
		t.Fatal("overwrote custom manifest")
	}
}
func TestRejectInvalidInputs(t *testing.T) {
	root, s := fixture(t)
	for _, change := range []func(*Spec){
		func(s *Spec) { s.Service = "../x" }, func(s *Spec) { s.Project = "templates" },
		func(s *Spec) { s.Environments = []string{"dev", "dev"} }, func(s *Spec) { s.Tag = "latest" },
		func(s *Spec) { s.Port = 65536 }, func(s *Spec) { s.Health = "bad" },
	} {
		bad := s
		change(&bad)
		if _, err := New(root, bad); err == nil {
			t.Fatal(bad)
		}
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "shop")); err != nil {
		t.Skip(err)
	}
	p, err := New(root, s)
	if err != nil || p.Generate() == nil {
		t.Fatal("symlink accepted")
	}
}
func TestRenderAndDoctor(t *testing.T) {
	if _, err := exec.LookPath("kustomize"); err != nil {
		if _, err = exec.LookPath("kubectl"); err != nil {
			t.Skip("no kustomize")
		}
	}
	root, s := fixture(t)
	p := generated(t, root, s)
	if err := p.Preview(t.Context(), io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := p.Write(false, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("Dockerfile", []byte("FROM scratch"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := p.PR(t.Context(), io.Discard, true); err != nil {
		t.Fatal(err)
	}
	path := p.overlay("test") + "orders-ingress.yaml"
	data := bytes.ReplaceAll(p.Files[path], []byte("test-orders"), []byte("dev-orders"))
	if err := os.WriteFile(filepath.Join(root, path), data, 0644); err != nil {
		t.Fatal(err)
	}
	if err := p.Doctor(t.Context(), io.Discard, false); err == nil || !strings.Contains(err.Error(), "冲突") {
		t.Fatal(err)
	}
}
