// SPDX-FileCopyrightText: The RamenDR authors
// SPDX-License-Identifier: Apache-2.0

package gather

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	stdtime "time"

	"github.com/nirs/kubectl-gather/pkg/gather"
	"github.com/ramendr/ramen/e2e/types"
	"go.uber.org/zap"

	"github.com/ramendr/ramenctl/pkg/command"
	"github.com/ramendr/ramenctl/pkg/config"
	"github.com/ramendr/ramenctl/pkg/console"
	"github.com/ramendr/ramenctl/pkg/gathering"
	"github.com/ramendr/ramenctl/pkg/logging"
	"github.com/ramendr/ramenctl/pkg/ramen"
	"github.com/ramendr/ramenctl/pkg/report"
	"github.com/ramendr/ramenctl/pkg/s3"
	"github.com/ramendr/ramenctl/pkg/time"
	"github.com/ramendr/ramenctl/pkg/validation"
)

type Command struct {
	// command is the generic command used by all ramenctl commands.
	command *command.Command

	// opts are the command options from the caller.
	opts command.ApplicationOptions

	// config is the config for this command.
	config *config.Config

	// backend implementing the validation interface.
	backend validation.Validation

	// content is used to set deadlines.
	context context.Context

	// report describes the command execution.
	report *report.Report

	// current validation step.
	current        *report.Step
	currentStarted time.Time
}

// Ensure that command implements validation.Context.
var _ validation.Context = &Command{}

// validation.Context interface.

func (c *Command) Env() *types.Env {
	return c.command.Env()
}

func (c *Command) Config() *config.Config {
	return c.config
}

func (c *Command) Logger() *zap.SugaredLogger {
	return c.command.Logger()
}

func (c *Command) Context() context.Context {
	return c.context
}

func (c *Command) OutputReader(cluster string) gathering.OutputReader {
	clusterDir := filepath.Join(c.dataDir(), cluster)
	return gather.NewOutputReader(clusterDir)
}

func (c *Command) dataDir() string {
	return c.command.DataDir()
}

func newCommand(
	cmd *command.Command,
	cfg *config.Config,
	backend validation.Validation,
	opts command.ApplicationOptions,
) *Command {
	return &Command{
		command: cmd,
		opts:    opts,
		config:  cfg,
		backend: backend,
		context: cmd.Context(),
		report:  report.NewReport(cmd.Name(), cfg),
	}
}

func (c *Command) Run() error {
	c.report.Application = &report.Application{
		Name:      c.opts.DRPCName,
		Namespace: c.opts.DRPCNamespace,
	}
	if !c.validateConfig() {
		return c.failed()
	}
	if !c.gatherData() {
		return c.failed()
	}
	c.passed()
	return nil
}

func (c *Command) validateConfig() bool {
	console.Step("Validate config")
	c.startStep("validate config")
	timedCmd, cancel := c.withTimeout(30 * stdtime.Second)
	defer cancel()
	if err := c.backend.Validate(timedCmd); err != nil {
		return c.failStep(err)
	}
	c.passStep()
	console.Pass("Config validated")
	return true
}

func (c *Command) gatherData() bool {
	console.Step("Gather application data")
	c.startStep("gather data")

	namespaces, ok := c.inspectApplication()
	if !ok {
		return c.finishStep()
	}
	c.report.Namespaces = namespaces

	options := gathering.Options{
		Namespaces: namespaces,
		OutputDir:  c.dataDir(),
	}
	if !c.gatherApplication(options) {
		return c.finishStep()
	}

	profiles, prefix, ok := c.inspectS3Profiles()
	if !ok {
		return c.finishStep()
	}

	if !c.gatherApplicationS3Data(profiles, prefix) {
		return c.finishStep()
	}

	c.finishStep()
	return true
}

func (c *Command) inspectApplication() ([]string, bool) {
	start := time.Now()
	step := &report.Step{Name: "inspect application"}
	c.Logger().Infof("Step %q started", step.Name)

	namespaces, err := c.namespacesToGather()
	if err != nil {
		step.Duration = time.Since(start).Seconds()
		if errors.Is(err, context.Canceled) {
			console.Error("Canceled %s", step.Name)
			step.Status = report.Canceled
			step.Err = fmt.Sprintf("Canceled %s", step.Name)
		} else {
			console.Error("Failed to %s", step.Name)
			step.Status = report.Failed
			step.Err = fmt.Sprintf(
				"Failed to inspect application %q in namespace %q",
				c.opts.DRPCName, c.opts.DRPCNamespace,
			)
		}
		c.Logger().Errorf("Step %q %s: %s", c.current.Name, step.Status, err)
		c.current.AddStep(step)

		return nil, false
	}

	step.Duration = time.Since(start).Seconds()
	step.Status = report.Passed
	c.current.AddStep(step)

	console.Pass("Inspected application")
	c.Logger().Infof("Step %q passed", step.Name)

	return namespaces, true
}

