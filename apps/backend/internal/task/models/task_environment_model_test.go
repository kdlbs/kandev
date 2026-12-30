package models

import "testing"

func TestTaskEnvironmentToAPIExcludesSpritesTokenSecretID(t *testing.T) {
	environment := &TaskEnvironment{
		ID:                   "environment-sprites",
		TaskID:               "task-sprites",
		SpritesTokenSecretID: "encrypted-secret-reference",
	}

	api := environment.ToAPI()
	if _, exposed := api["sprites_token_secret_id"]; exposed {
		t.Fatal("Sprites token secret reference appeared in TaskEnvironment API")
	}
}
