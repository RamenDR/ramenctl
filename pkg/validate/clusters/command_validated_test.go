// SPDX-FileCopyrightText: The RamenDR authors
// SPDX-License-Identifier: Apache-2.0

package clusters

import (
	"fmt"
	"testing"

	ramenapi "github.com/ramendr/ramen/api/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"

	"github.com/ramendr/ramenctl/pkg/helpers"
	"github.com/ramendr/ramenctl/pkg/ramen"
	"github.com/ramendr/ramenctl/pkg/report"
	"github.com/ramendr/ramenctl/pkg/validate/summary"
)

// Test individual cluster validation functions without running the full
// command flow.

// Modern ramen: controller type is set as env var in the deployment,
// configmap has empty controller type (zero value).
func TestValidateControllerTypeModern(t *testing.T) {
	cmd := testCommand(t, &helpers.ValidationMock{}, testK8s)

	deployment := testModernDeployment(string(ramenapi.DRHubType))
	configMap := testConfigMap("")

	s := &report.DeploymentSummary{}
	if err := cmd.validateControllerType(s, deployment, configMap, ramenapi.DRHubType); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := report.ValidatedString{
		Value:     string(ramenapi.DRHubType),
		Validated: report.Validated{State: report.OK},
	}
	if s.RamenControllerType != expected {
		t.Errorf("expected %+v, got %+v", expected, s.RamenControllerType)
	}

	expectedSummary := report.Summary{summary.OK: 1}
	if !cmd.Report.Summary.Equal(&expectedSummary) {
		t.Errorf("expected summary %v, got %v", expectedSummary, *cmd.Report.Summary)
	}
}

// Legacy ramen: no env var in the deployment, controller type is set in the configmap.
func TestValidateControllerTypeLegacy(t *testing.T) {
	cmd := testCommand(t, &helpers.ValidationMock{}, testK8s)

	deployment := testLegacyDeployment()
	configMap := testConfigMap(string(ramenapi.DRHubType))

	s := &report.DeploymentSummary{}
	if err := cmd.validateControllerType(s, deployment, configMap, ramenapi.DRHubType); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := report.ValidatedString{
		Value:     string(ramenapi.DRHubType),
		Validated: report.Validated{State: report.OK},
	}
	if s.RamenControllerType != expected {
		t.Errorf("expected %+v, got %+v", expected, s.RamenControllerType)
	}

	expectedSummary := report.Summary{summary.OK: 1}
	if !cmd.Report.Summary.Equal(&expectedSummary) {
		t.Errorf("expected summary %v, got %v", expectedSummary, *cmd.Report.Summary)
	}
}

// Nil deployment: take value from configmap.
func TestValidateControllerTypeNilDeployment(t *testing.T) {
	cmd := testCommand(t, &helpers.ValidationMock{}, testK8s)

	configMap := testConfigMap(string(ramenapi.DRHubType))

	s := &report.DeploymentSummary{}
	if err := cmd.validateControllerType(s, nil, configMap, ramenapi.DRHubType); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := report.ValidatedString{
		Value:     string(ramenapi.DRHubType),
		Validated: report.Validated{State: report.OK},
	}
	if s.RamenControllerType != expected {
		t.Errorf("expected %+v, got %+v", expected, s.RamenControllerType)
	}

	expectedSummary := report.Summary{summary.OK: 1}
	if !cmd.Report.Summary.Equal(&expectedSummary) {
		t.Errorf("expected summary %v, got %v", expectedSummary, *cmd.Report.Summary)
	}
}

// Nil configmap: take value from deployment.
func TestValidateControllerTypeNilConfigMap(t *testing.T) {
	cmd := testCommand(t, &helpers.ValidationMock{}, testK8s)

	deployment := testModernDeployment(string(ramenapi.DRHubType))

	s := &report.DeploymentSummary{}
	if err := cmd.validateControllerType(s, deployment, nil, ramenapi.DRHubType); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := report.ValidatedString{
		Value:     string(ramenapi.DRHubType),
		Validated: report.Validated{State: report.OK},
	}
	if s.RamenControllerType != expected {
		t.Errorf("expected %+v, got %+v", expected, s.RamenControllerType)
	}

	expectedSummary := report.Summary{summary.OK: 1}
	if !cmd.Report.Summary.Equal(&expectedSummary) {
		t.Errorf("expected summary %v, got %v", expectedSummary, *cmd.Report.Summary)
	}
}

// Nil deployment and nil configmap: controller type is empty and reported as a problem.
func TestValidateControllerTypeNilDeploymentAndConfigMap(t *testing.T) {
	cmd := testCommand(t, &helpers.ValidationMock{}, testK8s)

	s := &report.DeploymentSummary{}
	if err := cmd.validateControllerType(s, nil, nil, ramenapi.DRHubType); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := report.ValidatedString{
		Value: "",
		Validated: report.Validated{
			State:       report.Problem,
			Description: fmt.Sprintf("Expecting controller type %q", ramenapi.DRHubType),
		},
	}
	if s.RamenControllerType != expected {
		t.Errorf("expected %+v, got %+v", expected, s.RamenControllerType)
	}

	expectedSummary := report.Summary{summary.Problem: 1}
	if !cmd.Report.Summary.Equal(&expectedSummary) {
		t.Errorf("expected summary %v, got %v", expectedSummary, *cmd.Report.Summary)
	}
}

