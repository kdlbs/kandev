package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
)

// ompFixtureStates lists the job states reported on tool updates, in order.
func ompFixtureStates(updates []recordedUpdate) []string {
	var states []string
	for _, update := range updates {
		call := update.notification.Update.ToolCallUpdate
		if call == nil {
			continue
		}
		output, _ := call.RawOutput.(map[string]any)
		details, _ := output["details"].(map[string]any)
		if async, ok := details["async"].(map[string]any); ok {
			states = append(states, async["state"].(string))
		}
	}
	return states
}

func ompFixtureHasText(updates []recordedUpdate, text string) bool {
	for _, update := range updates {
		if getTextContent(update) == text {
			return true
		}
	}
	return false
}

func TestOMPBackgroundFixtureHoldsItsPromptUntilRelease(t *testing.T) {
	const wakeText = "The build passed and coverage is 91.4%."
	for name, cancelled := range map[string]bool{"released": false, "cancelled": true} {
		t.Run(name, func(t *testing.T) {
			release := filepath.Join(t.TempDir(), "omp.release")
			t.Setenv(ompBackgroundReleaseFileEnv, release)
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				e, recorder := newTestEmitter()
				e.ctx = ctx
				returned := make(chan struct{})
				go func() {
					handlePrompt(e, "/omp-background-fixture", modelFast)
					close(returned)
				}()
				synctest.Wait()
				select {
				case <-returned:
					t.Fatal("the prompt must stay open while the job runs")
				default:
				}
				if states := ompFixtureStates(recorder.getUpdates()); len(states) != 1 || states[0] != "running" {
					t.Fatalf("states before release = %v, want [running]", states)
				}

				if cancelled {
					cancel()
				} else if err := os.WriteFile(release, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				<-returned

				states := ompFixtureStates(recorder.getUpdates())
				woke := ompFixtureHasText(recorder.getUpdates(), wakeText)
				if cancelled {
					if len(states) != 1 || woke {
						t.Fatalf("a cancelled prompt reported states %v, wake %v", states, woke)
					}
					return
				}
				if len(states) != 2 || states[1] != "completed" || !woke {
					t.Fatalf("after release states = %v, wake %v", states, woke)
				}
			})
		})
	}
}
