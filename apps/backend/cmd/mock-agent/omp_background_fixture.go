//nolint:goconst // The literals are OMP wire field names; constants would hide the frame shapes.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	acp "github.com/coder/acp-go-sdk"
)

// ompBackgroundReleaseFileEnv names the file whose creation finishes the jobs.
// It is an environment variable because the prompt is visible in the chat.
const ompBackgroundReleaseFileEnv = "E2E_MOCK_AGENT_OMP_RELEASE_FILE"

const (
	ompFixtureBash = "bash"
	ompFixtureEval = "eval"
	ompFixtureTask = "task"

	ompFixtureRunning   = "running"
	ompFixtureCompleted = "completed"
	ompFixtureFailed    = "failed"
)

// ompFixtureJob is one synthetic OMP tool call and the background job it starts.
type ompFixtureJob struct {
	tool    string
	title   string
	kind    acp.ToolKind
	input   map[string]any
	jobIDs  []string
	started ompFixtureResult
	// progress is reported after the launch returned, while the job still runs.
	progress []ompFixtureResult
	finished ompFixtureResult
	outcome  string
	// summaries are the user-role notes OMP adds for the finished jobs.
	summaries []string
}

type ompFixtureResult struct {
	text    string
	details map[string]any
}

// emitOMPBackgroundFixture sends the frames of OMP background jobs. All data is
// synthetic. The shapes follow the OMP 19.8.11 source and the recorded frames in
// docs/plans/omp-background-work/protocol-evidence.md.
//
// OMP finishes the launch call while its job runs, keeps the prompt open, then
// reports the outcome on the launch call and wakes the agent in the same prompt.
// A cancelled prompt ends without an outcome, because OMP reports only while a
// prompt is open.
//
// Usage: /omp-background-fixture starts one bash job.
// /omp-background-fixture kinds starts an eval cell, a failing bash command, and
// a task batch.
func emitOMPBackgroundFixture(e *emitter, cmd string) {
	jobs := []ompFixtureJob{ompFixtureBuildJob()}
	launchText := "The production build and coverage run are in the background."
	wakeText := "The build passed and coverage is 91.4%."
	if fields := strings.Fields(cmd); len(fields) > 1 && strings.EqualFold(fields[1], "kinds") {
		jobs = []ompFixtureJob{ompFixtureEvalJob(), ompFixtureFailedJob(), ompFixtureTaskJob()}
		launchText = "Three kinds of work are running in the background."
		wakeText = "The bundle summary and link checks are done. The release notes failed."
	}

	calls := make([]acp.ToolCallId, len(jobs))
	for i, job := range jobs {
		calls[i] = nextToolID()
		e.startOMPJob(calls[i], job)
	}
	e.textWithID(launchText)

	ctx := e.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if err := waitForScriptFile(ctx, os.Getenv(ompBackgroundReleaseFileEnv)); err != nil {
		if ctx.Err() == nil {
			e.text(fmt.Sprintf("Script error: %s: %v", ompBackgroundReleaseFileEnv, err))
		}
		return
	}

	for i, job := range jobs {
		e.finishOMPJob(calls[i], job)
	}
	for _, job := range jobs {
		for _, summary := range job.summaries {
			e.ompUpdate(acp.UpdateUserMessageText(summary))
		}
	}
	e.textWithID(wakeText)
	// Browser tests use this record to order the wake against later prompts.
	traceACP("omp_wake_sent", string(e.sid), nil)
}

func (e *emitter) startOMPJob(id acp.ToolCallId, job ompFixtureJob) {
	start := acp.StartToolCall(id, job.title,
		acp.WithStartName(job.tool),
		acp.WithStartKind(job.kind),
		acp.WithStartStatus(acp.ToolCallStatusPending),
		acp.WithStartRawInput(job.input),
	)
	terminal := "omp-terminal-" + string(id)
	if job.tool == ompFixtureBash {
		// Kandev advertises terminal_output, so OMP draws bash output in a
		// display terminal.
		start.ToolCall.Content = ompTerminalContent(terminal)
		start.ToolCall.Meta = map[string]any{
			"terminal_info": map[string]any{"terminal_id": terminal, "cwd": "/workspace"},
		}
	}
	e.ompUpdate(start)
	e.ompJobUpdate(id, job, job.started, acp.ToolCallStatusCompleted, ompFixtureRunning, map[string]any{
		"terminal_output": map[string]any{
			"terminal_id": terminal,
			"data":        fmt.Sprintf("[running in the background as %s]\n", job.jobIDs[0]),
		},
	})

	if job.tool == ompFixtureBash {
		// An open display terminal replaces the raw output of running updates.
		e.ompUpdate(acp.UpdateToolCall(id,
			acp.WithUpdateStatus(acp.ToolCallStatusInProgress),
			acp.WithUpdateContent(ompTerminalContent(terminal)),
		))
		return
	}
	for _, progress := range job.progress {
		e.ompJobUpdate(id, job, progress, acp.ToolCallStatusInProgress, ompFixtureRunning, nil)
	}
}

