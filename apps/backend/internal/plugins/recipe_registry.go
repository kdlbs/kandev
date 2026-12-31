package plugins

import (
	"embed"
	"errors"
	"fmt"
)

//go:embed recipes/tasks.d.ts recipes/tasks.tsx
var tasksRecipeFiles embed.FS

var (
	tasksRecipeDTS     = mustTasksRecipeFile("recipes/tasks.d.ts")
	tasksRecipeStarter = mustTasksRecipeFile("recipes/tasks.tsx")
	tasksRecipeVersion = sha256Hex(tasksRecipeDTS)

	// ErrUnknownRecipe means the requested starter recipe does not exist.
	ErrUnknownRecipe = errors.New("unknown recipe")
)

// TasksBoardExampleSource is the board example shown to plugin authors. It
// must compile against the tasks recipe and the real host components.
const TasksBoardExampleSource = `export default function Board() {
  return (
    <TasksFrame>
      {({ steps, openTask }) => (
        <Columns>
          {steps.map((step) => (
            <Column key={step.name} title={step.name} count={step.tasks.length}>
              {step.tasks.map((task) => <TaskRow key={task.id} task={task} onOpen={openTask} />)}
            </Column>
          ))}
        </Columns>
      )}
    </TasksFrame>
  );
}`

type recipeSpec struct {
	name                string
	dts                 []byte
	starter             []byte
	version             string
	frameName           string
	missingFrameCode    string
	missingFrameMessage string
	moduleTemplate      string
	// data is what a view of this recipe reads beyond the selected chat
	// status. A card needs the person's approval for it.
	data string
}

var recipeRegistry = map[string]recipeSpec{
	draftRecipeStatus: {
		name:                draftRecipeStatus,
		dts:                 statusRecipeDTS,
		starter:             statusRecipeStarter,
		version:             statusRecipeVersion,
		frameName:           "StatusFrame",
		missingFrameCode:    "missing_status_frame",
		missingFrameMessage: "The view must render StatusFrame",
		moduleTemplate:      recipeModuleTemplate,
	},
	draftRecipeTasks: {
		name:                draftRecipeTasks,
		dts:                 tasksRecipeDTS,
		starter:             tasksRecipeStarter,
		version:             tasksRecipeVersion,
		frameName:           "TasksFrame",
		missingFrameCode:    "missing_tasks_frame",
		missingFrameMessage: "The view must render TasksFrame",
		moduleTemplate:      recipeTasksModuleTemplate,
		data:                cardDataTasks,
	},
}

func lookupRecipe(name string) (recipeSpec, error) {
	spec, ok := recipeRegistry[name]
	if !ok {
		return recipeSpec{}, fmt.Errorf("%w: %q", ErrUnknownRecipe, name)
	}
	return spec, nil
}

func mustTasksRecipeFile(name string) []byte {
	data, err := tasksRecipeFiles.ReadFile(name)
	if err != nil {
		panic(fmt.Sprintf("read embedded recipe %s: %v", name, err))
	}
	return data
}

const recipeTasksModuleTemplate = `/* eslint-disable no-unused-vars */
window.registerKandevPlugin(%s, {
  initialize(registry, host) {
    const React = host.React;
    const { Card, CardHeader, CardTitle, CardContent, Badge, Action, TaskList, TaskRow, Columns, Column } = host.ui;
    const tasksResource = host.dataV1.openTasks();
    const openTask = (id) => host.dataV1.openTask(id);
    const openChat = () => host.dataV1.openChat();
    const TasksFrame = (props) => React.createElement(host.ui.TasksFrame, { ...props, resource: tasksResource, onOpenTask: openTask, onStart: openChat });
%s
    registry.registerRoute(%s, function PluginView() {
      return React.createElement(%s, { openChat });
    });
  },
}, import.meta.url);
`