func (c *Command) gatherApplication(options gathering.Options) bool {
	start := time.Now()
	env := c.Env()
	clusters := []*types.Cluster{env.Hub, env.C1, env.C2}

	c.Logger().Infof("Gathering from clusters %q with options %+v",
		logging.ClusterNames(clusters), options)

	var failedClusters []string
	// Drain all results, even on cancellation, so every cluster can finish deleting temporary agent
	// pods.
	for r := range c.backend.Gather(c, clusters, options) {
		step := &report.Step{Name: fmt.Sprintf("gather %q", r.Name), Duration: r.Duration}
		if r.Err != nil {
			if errors.Is(r.Err, context.Canceled) {
				step.Status = report.Canceled
				step.Err = fmt.Sprintf("Canceled gather data from cluster %q", r.Name)
			} else {
				step.Status = report.Failed
				step.Err = fmt.Sprintf("Failed to gather data from cluster %q", r.Name)
				failedClusters = append(failedClusters, r.Name)
			}
			console.Error(step.Err)
			c.Logger().Errorf("%s: %s", step.Err, r.Err)
		} else {
			step.Status = report.Passed
			console.Pass("Gathered data from cluster %q", r.Name)
		}
		c.current.AddStep(step)
	}

	c.Logger().Infof("Gathered clusters in %.2f seconds", time.Since(start).Seconds())

	switch c.current.Status {
	case report.Canceled:
		c.current.Err = "Canceled gather data from clusters"
		return false
	case report.Failed:
		c.current.Err = fmt.Sprintf(
			"Failed to gather data from clusters %s",
			strings.Join(failedClusters, ", "),
		)
		return false
	default:
		return true
	}
}

func (c *Command) inspectS3Profiles() ([]*s3.Profile, string, bool) {
	start := time.Now()
	step := &report.Step{Name: "inspect S3 profiles"}

	c.Logger().Infof("Step %q started", step.Name)

	profiles, prefix, err := c.applicationS3Info()
	if err != nil {
		step.Duration = time.Since(start).Seconds()
		if errors.Is(err, context.Canceled) {
			step.Status = report.Canceled
			step.Err = fmt.Sprintf("Canceled %s", step.Name)
			console.Error("Canceled %s", step.Name)
		} else {
			step.Status = report.Failed
			step.Err = "Failed to read S3 profiles from hub"
			console.Error("Failed to %s", step.Name)
		}
		c.Logger().Errorf("Step %q %s: %s", c.current.Name, step.Status, err)
		c.current.AddStep(step)
		return nil, "", false
	}

	step.Duration = time.Since(start).Seconds()
	step.Status = report.Passed
	c.current.AddStep(step)

	console.Pass("Inspected S3 profiles")
	c.Logger().Infof("Step %q passed", step.Name)

	return profiles, prefix, true
}

// gatherApplicationS3Data gathers S3 data from the given profiles using the specified prefix.
// Returns true only if all profiles were gathered successfully, false on failure or cancellation.
func (c *Command) gatherApplicationS3Data(profiles []*s3.Profile, prefix string) bool {
	start := time.Now()
	outputDir := c.dataDir()

	c.Logger().Infof("Gathering application S3 data from profiles %q with prefix %q",
		logging.ProfileNames(profiles), prefix)

	s3Options := s3.Options{Timeout: s3.DefaultTimeout}

	var failedProfiles []string
	for r := range c.backend.GatherS3(c, profiles, []string{prefix}, outputDir, s3Options) {
		step := &report.Step{
			Name:     fmt.Sprintf("gather S3 profile %q", r.ProfileName),
			Duration: r.Duration,
		}
		if r.Err != nil {
			if errors.Is(r.Err, context.Canceled) {
				msg := fmt.Sprintf("Canceled gather S3 profile %q", r.ProfileName)
				console.Error(msg)
				c.Logger().Errorf("%s: %s", msg, r.Err)
				step.Status = report.Canceled
				step.Err = msg
			} else {
				msg := fmt.Sprintf("Failed to gather S3 profile %q", r.ProfileName)
				console.Error(msg)
				c.Logger().Errorf("%s: %s", msg, r.Err)
				step.Status = report.Failed
				step.Err = fmt.Sprintf("Failed to gather S3 profile %q", r.ProfileName)
				failedProfiles = append(failedProfiles, r.ProfileName)
			}
		} else {
			step.Status = report.Passed
			console.Pass("Gathered S3 profile %q", r.ProfileName)
		}
		c.current.AddStep(step)
	}

	c.Logger().Infof("Gathered application S3 data in %.2f seconds", time.Since(start).Seconds())

	switch c.current.Status {
	case report.Canceled:
		c.current.Err = "Canceled gather S3 profiles"
		return false
	case report.Failed:
		c.current.Err = fmt.Sprintf(
			"Failed to gather S3 profiles %s",
			strings.Join(failedProfiles, ", "),
		)
		return false
	default:
		return true
	}
}

