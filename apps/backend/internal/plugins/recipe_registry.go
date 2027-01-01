package plugins

import (
	"embed"
	"errors"
	"fmt"
)

//go:embed recipes/env.d.ts recipes/card.d.ts recipes/*.tsx
var recipeFiles embed.FS

var (
	cardRecipeEnvDTS  = mustRecipeFile("recipes/env.d.ts")
	cardRecipeDTS     = mustRecipeFile("recipes/card.d.ts")
	cardRecipeVersion = sha256Hex([]byte(string(cardRecipeEnvDTS) + "\x00" + string(cardRecipeDTS)))
	cardRecipeTypes   = string(cardRecipeDTS)

	// ErrUnknownRecipe means the requested starter recipe does not exist.
	ErrUnknownRecipe = errors.New("unknown recipe")
)

type recipeSpec struct {
	starter []byte
	version string
}

var recipeRegistry = map[string]recipeSpec{
	draftRecipeStatus:  recipe(draftRecipeStatus),
	draftRecipeTasks:   recipe(draftRecipeTasks),
	draftRecipeBoard:   recipe(draftRecipeBoard),
	draftRecipeTodo:    recipe(draftRecipeTodo),
	draftRecipeNotes:   recipe(draftRecipeNotes),
	draftRecipeSummary: recipe(draftRecipeSummary),
	draftRecipeStandup: recipe(draftRecipeStandup),
}

var (
	statusRecipeStarter = recipeRegistry[draftRecipeStatus].starter
	tasksRecipeStarter  = recipeRegistry[draftRecipeTasks].starter
)

func recipe(name string) recipeSpec {
	return recipeSpec{starter: mustRecipeFile("recipes/" + name + ".tsx"), version: cardRecipeVersion}
}

func lookupRecipe(name string) (recipeSpec, error) {
	spec, ok := recipeRegistry[name]
	if !ok {
		return recipeSpec{}, fmt.Errorf("%w: %q", ErrUnknownRecipe, name)
	}
	return spec, nil
}

func mustRecipeFile(name string) []byte {
	data, err := recipeFiles.ReadFile(name)
	if err != nil {
		panic(fmt.Sprintf("read embedded recipe %s: %v", name, err))
	}
	return data
}
