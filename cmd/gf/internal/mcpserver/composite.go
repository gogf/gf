// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file defines composite workflow tools composed from allowlisted CLI commands.

package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/pathguard"
)

const (
	// workflowInitProjectTool runs project initialization followed by enum generation.
	workflowInitProjectTool = "gf_workflow_init_project"
	// workflowSyncAPITool runs controller generation followed by enum metadata refresh.
	workflowSyncAPITool = "gf_workflow_sync_api"
)

// compositeStep binds one underlying command tool to a composite workflow step.
type compositeStep struct {
	Tool             string                                                                // Tool is the underlying MCP tool name.
	ArgumentNames    []string                                                              // ArgumentNames lists composite arguments forwarded to the step.
	WorkingDirectory func(baseDir string, args map[string]json.RawMessage) (string, error) // WorkingDirectory optionally overrides the step directory.
}

// compositeTool is a workflow tool composed from allowlisted command tools.
type compositeTool struct {
	tool
	Steps     []compositeStep // Steps lists commands executed in order.
	NextSteps []string        // NextSteps suggests follow-up actions after success.
}

// buildCompositeTools builds workflow tools from already generated command definitions.
func buildCompositeTools(commands map[string]tool) ([]compositeTool, error) {
	composites := make([]compositeTool, 0, 2)
	initWorkflow, err := buildCompositeTool(
		workflowInitProjectTool,
		"initialize a GoFrame project and generate its enum metadata",
		[]compositeStep{
			{
				Tool:          "gf_init",
				ArgumentNames: []string{"NAME", "mono", "monoApp", "update", "module", "repo"},
			},
			{
				Tool: "gf_gen_enums",
				WorkingDirectory: func(baseDir string, args map[string]json.RawMessage) (string, error) {
					projectDir, err := compositeProjectDirectory(baseDir, args)
					if err != nil {
						return "", err
					}
					return projectDir, nil
				},
			},
		},
		[]string{
			`Inspect the generated project files under the target project directory.`,
			`Run "gf run main.go" inside the new project to start it.`,
			`Use the controller or dao generation tools when the project has API or database definitions.`,
		},
		commands,
	)
	if err != nil {
		return nil, err
	}
	composites = append(composites, initWorkflow)

	syncAPIWorkflow, err := buildCompositeTool(
		workflowSyncAPITool,
		"generate controller files from API definitions and refresh enum metadata",
		[]compositeStep{
			{
				Tool:          "gf_gen_ctrl",
				ArgumentNames: []string{"srcFolder", "dstFolder", "sdkPath", "sdkStdVersion", "sdkNoV1", "clear", "merge"},
			},
			{
				Tool:          "gf_gen_enums",
				ArgumentNames: []string{"src", "path", "prefixes"},
			},
		},
		[]string{
			`Review the generated controller and packed enum files.`,
			`Build or run the project to verify the updated API surface.`,
		},
		commands,
	)
	if err != nil {
		return nil, err
	}
	composites = append(composites, syncAPIWorkflow)
	sort.Slice(composites, func(i, j int) bool {
		return composites[i].Name < composites[j].Name
	})
	return composites, nil
}