func (e *emitter) finishOMPJob(id acp.ToolCallId, job ompFixtureJob) {
	status := acp.ToolCallStatusCompleted
	var exitCode any = 0
	if job.outcome != ompFixtureCompleted {
		status = acp.ToolCallStatusFailed
		exitCode = job.finished.details["exitCode"]
	}
	e.ompJobUpdate(id, job, job.finished, status, job.outcome, map[string]any{
		"terminal_exit": map[string]any{
			"terminal_id": "omp-terminal-" + string(id), "exit_code": exitCode, "signal": nil,
		},
	})
}

// ompJobUpdate reports a job state on the call that launched the job. Only bash
// calls have a display terminal, so terminalMeta applies only to them.
func (e *emitter) ompJobUpdate(
	id acp.ToolCallId, job ompFixtureJob, result ompFixtureResult,
	status acp.ToolCallStatus, state string, terminalMeta map[string]any,
) {
	async := map[string]any{"state": state, "jobId": job.jobIDs[0], "type": job.tool}
	if len(job.jobIDs) > 1 {
		async["jobIds"] = job.jobIDs
	}
	details := map[string]any{"async": async}
	for key, value := range result.details {
		details[key] = value
	}
	update := acp.UpdateToolCall(id,
		acp.WithUpdateStatus(status),
		acp.WithUpdateContent([]acp.ToolCallContent{acp.ToolContent(acp.TextBlock(result.text))}),
		acp.WithUpdateRawOutput(map[string]any{
			"content": []any{map[string]any{"type": "text", "text": result.text}},
			"details": details,
		}),
	)
	if job.tool == ompFixtureBash {
		update.ToolCallUpdate.Content = ompTerminalContent("omp-terminal-" + string(id))
		update.ToolCallUpdate.Meta = terminalMeta
	}
	e.ompUpdate(update)
}

func (e *emitter) ompUpdate(update acp.SessionUpdate) {
	_ = e.conn.SessionUpdate(e.ctx, acp.SessionNotification{SessionId: e.sid, Update: update})
}

func ompTerminalContent(id string) []acp.ToolCallContent {
	return []acp.ToolCallContent{acp.ToolTerminalRef(id)}
}

func ompBackgroundNotice(jobID string, timeoutSeconds int) string {
	return fmt.Sprintf("[backgrounded as %s, deadline %ds total; result arrives as follow-up; never poll]",
		jobID, timeoutSeconds)
}

func ompFixtureBuildJob() ompFixtureJob {
	const command = "pnpm run build --mode production\npnpm run test:coverage --reporter=dot"
	return ompFixtureJob{
		tool: ompFixtureBash, title: "$ " + command, kind: acp.ToolKindExecute,
		input:  map[string]any{"command": command},
		jobIDs: []string{"pnpm-build"},
		started: ompFixtureResult{
			text:    ompBackgroundNotice("pnpm-build", 300),
			details: map[string]any{"timeoutSeconds": 300},
		},
		finished: ompFixtureResult{
			text: "Build finished: 214 modules\nTests: 128 passed\nCoverage: 91.4%\n\n[took 75.02s]",
			details: map[string]any{
				"timeoutSeconds": 300, "wallTimeMs": 75020, "wallTimeNoticeEmitted": true,
			},
		},
		outcome: ompFixtureCompleted,
		summaries: []string{
			"Background job pnpm-build finished after 1m15s: " + strings.ReplaceAll(command, "\n", " "),
		},
	}
}