// withTimeout returns a derived command with a deadline. Call cancel to release resources
// associated with the context as soon as the operation running in the context complete.
func (c Command) withTimeout(d stdtime.Duration) (*Command, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(c.context, d)
	c.context = ctx
	return &c, cancel
}

func (c *Command) failed() error {
	c.command.WriteYAMLReport(c.report)
	return errors.New(c.report.Error())
}

func (c *Command) passed() {
	c.command.WriteYAMLReport(c.report)
	console.Completed("Gather completed")
}

func (c *Command) namespacesToGather() ([]string, error) {
	set := map[string]struct{}{
		// Gather ramen namespaces to get ramen hub and dr-cluster logs and related resources.
		c.config.Namespaces.RamenHubNamespace:       {},
		c.config.Namespaces.RamenDRClusterNamespace: {},
	}

	appNamespaces, err := c.backend.ApplicationNamespaces(c, c.opts.DRPCName, c.opts.DRPCNamespace)
	if err != nil {
		return nil, err
	}

	for _, ns := range appNamespaces {
		set[ns] = struct{}{}
	}

	return slices.Sorted(maps.Keys(set)), nil
}

// applicationS3Info reads S3 profiles and application prefix from gathered hub data.
func (c *Command) applicationS3Info() ([]*s3.Profile, string, error) {
	hub := c.Env().Hub
	reader := c.OutputReader(hub.Name)

	storeProfiles, err := ramen.ApplicationProfiles(c, c.opts.DRPCName, c.opts.DRPCNamespace)
	if err != nil {
		return nil, "", err
	}

	// Get S3 secrets from live hub cluster since gathered data may contain
	// sanitized secrets. On cancellation, return immediately. On other failures,
	// empty credentials will cause S3 operations to fail during gatherS3.
	var profiles []*s3.Profile
	for _, sp := range storeProfiles {
		secret, err := c.backend.GetSecret(c, hub, sp.S3SecretRef.Name, sp.S3SecretRef.Namespace)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil, "", err
			}
			c.Logger().Warnf("Failed to get S3 secret \"%s/%s\" from cluster %q: %s",
				sp.S3SecretRef.Namespace, sp.S3SecretRef.Name, hub.Name, err)
		}
		profiles = append(profiles, ramen.S3ProfileFromStore(sp, secret))
	}

	prefix, err := ramen.ApplicationS3Prefix(reader, c.opts.DRPCName, c.opts.DRPCNamespace)
	if err != nil {
		return nil, "", err
	}

	return profiles, prefix, nil
}

// Managing steps.

func (c *Command) startStep(name string) {
	c.current = &report.Step{Name: name}
	c.currentStarted = time.Now()
	c.command.Logger().Infof("Step %q started", c.current.Name)
}

func (c *Command) passStep() bool {
	c.current.Duration = time.Since(c.currentStarted).Seconds()
	c.current.Status = report.Passed
	c.command.Logger().Infof("Step %q passed", c.current.Name)
	c.report.AddStep(c.current)
	c.current = nil
	return true
}

func (c *Command) failStep(err error) bool {
	c.current.Duration = time.Since(c.currentStarted).Seconds()
	if errors.Is(err, context.Canceled) {
		c.current.Status = report.Canceled
		c.current.Err = fmt.Sprintf("Canceled %s", c.current.Name)
		console.Error("Canceled %s", c.current.Name)
	} else {
		c.current.Status = report.Failed
		c.current.Err = fmt.Sprintf("Failed to %s", c.current.Name)
		console.Error("Failed to %s", c.current.Name)
	}
	c.command.Logger().Errorf("Step %q %s: %s", c.current.Name, c.current.Status, err)
	c.report.AddStep(c.current)
	c.current = nil
	return false
}

func (c *Command) finishStep() bool {
	c.current.Duration = time.Since(c.currentStarted).Seconds()
	c.command.Logger().Infof("Step %q finished", c.current.Name)
	c.report.AddStep(c.current)
	c.current = nil
	return c.report.Status == report.Passed
}