// buildCompositeTool merges step argument schemas and validates tool references.
func buildCompositeTool(
	name, description string,
	steps []compositeStep,
	nextSteps []string,
	commands map[string]tool,
) (compositeTool, error) {
	composite := compositeTool{
		tool: tool{
			Name:        name,
			Description: description,
			Command:     []string{"workflow"},
		},
		Steps:     steps,
		NextSteps: append([]string{}, nextSteps...),
	}
	argumentByName := make(map[string]toolArgument)
	riskSet := make(map[commandRisk]struct{})
	composite.MutationPlan = true
	for _, step := range steps {
		commandTool, ok := commands[step.Tool]
		if !ok {
			return compositeTool{}, fmt.Errorf(`composite tool "%s" references unknown command tool "%s"`, name, step.Tool)
		}
		if !commandTool.MutationPlan {
			composite.MutationPlan = false
		}
		for _, risk := range commandTool.Risks {
			riskSet[risk] = struct{}{}
		}
		allowedNames := make(map[string]struct{}, len(step.ArgumentNames))
		for _, argumentName := range step.ArgumentNames {
			allowedNames[argumentName] = struct{}{}
		}
		commandArguments := make(map[string]struct{}, len(commandTool.Arguments))
		for _, argument := range commandTool.Arguments {
			commandArguments[argument.Name] = struct{}{}
			if _, allowed := allowedNames[argument.Name]; !allowed {
				continue
			}
			if existing, exists := argumentByName[argument.Name]; exists {
				if existing.Type != argument.Type || existing.IsArg != argument.IsArg || existing.Orphan != argument.Orphan || existing.Required != argument.Required {
					return compositeTool{}, fmt.Errorf(`composite tool "%s" has conflicting argument "%s"`, name, argument.Name)
				}
				continue
			}
			copied := argument
			argumentByName[argument.Name] = copied
			composite.Arguments = append(composite.Arguments, copied)
		}
		for _, argumentName := range step.ArgumentNames {
			if _, exists := commandArguments[argumentName]; !exists {
				return compositeTool{}, fmt.Errorf(`composite tool "%s" references unknown argument "%s" on "%s"`, name, argumentName, step.Tool)
			}
		}
	}
	for risk := range riskSet {
		composite.Risks = append(composite.Risks, risk)
	}
	sort.Slice(composite.Risks, func(i, j int) bool {
		return composite.Risks[i] < composite.Risks[j]
	})
	return composite, nil
}

// compositeProjectDirectory computes the project directory created by init from the NAME argument.
func compositeProjectDirectory(baseDir string, args map[string]json.RawMessage) (string, error) {
	rawName, ok := args["NAME"]
	if !ok {
		return baseDir, nil
	}
	var name string
	if err := json.Unmarshal(rawName, &name); err != nil {
		return "", fmt.Errorf("argument %q must be a string", "NAME")
	}
	if name == "" || name == "." {
		return baseDir, nil
	}
	if filepath.IsAbs(name) {
		return name, nil
	}
	return filepath.Join(baseDir, name), nil
}

// compositeHandler creates an SDK tool handler bound to one composite workflow.
func (s *Server) compositeHandler(composite compositeTool) sdkmcp.ToolHandler {
	return func(ctx context.Context, request *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		if request == nil || request.Params == nil {
			return encodeToolResult(toolResponse{
				ExitCode: -1,
				Error:    "tool call parameters are missing",
			}, true), nil
		}
		s.callMu.Lock()
		defer s.callMu.Unlock()
		started := time.Now()
		response, isError := s.callComposite(ctx, composite, request.Params.Arguments)
		s.logInvocation(composite.Name, started, response, isError)
		return encodeToolResult(response, isError), nil
	}
}