func ompFixtureFailedJob() ompFixtureJob {
	const command = "make release-notes"
	return ompFixtureJob{
		tool: ompFixtureBash, title: "$ " + command, kind: acp.ToolKindExecute,
		input:  map[string]any{"command": command},
		jobIDs: []string{"make-release"},
		started: ompFixtureResult{
			text:    ompBackgroundNotice("make-release", 300),
			details: map[string]any{"timeoutSeconds": 300},
		},
		finished: ompFixtureResult{
			text: "Missing changelog entry for 2.4.0\n\n[took 62.40s]\n\n[exit code 2]",
			details: map[string]any{
				"timeoutSeconds": 300, "wallTimeMs": 62400, "wallTimeNoticeEmitted": true, "exitCode": 2,
			},
		},
		outcome:   ompFixtureFailed,
		summaries: []string{"Background job make-release failed (exit code 2) after 1m2s: " + command},
	}
}

func ompFixtureEvalJob() ompFixtureJob {
	const (
		title = "Summarize bundle sizes"
		code  = "sizes = load_sizes('dist')\nprint(sum(sizes.values()))"
	)
	details := func(output, status string) map[string]any {
		return map[string]any{
			"language": "python", "languages": []any{"python"},
			"cells": []any{map[string]any{
				"index": 0, "title": title, "code": code, "language": "python",
				"output": output, "status": status,
			}},
		}
	}
	return ompFixtureJob{
		tool: ompFixtureEval, title: "[py] " + title + "\n" + code, kind: acp.ToolKindExecute,
		input:  map[string]any{"language": "py", "title": title, "code": code},
		jobIDs: []string{"summarize-bundle"},
		started: ompFixtureResult{
			text:    ompBackgroundNotice("summarize-bundle", 30),
			details: details("", ompFixtureRunning),
		},
		progress:  []ompFixtureResult{{text: "", details: details("", ompFixtureRunning)}},
		finished:  ompFixtureResult{text: "Total: 1.8 MB", details: details("Total: 1.8 MB", "complete")},
		outcome:   ompFixtureCompleted,
		summaries: []string{"Background job summarize-bundle finished after 34.2s: " + title},
	}
}

func ompFixtureTaskJob() ompFixtureJob {
	agents := []string{"CheckLinks", "CheckExamples"}
	const agent = "scout"
	tasks := make([]any, len(agents))
	for i, name := range agents {
		tasks[i] = map[string]any{
			"name": name, "agent": agent, "task": "Report problems in the guides.", "solutionSpace": "read only",
		}
	}
	details := func(statuses ...string) map[string]any {
		progress := make([]any, len(agents))
		for i, name := range agents {
			progress[i] = map[string]any{
				"index": i, "id": name, "agent": agent, "agentSource": "bundled", "status": statuses[i],
				"task": "Report problems in the guides.", "recentTools": []any{}, "recentOutput": []any{},
				"toolCount": 0, "requests": 0, "tokens": 0, "cost": 0, "durationMs": 0,
			}
		}
		return map[string]any{
			"projectAgentsDir": nil, "results": []any{}, "totalDurationMs": 0, "progress": progress,
		}
	}
	return ompFixtureJob{
		tool: ompFixtureTask, title: ompFixtureTask, kind: acp.ToolKindOther,
		input:  map[string]any{"context": "Review the documentation.", "tasks": tasks},
		jobIDs: agents,
		started: ompFixtureResult{
			text: "Spawned 2 background agents using scout.\n" +
				"- `CheckLinks` (job `CheckLinks`)\n- `CheckExamples` (job `CheckExamples`)",
			details: details("pending", "pending"),
		},
		progress: []ompFixtureResult{
			{text: "Running background task CheckLinks...", details: details(ompFixtureRunning, "pending")},
			{text: "Background task CheckLinks complete.", details: details(ompFixtureCompleted, ompFixtureRunning)},
		},
		finished: ompFixtureResult{
			text:    "Background task CheckExamples complete.",
			details: details(ompFixtureCompleted, ompFixtureCompleted),
		},
		outcome: ompFixtureCompleted,
		summaries: []string{
			"Background job CheckLinks finished after 41.0s: CheckLinks",
			"Background job CheckExamples finished after 58.3s: CheckExamples",
		},
	}
}