// Corrupted configmap: parse error is reported as a problem, validation continues.
func TestValidateRamenConfigMapCorrupted(t *testing.T) {
	cmd := testCommand(t, &helpers.ValidationMock{}, testK8s)

	configMap := testCorruptedConfigMap()

	_, parseErr := ramen.ParseRamenConfig(configMap)

	s := &report.ConfigMapSummary{}
	err := cmd.validateRamenConfigMap(s, testK8s.env.Hub, "cm", "ns", configMap, ramenapi.DRHubType)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := report.ValidatedBool{
		Validated: report.Validated{
			State:       report.Problem,
			Description: parseErr.Error(),
		},
	}
	if s.Parsed != expected {
		t.Errorf("unexpected parsed\n%s", helpers.UnifiedDiff(t, expected, s.Parsed))
	}
}

// Corrupted configmap with modern deployment: controller type comes from the deployment.
func TestValidateControllerTypeCorruptedConfigMap(t *testing.T) {
	cmd := testCommand(t, &helpers.ValidationMock{}, testK8s)

	deployment := testModernDeployment(string(ramenapi.DRHubType))
	configMap := testCorruptedConfigMap()

	s := &report.DeploymentSummary{}
	if err := cmd.validateControllerType(s, deployment, configMap, ramenapi.DRHubType); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := report.ValidatedString{
		Value:     string(ramenapi.DRHubType),
		Validated: report.Validated{State: report.OK},
	}
	if s.RamenControllerType != expected {
		t.Errorf(
			"unexpected controller type\n%s",
			helpers.UnifiedDiff(t, expected, s.RamenControllerType),
		)
	}
}

// Corrupted configmap with legacy deployment: controller type falls through to unknown.
func TestValidateControllerTypeCorruptedConfigMapLegacyDeployment(t *testing.T) {
	cmd := testCommand(t, &helpers.ValidationMock{}, testK8s)

	deployment := testLegacyDeployment()
	configMap := testCorruptedConfigMap()

	s := &report.DeploymentSummary{}
	if err := cmd.validateControllerType(s, deployment, configMap, ramenapi.DRHubType); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := report.ValidatedString{
		Value: "",
		Validated: report.Validated{
			State:       report.Problem,
			Description: fmt.Sprintf("Expecting controller type %q", ramenapi.DRHubType),
		},
	}
	if s.RamenControllerType != expected {
		t.Errorf(
			"unexpected controller type\n%s",
			helpers.UnifiedDiff(t, expected, s.RamenControllerType),
		)
	}
}

// Duplicate S3 profile names in the hub configmap are reported as a problem.
func TestValidateHubS3ProfilesDuplicate(t *testing.T) {
	cmd := testCommand(t, &helpers.ValidationMock{}, testK8s)

	config := &ramenapi.RamenConfig{
		S3StoreProfiles: []ramenapi.S3StoreProfile{
			{S3ProfileName: "minio-on-dr1"},
			{S3ProfileName: "minio-on-dr2"},
			{S3ProfileName: "minio-on-dr2"},
		},
	}

	s := &report.ValidatedS3StoreProfilesList{}
	if err := cmd.validatedHubS3Profiles(s, testK8s.env.Hub, config, "ramen-system"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := report.Validated{
		State:       report.Problem,
		Description: "Duplicate S3 profile names: minio-on-dr2",
	}
	if s.Validated != expected {
		t.Errorf("unexpected validation\n%s", helpers.UnifiedDiff(t, expected, s.Validated))
	}
}

// Duplicate S3 profile names in a managed cluster configmap are reported as a problem.
func TestValidateManagedClusterS3ProfilesDuplicate(t *testing.T) {
	cmd := testCommand(t, &helpers.ValidationMock{}, testK8s)

	config := &ramenapi.RamenConfig{
		S3StoreProfiles: []ramenapi.S3StoreProfile{
			{S3ProfileName: "minio-on-dr1"},
			{S3ProfileName: "minio-on-dr2"},
			{S3ProfileName: "minio-on-dr2"},
		},
	}

	err := cmd.validatedHubS3Profiles(
		&cmd.Report.ClustersStatus.Hub.Ramen.ConfigMap.S3StoreProfiles,
		testK8s.env.Hub,
		config,
		"ramen-system",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	s := &report.ValidatedS3StoreProfilesList{}
	err = cmd.validatedManagedClusterS3Profiles(s, testK8s.env.C1, config, "ramen-system")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := report.Validated{
		State:       report.Problem,
		Description: "Duplicate S3 profile names: minio-on-dr2",
	}
	if s.Validated != expected {
		t.Errorf("unexpected validation\n%s", helpers.UnifiedDiff(t, expected, s.Validated))
	}
}

func testCorruptedConfigMap() *corev1.ConfigMap {
	return &corev1.ConfigMap{
		Data: map[string]string{
			ramen.ConfigMapRamenConfigKeyName: "invalid: yaml: data\n",
		},
	}
}

func testModernDeployment(controllerType string) *appsv1.Deployment {
	return &appsv1.Deployment{
		Spec: appsv1.DeploymentSpec{
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name: ramen.ManagerContainerName,
							Env: []corev1.EnvVar{
								{Name: ramen.ControllerTypeEnvName, Value: controllerType},
							},
						},
					},
				},
			},
		},
	}
}

func testLegacyDeployment() *appsv1.Deployment {
	return &appsv1.Deployment{
		Spec: appsv1.DeploymentSpec{
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name: ramen.ManagerContainerName,
						},
					},
				},
			},
		},
	}
}

func testConfigMap(controllerType string) *corev1.ConfigMap {
	return &corev1.ConfigMap{
		Data: map[string]string{
			ramen.ConfigMapRamenConfigKeyName: "ramenControllerType: " + controllerType + "\n",
		},
	}
}