// callComposite validates arguments and executes workflow steps through the single-command execution layer.
func (s *Server) callComposite(ctx context.Context, composite compositeTool, rawArguments json.RawMessage) (toolResponse, bool) {
	parsed, err := buildCommandArguments(composite.tool, rawArguments)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	baseDir, err := s.workspace.resolve(parsed.WorkingDirectory)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	rawObject, err := decodeArgumentObject(rawArguments)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	response := toolResponse{
		Steps: make([]toolStep, 0, len(composite.Steps)),
	}
	// Validate derived working directories before running any step, so a later
	// step cannot escape the workspace after earlier steps already wrote files.
	for _, step := range composite.Steps {
		if step.WorkingDirectory == nil {
			continue
		}
		candidateDirectory, candidateErr := step.WorkingDirectory(baseDir, rawObject)
		if candidateErr != nil {
			return toolResponse{ExitCode: -1, Error: candidateErr.Error()}, true
		}
		if validateErr := s.workspace.validateCandidate(candidateDirectory); validateErr != nil {
			return toolResponse{ExitCode: -1, Error: validateErr.Error()}, true
		}
	}
	artifactSet := make(map[string]struct{})
	for _, step := range composite.Steps {
		commandTool, ok := s.tools[step.Tool]
		if !ok {
			response.ExitCode = -1
			response.Error = fmt.Sprintf(`composite tool "%s" references unavailable command "%s"`, composite.Name, step.Tool)
			return response, true
		}
		stepArguments := make(map[string]json.RawMessage, len(step.ArgumentNames)+1)
		for _, argumentName := range step.ArgumentNames {
			if rawValue, exists := rawObject[argumentName]; exists {
				stepArguments[argumentName] = rawValue
			}
		}
		if composite.MutationPlan {
			for _, reservedName := range []string{dryRunArgument, overwriteArgument} {
				if rawValue, exists := rawObject[reservedName]; exists {
					stepArguments[reservedName] = rawValue
				}
			}
		}
		stepDirectory := baseDir
		if step.WorkingDirectory != nil {
			stepDirectory, err = step.WorkingDirectory(baseDir, rawObject)
			if err != nil {
				response.ExitCode = -1
				response.Error = err.Error()
				return response, true
			}
		}
		resolvedStepDir, resolveErr := s.workspace.resolve(stepDirectory)
		if resolveErr != nil {
			response.ExitCode = -1
			response.Error = resolveErr.Error()
			response.Steps = append(response.Steps, toolStep{
				Name:     strings.Join(commandTool.Command, " "),
				ExitCode: -1,
				Error:    resolveErr.Error(),
			})
			return response, true
		}
		encodedDir, encodeErr := json.Marshal(resolvedStepDir)
		if encodeErr != nil {
			response.ExitCode = -1
			response.Error = encodeErr.Error()
			return response, true
		}
		stepArguments[workingDirectoryArgument] = encodedDir
		stepRawArguments, marshalErr := json.Marshal(stepArguments)
		if marshalErr != nil {
			response.ExitCode = -1
			response.Error = marshalErr.Error()
			return response, true
		}
		before, snapshotErr := takeWorkspaceSnapshot(s.workspace.root)
		if snapshotErr != nil {
			response.ExitCode = -1
			response.Error = fmt.Sprintf(`snapshot workspace before step "%s": %v`, strings.Join(commandTool.Command, " "), snapshotErr)
			return response, true
		}
		stepResponse, stepError := s.executeTool(ctx, commandTool, stepRawArguments, false)
		after, snapshotErr := takeWorkspaceSnapshot(s.workspace.root)
		if snapshotErr != nil {
			stepName := strings.Join(commandTool.Command, " ")
			response.Steps = append(response.Steps, toolStep{
				Name:     stepName,
				ExitCode: -1,
				Error:    snapshotErr.Error(),
			})
			response.ExitCode = -1
			response.Error = fmt.Sprintf(`snapshot workspace after step "%s": %v`, stepName, snapshotErr)
			return response, true
		}
		artifacts, truncated := changedPaths(before, after)
		artifacts = normalizeArtifactPaths(artifacts)
		response.ArtifactsTruncated = response.ArtifactsTruncated || truncated
		for _, artifact := range artifacts {
			artifactSet[artifact] = struct{}{}
		}
		stepResult := toolStep{
			Name:           strings.Join(commandTool.Command, " "),
			ExitCode:       stepResponse.ExitCode,
			Stdout:         stepResponse.Stdout,
			Stderr:         stepResponse.Stderr,
			TimedOut:       stepResponse.TimedOut,
			Error:          stepResponse.Error,
			Artifacts:      artifacts,
			PlannedChanges: append([]pathguard.PlanEntry{}, stepResponse.PlannedChanges...),
		}
		response.PlannedChanges = append(response.PlannedChanges, stepResponse.PlannedChanges...)
		response.Steps = append(response.Steps, stepResult)
		if stepError {
			if stepResult.Error == "" {
				stepResult.Error = fmt.Sprintf(`step "%s" exited with code %d`, stepResult.Name, stepResult.ExitCode)
				response.Steps[len(response.Steps)-1] = stepResult
			}
			response.ExitCode = stepResponse.ExitCode
			response.Error = fmt.Sprintf(`workflow step "%s" failed: %s`, stepResult.Name, stepResult.Error)
			response.Artifacts = sortedArtifactSet(artifactSet)
			return response, true
		}
	}
	response.Artifacts = sortedArtifactSet(artifactSet)
	response.NextSteps = append([]string{}, composite.NextSteps...)
	return response, false
}

// sortedArtifactSet converts an artifact set to a sorted slice.
func sortedArtifactSet(set map[string]struct{}) []string {
	items := make([]string, 0, len(set))
	for item := range set {
		items = append(items, item)
	}
	sort.Strings(items)
	return items
}
