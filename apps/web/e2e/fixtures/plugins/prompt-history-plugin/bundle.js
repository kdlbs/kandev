/**
 * Native JS UI bundle for the kandev-plugin-e2e fixture plugin
 * (docs/plans/plugins/PLUGIN-API.md). A self-contained ES module — no
 * imports, no bundled React — that calls `window.registerKandevPlugin(id,
 * plugin)` at evaluation time and, on `initialize(registry, host)`,
 * registers a nav item, a top-level route, a `task-sidebar` slot component,
 * a `main-top-bar` slot component, a `task.created` WS handler, and the
 * `open-demo` keybinding (declared in manifest.yaml's `ui.keybindings`,
 * default `mod+alt+shift+j`) which opens a `host.openModal(...)` demo modal
 * containing a `host.ui` Tooltip. Uses only host.React/host.jsx/host.ui.
 *
 * The plugin page also renders a `host.theme` readout kept current purely
 * through `host.onThemeChange`, so an e2e can flip the app theme for real and
 * prove the subscription fires in a browser (jsdom's MutationObserver is a
 * shim, and jsdom cannot open a Radix tooltip from synthetic hover at all),
 * plus a button that fires `host.toast.error` against the real sonner
 * instance the app mounts.
 *
 * It also registers the plugin-hooks surface this fixture exists to drive
 * end to end: a "Notes" task panel (registerTaskPanel, mobile-enabled) that
 * round-trips a single per-user document through host.storage
 * (get on mount, debounced set, subscribe to pick up a write from another
 * tab/surface), task-card indicator/tag components, generic task-row metadata,
 * and task-menu actions under the "edit" and "primary" groups. It registers a
 * task-list facet (registerTaskListFacet) whose values come from a workspace
 * user-state document, so /tasks facet sort and grouping can be exercised
 * against real plugin registrations. It also
 * registers one composer action on all three composer slots
 * (chat-input-actions, task-create-input-actions, new-session-input-actions),
 * which is how the e2e suite exercises PluginComposerCapability against real
 * native composers rather than a mock.
 *
 * The task-created counter lives in module scope (not component state) with
 * a tiny listener set, so it survives across route navigations (the page
 * component unmounts/remounts as the user navigates away and back).
 */
/* eslint-disable max-lines, max-lines-per-function -- The fixture is the literal self-contained, dependency-free browser bundle exercised and hashed by E2E. */
(function () {
  var moduleCount = 0;
  var listeners = new Set();
  // Synchronous facet reads use a per-workspace cache, hydrated and refreshed
  // through host.storage. The browser hook is only for getValues failure tests.
  // The cache itself lives inside initialize(): the host revokes this plugin's
  // storage subscriptions on disable, so a cache that outlived a re-enable would
  // never be re-read or re-subscribed.
  var facetListeners = new Set();

  function notifyFacetListeners() {
    facetListeners.forEach(function (fn) {
      fn();
    });
  }

  function emit() {
    listeners.forEach(function (fn) {
      fn(moduleCount);
    });
  }

  function incrementCount() {
    moduleCount += 1;
    emit();
  }

  function useCounter(React) {
    var state = React.useState(moduleCount);
    var count = state[0];
    var setCount = state[1];
    React.useEffect(function () {
      setCount(moduleCount);
      listeners.add(setCount);
      return function () {
        listeners.delete(setCount);
      };
    }, []);
    return count;
  }

  var FIXTURE_REPOSITORY_ID = "fixture-repository";
  var FIXTURE_HELLO_PATH = "/plugins/e2e-hello";
  var FIXTURE_INTEGRATION_ID = "e2e-integration";
  var FIXTURE_MANAGED_CHAT_PATH = "/plugins/e2e-managed-chat";
  var FIXTURE_SIDEBAR_SECTION = "sidebar-footer";
  var PROVIDER_ID = "fixture-source-control";
  var FIXTURE_ACTION_ICON_PATH = "M5 12h14M12 5v14";
  var PULL_REQUEST_URL =
    "https://bitbucket.example.test/projects/TEAM/repos/fixture/pull-requests/42";
  var REPOSITORY_URL = "https://bitbucket.example.test/scm/TEAM/fixture.git";

  function fixtureRepository() {
    return {
      id: FIXTURE_REPOSITORY_ID,
      repositoryId: FIXTURE_REPOSITORY_ID,
      owner: "TEAM",
      ownerOrProject: "TEAM",
      name: "fixture",
      repositoryName: "fixture",
      fullName: "TEAM/fixture",
      url: REPOSITORY_URL,
      cloneUrl: REPOSITORY_URL,
      providerHost: "bitbucket.example.test",
      defaultBranch: "main",
      private: true,
    };
  }

  function abortableRefresh(signal) {
    return new Promise(function (_resolve, reject) {
      if (signal.aborted) {
        reject(new Error("fixture review refresh aborted"));
        return;
      }
      signal.addEventListener(
        "abort",
        function () {
          reject(new Error("fixture review refresh aborted"));
        },
        { once: true },
      );
    });
  }

  window.registerKandevPlugin("kandev-plugin-e2e", {
    initialize: function (registry, host) {
      registry.registerComponent(
        "notification-formatter",
        function FixtureFormatter({ slotProps: props }) {
          const h = host.jsx;
          const { t } = host.i18n.useTranslation();
          const [notice, setNotice] = host.React.useState(null);
          const [prepared, setPrepared] = host.React.useState(null);
          const prepare = async () => {
            const receipt = await host.api.invokeAction("notification.prepare", {
              notificationProviderId: props.provider.id,
              notificationFormatter: {
                installationId: props.formatter.installation_id,
                formatterKey: props.formatter.key,
                expectedBindingRevision: props.binding?.revision ?? "",
                mode: "candidate",
              },
              body: {},
            });
            setPrepared(receipt);
            setNotice({ kind: "formatterPrepared" });
            return receipt;
          };
          host.useSettingsSaveContributor({
            id: `fixture-formatter:${props.provider.id}`,
            order: 40,
            revision: JSON.stringify([props.selectionChanged, prepared?.revision]),
            isDirty: Boolean(props.selectionChanged && !prepared),
            save: prepare,
            discard: () => {
              setPrepared(null);
              setNotice(null);
            },
          });
          let noticeText = "";
          if (notice) noticeText = notice.kind === "preview" ? notice.title : t(notice.kind);
          return h(
            "div",
            { "data-testid": "fixture-notification-formatter", className: "space-y-3" },
            h(
              host.ui.Button,
              {
                type: "button",
                className: "cursor-pointer [@media(pointer:coarse)]:min-h-11",
                "data-testid": "fixture-formatter-preview",
                onClick: async () => {
                  const result = await props.previewConfiguration({}, "session.failed", "normal");
                  setNotice({ kind: "preview", title: result.title });
                },
              },
              t("formatterPreview"),
            ),
            h(
              host.ui.Button,
              {
                type: "button",
                className: "cursor-pointer [@media(pointer:coarse)]:min-h-11",
                "data-testid": "fixture-formatter-activate",
                onClick: async () => {
                  const receipt = prepared ?? (await prepare());
                  await props.activateConfiguration(receipt, props.binding?.revision ?? "");
                  setNotice({ kind: "formatterActive" });
                },
              },
              t("formatterActivate"),
            ),
            h("p", { role: "status", "data-testid": "fixture-formatter-status" }, noticeText),
          );
        },
      );
      var React = host.React;
      registry.registerFileViewer({
        id: "stl",
        Component: function FixtureFilePreview(props) {
          var state = React.useState(null);
          React.useEffect(
            function () {
              var controller = new AbortController();
              props
                .readBytes(controller.signal)
                .then(function (bytes) {
                  if (!controller.signal.aborted) state[1](bytes.byteLength);
                })
                .catch(function () {});
              return function () {
                controller.abort();
              };
            },
            [props.file.generation],
          );
          return React.createElement("div", { "data-testid": "fixture-file-preview" }, state[0]);
        },
      });

      var jsx = host.jsx;
      var ui = host.ui;

      function renderActionGroup(actions, label) {
        if (!actions.length) return null;
        if (ui.ActionGroup) {
          return jsx(ui.ActionGroup, { label: label, children: actions });
        }
        return jsx(React.Fragment, { children: actions });
      }

      // Reads host.theme once on mount, then tracks it purely through
      // host.onThemeChange — so the readout only stays correct if the
      // subscription actually fires. Also counts notifications, proving the
      // host does not re-notify on unrelated <html> class churn.
      function useHostTheme() {
        var state = React.useState(function () {
          return { theme: host.theme, changes: 0 };
        });
        var value = state[0];
        var setValue = state[1];
        React.useEffect(function () {
          return host.onThemeChange(function (next) {
            setValue(function (prev) {
              return { theme: next, changes: prev.changes + 1 };
            });
          });
        }, []);
        return value;
      }

      function IntegrationSettingsPage(props) {
        var workspaceId = props.workspaceId || "";
        var publishedState = React.useState("unknown");
        var published = publishedState[0];
        var setPublished = publishedState[1];
        function publish(enabled) {
          host.setIntegrationEnabled(FIXTURE_INTEGRATION_ID, workspaceId, enabled);
          setPublished(enabled ? "enabled" : "disabled");
        }
        return jsx(
          "div",
          {
            "data-testid": "fixture-integration-settings",
            style: { display: "grid", gap: "8px" },
          },
          jsx("p", { "data-testid": "fixture-integration-workspace" }, workspaceId),
          jsx("p", { "data-testid": "fixture-integration-state" }, published),
          jsx(
            "button",
            {
              type: "button",
              "data-testid": "fixture-integration-enable",
              style: { minHeight: "44px", padding: "8px 12px" },
              onClick: function () {
                publish(true);
              },
            },
            "Publish enabled",
          ),
          jsx(
            "button",
            {
              type: "button",
              "data-testid": "fixture-integration-disable",
              style: { minHeight: "44px", padding: "8px 12px" },
              onClick: function () {
                publish(false);
              },
            },
            "Publish disabled",
          ),
        );
      }

      function PluginPage() {
        var count = useCounter(React);
        var creationContext = host.context.getTaskCreationContext(
          host.context.getActiveWorkspaceId(),
        );
        var connectionState = React.useState("Not checked");
        var connection = connectionState[0];
        var setConnection = connectionState[1];
        var themeState = useHostTheme();
        function checkConnection() {
          host.api
            .invokeAction("connection-status", {
              workspaceId: host.store.getState().workspaces.activeId || undefined,
            })
            .then(function (result) {
              setConnection(
                result.connected ? "Connected" : result.error || "Connection unavailable",
              );
            })
            .catch(function (error) {
              setConnection(error instanceof Error ? error.message : "Connection unavailable");
            });
        }
        return jsx(
          "div",
          { id: "hello-plugin-page-root" },
          jsx("h1", { id: "hello-plugin-page" }, "Hello E2E"),
          jsx("input", { "aria-label": "Plugin draft", type: "text" }),
          jsx("span", {
            hidden: true,
            "data-testid": "fixture-task-creation-context",
            "data-workspace": creationContext && creationContext.workspaceId,
            "data-workflow": creationContext && creationContext.workflowId,
            "data-step": creationContext && creationContext.defaultStepId,
          }),
          jsx("span", { id: "hello-task-counter" }, String(count)),
          jsx(
            "button",
            {
              id: "fixture-connection-status",
              "data-testid": "fixture-connection-status",
              type: "button",
              onClick: checkConnection,
            },
            "Check Bitbucket connection",
          ),
          jsx(
            "span",
            { id: "fixture-connection-result", "data-testid": "fixture-connection-result" },
            connection,
          ),
          jsx(
            "span",
            {
              "data-testid": "hello-theme-readout",
              "data-theme-changes": String(themeState.changes),
            },
            themeState.theme,
          ),
          // host.toast is a per-plugin Proxy over sonner; unit tests only ever
          // see it against a mocked sonner, so this button is how an e2e
          // proves a real toast renders and that .error does NOT file a
          // frontend-error report.
          jsx(
            "button",
            {
              "data-testid": "hello-toast-error",
              onClick: function () {
                host.toast.error("Plugin toast error");
              },
            },
            "toast error",
          ),
        );
      }

      function ManagedChatPage() {
        var config = window.__e2eManagedChatConfig || {};
        var workspaceId = config.workspaceId || host.store.getState().workspaces.activeId || "";
        var agentProfileId = config.agentProfileId || "";
        var instances = Array.isArray(config.instances) ? config.instances : [];
        var selection = React.useState(config.selectedInstanceKey || "");
        var selectedKey = selection[0];
        var setSelectedKey = selection[1];
        var initialSnapshot = {
          workspaceId: workspaceId,
          instanceKey: selectedKey,
          taskId: "",
          sessionId: null,
          revision: 0,
          sessionResourceVersion: "",
          state: "loading",
          pendingInteractions: [],
        };
        var snapshotState = React.useState(initialSnapshot);
        var snapshot = snapshotState[0];
        var setSnapshot = snapshotState[1];
        var selectedKeyRef = React.useRef(selectedKey);
        var loadGeneration = React.useRef(0);

        function publishSnapshot(next) {
          setSnapshot(next);
        }

        function invoke(key, body) {
          return host.api.invokeAction(key, { workspaceId: workspaceId, body: body });
        }

        function mapInput(receipt) {
          return {
            hostInputId: receipt.host_input_id,
            occurrenceKey: receipt.occurrence_key || "",
            sequence: receipt.sequence || 0,
            origin: receipt.origin,
            payload: receipt.payload || "",
            coalesceKey: receipt.coalesce_key || "",
            conversationRevision: receipt.conversation_revision || 0,
            state: receipt.state,
            createdAt: receipt.created_at || "",
            updatedAt: receipt.updated_at || "",
            queueEntryId: receipt.queue_entry_id || "",
            executionId: receipt.execution_id || "",
            turnId: receipt.turn_id || "",
            supersededBy: receipt.superseded_by || "",
          };
        }

        function mapInteractionOption(option) {
          return {
            id: option.option_id,
            label: option.label,
            description: option.description || undefined,
          };
        }

        function mapInteraction(interaction) {
          return {
            id: interaction.id,
            kind: interaction.kind,
            title: interaction.title || "",
            context: interaction.context || undefined,
            expectedResourceVersion: interaction.resource_version || "",
            agentDisconnected: interaction.agent_disconnected,
            options: (interaction.options || []).map(mapInteractionOption),
            questions: (interaction.questions || []).map(function (question) {
              return {
                id: question.id,
                title: question.title || "",
                prompt: question.prompt || undefined,
                options: (question.options || []).map(mapInteractionOption),
              };
            }),
          };
        }

        function managedState(response, reason) {
          if (response.managed_conversation_supported) {
            return response.desired_paused ? "paused" : "ready";
          }
          return reason === "capability_not_approved" ? "revoked" : "unsupported";
        }

        function mapSnapshot(response, instanceKey) {
          var reason = response.managed_conversation_reason || "";
          var state = managedState(response, reason);
          return {
            workspaceId: workspaceId,
            instanceKey: response.instance_key || instanceKey,
            taskId: response.task_id || "",
            sessionId: response.session_id || null,
            revision: response.revision || 0,
            sessionResourceVersion: response.session_resource_version || "",
            executionId: response.execution_id || undefined,
            sessionState: response.session_state || undefined,
            state: state,
            readOnly: false,
            statusReason: reason || undefined,
            recoverySupported: response.recovery_supported || false,
            recoveryReason: response.recovery_reason || undefined,
            pendingInteractions: (response.pending_interactions || []).map(mapInteraction),
          };
        }

        function readStatus(instanceKey) {
          return invoke("managed-conversation-status", { instance_key: instanceKey }).then(
            function (response) {
              var next = mapSnapshot(response, instanceKey);
              if (selectedKeyRef.current === instanceKey) publishSnapshot(next);
              return next;
            },
          );
        }

        function checkCommand(result) {
          if (["APPLIED", "ALREADY_APPLIED", "NO_CHANGE"].indexOf(result.status) === -1) {
            throw new Error(result.reason || "Managed conversation command was not accepted");
          }
        }

        function loadInstance(instanceKey) {
          var generation = ++loadGeneration.current;
          selectedKeyRef.current = instanceKey;
          publishSnapshot({
            workspaceId: workspaceId,
            instanceKey: instanceKey,
            taskId: "",
            sessionId: null,
            revision: 0,
            sessionResourceVersion: "",
            state: "loading",
            pendingInteractions: [],
          });
          return invoke("managed-conversation-ensure", {
            instance_key: instanceKey,
            agent_profile_id: agentProfileId,
          })
            .then(function () {
              return invoke("managed-conversation-status", { instance_key: instanceKey });
            })
            .then(function (response) {
              if (generation === loadGeneration.current)
                publishSnapshot(mapSnapshot(response, instanceKey));
            })
            .catch(function () {
              if (generation === loadGeneration.current) {
                publishSnapshot({
                  workspaceId: workspaceId,
                  instanceKey: instanceKey,
                  taskId: "",
                  sessionId: null,
                  revision: 0,
                  sessionResourceVersion: "",
                  state: "unavailable",
                  pendingInteractions: [],
                });
              }
            });
        }

        React.useEffect(
          function () {
            void loadInstance(selectedKey);
          },
          [selectedKey],
        );

        var controller = {
          getStatus: function () {
            return readStatus(selectedKeyRef.current);
          },
          listInputs: function (input) {
            return invoke("managed-conversation-inputs", {
              instance_key: selectedKeyRef.current,
              sequence_cursor: input.sequenceCursor,
              limit: input.limit,
            }).then(function (response) {
              return {
                inputs: (response.inputs || []).map(mapInput),
                nextSequenceCursor: response.next_sequence_cursor || 0,
                hasMore: response.has_more || false,
              };
            });
          },
          enqueue: function (input) {
            return invoke("managed-conversation-enqueue", {
              instance_key: selectedKeyRef.current,
              request_id: input.requestId,
              idempotency_key: input.idempotencyKey,
              expected_revision: input.expectedConversationRevision,
              occurrence_key: input.occurrenceKey,
              payload: input.payload,
            }).then(function (response) {
              checkCommand(response);
              if (!response.input) throw new Error("Host did not return an input receipt");
              return { receipt: mapInput(response.input) };
            });
          },
          cancelInput: function (input) {
            return invoke("managed-conversation-cancel", {
              instance_key: selectedKeyRef.current,
              request_id: input.requestId,
              idempotency_key: input.idempotencyKey,
              expected_revision: input.expectedConversationRevision,
              host_input_id: input.hostInputId,
              expected_execution_id: input.expectedExecutionId,
            }).then(checkCommand);
          },
          setPaused: function (input) {
            var key = input.paused ? "managed-conversation-pause" : "managed-conversation-resume";
            return invoke(key, {
              instance_key: selectedKeyRef.current,
              request_id: input.requestId,
              idempotency_key: input.idempotencyKey,
              expected_revision: input.expectedConversationRevision,
            }).then(function (result) {
              checkCommand(result);
              return readStatus(selectedKeyRef.current);
            });
          },
          recover: function (input) {
            return invoke("managed-conversation-recover", {
              instance_key: selectedKeyRef.current,
              request_id: input.requestId,
              idempotency_key: input.idempotencyKey,
              expected_revision: input.expectedConversationRevision,
              expected_session_resource_version: input.expectedSessionResourceVersion,
              expected_execution_id: input.expectedExecutionId,
            }).then(function (result) {
              checkCommand(result);
              return readStatus(selectedKeyRef.current);
            });
          },
          respondToPermission: function (input) {
            return invoke("managed-conversation-permission-response", {
              instance_key: selectedKeyRef.current,
              request_id: input.requestId,
              interaction_id: input.interactionId,
              expected_resource_version: input.expectedResourceVersion,
              option_id: input.optionId,
              cancelled: input.cancelled,
              human_response_receipt_id: input.humanResponseReceiptId,
            }).then(checkCommand);
          },
          answerClarification: function (input) {
            return invoke("managed-conversation-clarification-response", {
              instance_key: selectedKeyRef.current,
              request_id: input.requestId,
              interaction_id: input.interactionId,
              expected_resource_version: input.expectedResourceVersion,
              answers: input.answers.map(function (answer) {
                return {
                  question_id: answer.questionId,
                  selected_options: answer.selectedOptions,
                  custom_text: answer.customText,
                };
              }),
              human_response_receipt_id: input.humanResponseReceiptId,
            }).then(checkCommand);
          },
        };

        var taskPanels = snapshot.taskId
          ? jsx(
              React.Fragment,
              null,
              jsx(ui.WorkspaceTaskStatus, { taskId: snapshot.taskId }),
              jsx(ui.WorkspaceTaskUsage, {
                taskId: snapshot.taskId,
                sessionId: snapshot.sessionId,
              }),
            )
          : null;

        return jsx(
          "div",
          {
            className: "flex h-[calc(100dvh-3.5rem)] min-h-0 min-w-0 flex-col overflow-hidden",
            "data-testid": "fixture-managed-chat-page",
          },
          jsx(ui.WorkspaceAgentChat, {
            conversation: snapshot,
            controller: controller,
            instances: instances,
            onSelectInstance: setSelectedKey,
            tasksPanel: taskPanels,
            onStatus: publishSnapshot,
          }),
        );
      }

      function FixtureReviewPanel(props) {
        return jsx(
          "section",
          {
            "data-testid": "fixture-review-panel-" + props.presentation,
            "data-review-key": props.reviewKey,
          },
          jsx(
            "h2",
            null,
            "Bitbucket pull request #" + props.reviewKey.replace("pull-request-", ""),
          ),
          jsx("p", null, "Provider-neutral fixture review panel"),
        );
      }

      function FixtureReviewSelector() {
        return jsx("span", { "data-testid": "fixture-review-selector" }, "Bitbucket");
      }

      function openLinkResult(context) {
        host.openTaskLinkDialog({
          title: "Link Bitbucket pull request",
          description: "Use a Bitbucket pull request URL for this task.",
          inputLabel: "Pull request",
          placeholder: PULL_REQUEST_URL,
          emptyError: "Enter a Bitbucket pull request URL.",
          failureMessage: "Failed to link Bitbucket pull request.",
          successMessage: "Bitbucket pull request linked",
          inputTestId: "fixture-link-pull-request-input",
          errorTestId: "fixture-link-pull-request-error",
          submitTestId: "fixture-link-pull-request-submit",
          onSubmit: function (reference) {
            return host.api
              .invokeAction("link-pull-request", {
                workspaceId: context.workspaceId,
                taskId: context.taskId,
                body: { pullRequestUrl: reference },
              })
              .then(function (result) {
                if (!result.linked) {
                  throw new Error(result.error || "Connection unavailable");
                }
              });
          },
        });
        return Promise.resolve();
      }

      function PluginFocusModalContent() {
        return jsx(
          "button",
          { type: "button", "data-testid": "e2e-plugin-focus-modal-content" },
          "Modal content action",
        );
      }

      function openPluginFocusModal(title, presentation) {
        host.openModal({
          title: title,
          content: PluginFocusModalContent,
          presentation: presentation,
        });
      }

      function SidebarSlot() {
        return jsx("div", { id: "hello-sidebar" }, "Hello E2E sidebar");
      }

      function FixtureActionGlyph() {
        return jsx(
          "svg",
          {
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            "aria-hidden": true,
            "data-testid": "e2e-component-action-glyph",
          },
          jsx("path", { d: FIXTURE_ACTION_ICON_PATH }),
        );
      }

      function MainTopBarSlot(props) {
        var slotProps = props.slotProps || {};
        var label = "Hello " + slotProps.currentPage;
        var pressedState = React.useState(false);
        var pressed = pressedState[0];
        var setPressed = pressedState[1];
        var legacyButton = jsx(
          ui.Button,
          {
            id: "hello-main-top-bar",
            variant: "outline",
            size: "icon-sm",
            "aria-label": label,
          },
          jsx(
            "svg",
            {
              className: "h-4 w-4",
              viewBox: "0 0 24 24",
              fill: "none",
              stroke: "currentColor",
              "aria-hidden": "true",
            },
            jsx("path", { d: "M5 12h14M12 5l7 7l-7 7" }),
          ),
          jsx("span", { className: "sr-only" }, label),
        );
        var standardActions = ui.Action
          ? [
              jsx(ui.Action, {
                label: "Fixture workspace topbar action",
                icon: jsx(FixtureActionGlyph, {}),
                pressed: pressed,
                "data-testid": "e2e-main-topbar-action",
                onClick: function () {
                  setPressed(!pressed);
                },
              }),
              jsx(ui.Action, {
                label: "Fixture workspace status",
                icon: jsx(
                  "svg",
                  {
                    viewBox: "0 0 24 24",
                    fill: "none",
                    stroke: "currentColor",
                    "aria-hidden": true,
                  },
                  jsx("path", { d: FIXTURE_ACTION_ICON_PATH }),
                ),
                text: "63%",
                badge: "2",
                "data-testid": "e2e-main-topbar-value-action",
              }),
            ]
          : [];
        var standardActionGroup = renderActionGroup(
          standardActions,
          "Fixture workspace topbar actions",
        );
        var focusModalAction = ui.Action
          ? jsx(ui.Action, {
              label: "Open workspace modal focus fixture",
              icon: jsx(FixtureActionGlyph, {}),
              "data-testid": "e2e-main-topbar-focus-action",
              onClick: function () {
                openPluginFocusModal("Fixture workspace modal");
              },
            })
          : null;
        return jsx(React.Fragment, {
          children: [legacyButton, standardActionGroup, focusModalAction],
        });
      }

      // Keeps source-derived legacy topbar shapes beside standard Actions:
      // a raw metric button and a plugin-controlled disclosure trigger.
      function LegacyCompatibilitySlot() {
        var metricState = React.useState(false);
        var metricActivated = metricState[0];
        var setMetricActivated = metricState[1];
        var disclosureState = React.useState(false);
        var disclosureOpen = disclosureState[0];
        var setDisclosureOpen = disclosureState[1];
        return jsx("div", {
          className: "inline-flex items-center gap-1",
          children: [
            jsx("button", {
              type: "button",
              className:
                "h-7 min-w-12 rounded border border-amber-600 bg-amber-500/10 px-2 text-xs",
              "aria-label": "Legacy CPU usage",
              "data-activated": metricActivated,
              "data-testid": "e2e-legacy-raw-topbar-action",
              onClick: function () {
                setMetricActivated(!metricActivated);
              },
              children: "CPU 17%",
            }),
            jsx("button", {
              type: "button",
              className: "h-7 w-7 rounded border border-violet-500 bg-violet-500/10",
              "aria-label": "Open legacy preview",
              "aria-expanded": disclosureOpen,
              "aria-controls": "e2e-legacy-preview-content",
              "data-testid": "e2e-legacy-preview-trigger",
              onClick: function () {
                setDisclosureOpen(!disclosureOpen);
              },
              children: "K",
            }),
            jsx("div", {
              id: "e2e-legacy-preview-content",
              hidden: !disclosureOpen,
              "data-testid": "e2e-legacy-preview-content",
              children: "Legacy preview details",
            }),
          ],
        });
      }

      function ChatTopBarStatus(props) {
        var slotProps = props.slotProps || {};
        if (slotProps.presentation !== "mobile") return null;
        return jsx(
          "span",
          {
            "data-testid": "e2e-chat-top-bar-status",
            "data-task-id": slotProps.taskId || "",
            "data-workspace-id": slotProps.workspaceId || "",
            "data-active-session-id": slotProps.activeSessionId || "",
            "data-session-ids": (slotProps.sessionIds || []).join(","),
            "data-presentation": slotProps.presentation || "unknown",
            className:
              "min-w-0 max-w-full truncate rounded-md border px-3 py-2 text-xs text-muted-foreground",
          },
          "Fixture archive synchronization is ready",
        );
      }

      function ChatTopBarAction(props) {
        var slotProps = props.slotProps || {};
        var activeState = React.useState(false);
        var active = activeState[0];
        var setActive = activeState[1];
        var standardActions = ui.Action
          ? [
              jsx(ui.Action, {
                label: "Fixture task topbar action",
                tooltip: "Marks this task as reviewed and ready for the next step.",
                icon: jsx(
                  "svg",
                  {
                    viewBox: "0 0 24 24",
                    fill: "none",
                    stroke: "currentColor",
                    "aria-hidden": true,
                  },
                  jsx("circle", { cx: "12", cy: "12", r: "8" }),
                ),
                pressed: active,
                "data-testid": "e2e-chat-top-bar-standard-action",
                onClick: function () {
                  setActive(true);
                },
              }),
              jsx(ui.Action, {
                label: "Fixture task completion status",
                icon: jsx(
                  "svg",
                  {
                    viewBox: "0 0 24 24",
                    fill: "none",
                    stroke: "currentColor",
                    "aria-hidden": true,
                  },
                  jsx("path", { d: FIXTURE_ACTION_ICON_PATH }),
                ),
                text: "Ready",
                "data-testid": "e2e-chat-top-bar-value-action",
              }),
              ...(slotProps.presentation === "mobile"
                ? [
                    jsx(ui.Action, {
                      key: "phone-overflow-one",
                      label: "Fixture long task action one",
                      icon: jsx(
                        "svg",
                        {
                          viewBox: "0 0 24 24",
                          fill: "none",
                          stroke: "currentColor",
                          "aria-hidden": true,
                        },
                        jsx("circle", { cx: "12", cy: "12", r: "8" }),
                      ),
                      text: "A long fixture value that needs a second row",
                      "data-testid": "e2e-chat-top-bar-long-value-one",
                    }),
                    jsx(ui.Action, {
                      key: "phone-overflow-two",
                      label: "Fixture long task action two",
                      icon: jsx(
                        "svg",
                        {
                          viewBox: "0 0 24 24",
                          fill: "none",
                          stroke: "currentColor",
                          "aria-hidden": true,
                        },
                        jsx("path", { d: FIXTURE_ACTION_ICON_PATH }),
                      ),
                      text: "Another long fixture value that needs a second row",
                      "data-testid": "e2e-chat-top-bar-long-value-two",
                    }),
                  ]
                : []),
            ]
          : [];
        var standardActionGroup = renderActionGroup(standardActions, "Fixture task topbar actions");
        var focusModalAction = ui.Action
          ? jsx(ui.Action, {
              label: "Open task modal focus fixture",
              icon: jsx(FixtureActionGlyph, {}),
              "data-testid": "e2e-chat-top-bar-focus-action",
              onClick: function () {
                if (slotProps.presentation === "mobile") {
                  openPluginFocusModal("Fixture task drawer", "drawer");
                } else {
                  openPluginFocusModal("Fixture task modal");
                }
              },
            })
          : null;
        var legacyMobileButton =
          slotProps.presentation === "mobile"
            ? jsx(
                ui.Button,
                {
                  type: "button",
                  variant: "outline",
                  className: "cursor-pointer",
                  "data-testid": "e2e-chat-top-bar-action",
                  "data-presentation": slotProps.presentation || "unknown",
                  "data-activated": active ? "true" : "false",
                  onClick: function () {
                    setActive(true);
                  },
                },
                active ? "Fixture action complete" : "Run fixture task action",
              )
            : null;
        if (!standardActionGroup && !focusModalAction && !legacyMobileButton) return null;
        return jsx(React.Fragment, {
          children: [standardActionGroup, focusModalAction, legacyMobileButton],
        });
      }

      // Debounce delay for the Notes panel's autosave — short, so e2e specs
      // don't need to wait long for a write to reach host.storage.
      var NOTES_SAVE_DEBOUNCE_MS = 150;

      function useNotesValue(taskId, panelId) {
        var state = React.useState("");
        var value = state[0];
        var setValue = state[1];
        var loadedState = React.useState(false);
        var loaded = loadedState[0];
        var setLoaded = loadedState[1];

        React.useEffect(
          function () {
            var cancelled = false;
            // Each notification (subscribe's refresh callback, plus the initial
            // call) starts its own host.storage.get. Two in flight at once can
            // resolve out of order, so `cancelled` alone (unmount-only) isn't
            // enough — an older read landing after a newer one would overwrite
            // it. Only the read matching the current generation may commit.
            var refreshGeneration = 0;
            function refresh() {
              var generation = ++refreshGeneration;
              host.storage.get("task", taskId, "note").then(
                function (entry) {
                  if (cancelled || generation !== refreshGeneration) return;
                  setValue(entry ? entry.value : "");
                  setLoaded(true);
                },
                function () {
                  if (cancelled || generation !== refreshGeneration) return;
                  setLoaded(true);
                },
              );
            }
            refresh();
            // Scope echo suppression to this panel instance (panelId) rather
            // than the host's shared tab-wide default writerId. The kanban
            // "Enhance notes" action below writes this same note using that
            // shared default (it has no ongoing subscription of its own to
            // protect) — if this panel used the same default, the action's
            // write would look like this panel's own echo and get silently
            // dropped instead of refreshing the panel.
            var unsubscribe = host.storage.subscribe(
              { scope: "task", scopeId: taskId, key: "note", writerId: panelId },
              refresh,
            );
            return function () {
              cancelled = true;
              unsubscribe();
            };
          },
          [taskId, panelId],
        );

        return [value, setValue, loaded];
      }

      function NotesPanel(props) {
        var taskId = props.taskId;
        var panelId = props.panelId;
        var notesValue = useNotesValue(taskId, panelId);
        var value = notesValue[0];
        var setValue = notesValue[1];
        var loaded = notesValue[2];
        var debounceRef = React.useRef(null);

        function handleChange(e) {
          var next = e.target.value;
          setValue(next);
          if (debounceRef.current) clearTimeout(debounceRef.current);
          debounceRef.current = setTimeout(function () {
            host.storage
              .set("task", taskId, "note", next, { writerId: panelId })
              .catch(function () {
                // surface the failed autosave instead of dropping it silently
              });
          }, NOTES_SAVE_DEBOUNCE_MS);
        }

        if (!loaded) {
          return jsx("div", { "data-testid": "e2e-notes-panel-loading" }, "Loading notes…");
        }
        return jsx("textarea", {
          "data-testid": "e2e-notes-panel",
          "data-presentation": props.presentation,
          value: value,
          onChange: handleChange,
        });
      }

      // Opt-in panel for workspace-context E2E. The Playwright init script sets
      // window.__e2eTaskPanelWorkspaces to an allowlist of workspace IDs; the
      // panel is registered only for tests that provide that allowlist.
      function workspaceScopeAllows(workspaceId) {
        var allowed = window.__e2eTaskPanelWorkspaces;
        return Array.isArray(allowed) && allowed.indexOf(workspaceId) !== -1;
      }

      function WorkspaceScopePanel(props) {
        return jsx(
          "div",
          {
            "data-testid": "e2e-workspace-scope-panel",
            "data-workspace-id": props.workspaceId,
            "data-presentation": props.presentation,
          },
          props.workspaceId,
        );
      }

      function promptDuration(startedAt, completedAt, translated) {
        var started = Date.parse(startedAt);
        var completed = Date.parse(completedAt);
        if (Number.isNaN(started) || Number.isNaN(completed)) return "";
        var seconds = Math.max(0, Math.floor((completed - started) / 1000));
        var hours = Math.floor(seconds / 3600);
        var minutes = Math.floor((seconds % 3600) / 60);
        var remaining = seconds % 60;
        if (hours > 0) {
          return (
            hours +
            translated.t("durationHours") +
            " " +
            minutes +
            translated.t("durationMinutes") +
            " " +
            remaining +
            translated.t("durationSeconds")
          );
        }
        if (minutes > 0) {
          return (
            minutes +
            translated.t("durationMinutes") +
            " " +
            remaining +
            translated.t("durationSeconds")
          );
        }
        return remaining + translated.t("durationSeconds");
      }

      function PromptHistoryPluginRow(props) {
        var message = props.message;
        var turn = props.turn;
        var translated = props.translated;
        var duration =
          turn && turn.completedAt
            ? promptDuration(turn.startedAt, turn.completedAt, translated)
            : "";
        var favorite = props.conversation.history.useMessageFavorite(props.sessionId, message.id);
        var isExpanded = props.expanded === message.id;
        return jsx(
          "article",
          {
            "data-testid": "fixture-prompt-history-row",
            "data-message-id": message.id,
            "data-favorite": favorite ? "true" : "false",
            className: "border-b p-3",
          },
          jsx(
            "button",
            {
              type: "button",
              className: "min-h-11 w-full text-left",
              onClick: function () {
                props.setExpanded(isExpanded ? null : message.id);
              },
            },
            translated.t("prompt", { values: { index: message.promptIndex || 0 } }),
            message.senderTaskId ? " · " + translated.t("sentByAgent") : "",
            duration
              ? jsx("span", { "data-testid": "fixture-prompt-history-duration" }, " · " + duration)
              : "",
          ),
          isExpanded
            ? jsx(
                "div",
                { "data-testid": "fixture-prompt-history-detail" },
                jsx(ui.PromptMentionText, { text: message.content, interactive: true }),
                jsx(
                  "button",
                  {
                    type: "button",
                    className: "min-h-11",
                    onClick: function () {
                      props.conversation.openMessage(message.id);
                    },
                  },
                  translated.t("openPrompt"),
                ),
              )
            : null,
        );
      }

      function PromptHistoryPluginPanel(props) {
        var translated = host.i18n.useTranslation();
        var messages = props.conversation.history.useSessionMessages({
          sessionId: props.sessionId,
          taskId: props.taskId,
          authorTypes: ["user"],
          sort: "desc",
          pageSize: 2,
        });
        var turns = props.conversation.history.useSessionTurns(props.sessionId, props.taskId);
        var expandedState = React.useState(null);
        var expanded = expandedState[0];
        var setExpanded = expandedState[1];

        if (messages.loading || turns.loading) {
          return jsx(
            "div",
            { "data-testid": "fixture-prompt-history-loading" },
            translated.t("loading"),
          );
        }
        if (messages.error || turns.error) {
          return jsx(
            "button",
            {
              type: "button",
              "data-testid": "fixture-prompt-history-error",
              onClick: function () {
                messages.retry();
                turns.retry();
              },
            },
            translated.t("retry"),
          );
        }
        if (messages.messages.length === 0) {
          return jsx(
            "div",
            { "data-testid": "fixture-prompt-history-empty" },
            translated.t("empty"),
          );
        }
        var rows = messages.messages.map(function (message) {
          var turn = turns.turns.find(function (candidate) {
            return candidate.id === message.turnId;
          });
          return jsx(PromptHistoryPluginRow, {
            key: message.id,
            message: message,
            turn: turn,
            translated: translated,
            conversation: props.conversation,
            sessionId: props.sessionId,
            expanded: expanded,
            setExpanded: setExpanded,
          });
        });
        if (messages.hasMore) {
          rows.push(
            jsx(
              "button",
              {
                key: "load-more",
                type: "button",
                className: "min-h-11 w-full",
                "data-testid": "fixture-prompt-history-load-more",
                disabled: messages.loadingMore,
                onClick: function () {
                  messages.loadMore();
                },
              },
              translated.t("loadOlder"),
            ),
          );
        }
        return jsx(
          "div",
          {
            "data-testid": "fixture-prompt-history-panel",
            "data-removed": messages.removed ? "true" : "false",
            "data-presentation": props.presentation,
            className: "h-full min-w-0 overflow-y-auto overflow-x-hidden",
          },
          rows,
        );
      }

      function CardIndicator(props) {
        var slotProps = props.slotProps || {};
        return jsx(
          "span",
          { "data-testid": "e2e-card-indicator", "data-task-id": slotProps.taskId },
          "N",
        );
      }

      function CardTags(props) {
        var slotProps = props.slotProps || {};
        return jsx(
          "span",
          { "data-testid": "e2e-card-tags", "data-task-id": slotProps.taskId },
          "tags",
        );
      }

      function RowMetadata(props) {
        var slotProps = props.slotProps || {};
        return jsx(
          "span",
          {
            "data-testid": "e2e-row-metadata",
            "data-task-id": slotProps.taskId,
            "data-surface": slotProps.surface,
          },
          "fixture metadata",
        );
      }

      function WorkspaceActionsSlot(props) {
        var slotProps = props.slotProps || {};
        var pressedState = React.useState(false);
        var pressed = pressedState[0];
        var setPressed = pressedState[1];
        var legacyButton = jsx(
          "button",
          {
            type: "button",
            "data-testid": "e2e-sidebar-workspace-actions",
            "data-workspace-id": slotProps.workspaceId,
            "data-workspace-label": slotProps.workspaceLabel || "",
            "data-presentation": slotProps.presentation || "unknown",
            "aria-label": "Fixture workspace action",
            className:
              slotProps.presentation === "mobile"
                ? "flex h-11 w-11 cursor-pointer items-center justify-center rounded-md border"
                : "flex h-6 w-6 cursor-pointer items-center justify-center rounded-md border",
            onClick: function (event) {
              event.currentTarget.setAttribute("data-clicked", "true");
            },
          },
          "W",
        );
        var standardActions = ui.Action
          ? [
              jsx(ui.Action, {
                label: "Fixture sidebar workspace action",
                icon: jsx(
                  "svg",
                  {
                    viewBox: "0 0 24 24",
                    fill: "none",
                    stroke: "currentColor",
                    "aria-hidden": true,
                  },
                  jsx("circle", { cx: "12", cy: "12", r: "8" }),
                ),
                pressed: pressed,
                "data-testid": "e2e-sidebar-standard-action",
                onClick: function () {
                  setPressed(!pressed);
                },
              }),
              jsx(ui.Action, {
                label: "Fixture sidebar workspace status",
                icon: jsx(
                  "svg",
                  {
                    viewBox: "0 0 24 24",
                    fill: "none",
                    stroke: "currentColor",
                    "aria-hidden": true,
                  },
                  jsx("path", { d: FIXTURE_ACTION_ICON_PATH }),
                ),
                text: "2 tasks",
                "data-testid": "e2e-sidebar-standard-value-action",
              }),
            ]
          : [];
        var standardActionGroup = renderActionGroup(
          standardActions,
          "Fixture sidebar workspace actions",
        );
        return jsx(React.Fragment, { children: [legacyButton, standardActionGroup] });
      }

      function StatusSlot(props) {
        var slotProps = props.slotProps || {};
        var id = slotProps.placement === "left" ? "hello-status-left" : "hello-status-right";
        var pressedState = React.useState(false);
        var pressed = pressedState[0];
        var setPressed = pressedState[1];
        var legacyStatus = jsx(
          "span",
          {
            id: id,
            className: slotProps.presentation === "mobile-drawer" ? "sr-only" : undefined,
          },
          "Hello status " +
            String(slotProps.presentation || "unknown") +
            " " +
            String(slotProps.activeTaskId || "no-task"),
        );
        var actions = ui.Action
          ? [
              jsx(ui.Action, {
                label: "Fixture service status",
                icon: jsx(
                  "svg",
                  {
                    viewBox: "0 0 24 24",
                    fill: "none",
                    stroke: "currentColor",
                    "aria-hidden": true,
                  },
                  jsx("circle", { cx: "12", cy: "12", r: "8" }),
                ),
                text: "Online",
                badge: "2",
                pressed: pressed,
                "data-testid":
                  slotProps.presentation === "bar"
                    ? "e2e-status-bar-action"
                    : "e2e-status-drawer-action",
                onClick: function () {
                  setPressed(!pressed);
                },
              }),
              jsx(ui.Action, {
                label: "Fixture status queue",
                icon: jsx(
                  "svg",
                  {
                    viewBox: "0 0 24 24",
                    fill: "none",
                    stroke: "currentColor",
                    "aria-hidden": true,
                  },
                  jsx("path", { d: FIXTURE_ACTION_ICON_PATH }),
                ),
                text: "2 queued",
                "data-testid":
                  slotProps.presentation === "bar"
                    ? "e2e-status-bar-value-action"
                    : "e2e-status-drawer-value-action",
              }),
            ]
          : [];
        if (slotProps.presentation === "mobile-drawer" && ui.Action) {
          actions.push(
            jsx(ui.Action, {
              label: "Refresh status",
              icon: jsx(
                "svg",
                { viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", "aria-hidden": true },
                jsx("path", { d: FIXTURE_ACTION_ICON_PATH }),
              ),
              busy: true,
              "data-testid": "e2e-status-busy-action",
              onClick: function () {
                setPressed(true);
              },
            }),
            jsx(ui.Action, {
              label: "Unavailable status action",
              icon: jsx(
                "svg",
                { viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", "aria-hidden": true },
                jsx("path", { d: FIXTURE_ACTION_ICON_PATH }),
              ),
              disabled: true,
              "data-testid": "e2e-status-disabled-action",
            }),
          );
        }
        var standardActionGroup = renderActionGroup(actions, "Fixture status actions");
        var focusModalAction =
          slotProps.placement === "right" && ui.Action
            ? jsx(ui.Action, {
                label: "Open status modal focus fixture",
                icon: jsx(FixtureActionGlyph, {}),
                "data-testid": "e2e-status-right-focus-action",
                onClick: function () {
                  openPluginFocusModal("Fixture status modal");
                },
              })
            : null;
        return jsx(React.Fragment, {
          children: [legacyStatus, standardActionGroup, focusModalAction],
        });
      }

      // Drives PluginComposerCapability through native composers. Capturing
      // the capability and using it after later renders mirrors a real voice
      // integration whose recording completes asynchronously.
      var COMPOSER_BUTTON_STYLE = {
        fontSize: "9px",
        lineHeight: "1",
        padding: "2px 3px",
        minWidth: "16px",
      };

      function ComposerAction(props) {
        var slotProps = props.slotProps || {};
        var composer = slotProps.composer;
        var statusState = React.useState("");
        var status = statusState[0];
        var setStatus = statusState[1];
        var capturedRef = React.useRef(null);
        var pressedState = React.useState(false);
        var pressed = pressedState[0];
        var setPressed = pressedState[1];

        function record(result) {
          setStatus(result && result.status ? result.status : String(result));
        }

        var standardAction = ui.Action
          ? jsx(ui.Action, {
              label: "Fixture composer action",
              icon: jsx(
                "svg",
                {
                  viewBox: "0 0 24 24",
                  fill: "none",
                  stroke: "currentColor",
                  "aria-hidden": true,
                },
                jsx("circle", { cx: "12", cy: "12", r: "8" }),
              ),
              pressed: pressed,
              busy: true,
              "data-testid": "e2e-standard-composer-action",
              onClick: function () {
                setPressed(!pressed);
                record("standard-action-activated");
              },
            })
          : jsx(
              "button",
              {
                type: "button",
                "aria-label": "Fixture composer action",
                "data-testid": "e2e-standard-composer-action",
                onClick: function () {
                  setPressed(!pressed);
                  record("legacy-action-activated");
                },
              },
              "fixture action",
            );
        var secondStandardAction = ui.Action
          ? jsx(ui.Action, {
              label: "Fixture busy stop action",
              icon: jsx(
                "svg",
                {
                  viewBox: "0 0 24 24",
                  fill: "none",
                  stroke: "currentColor",
                  "aria-hidden": true,
                },
                jsx("path", { d: "M6 6h12v12H6z" }),
              ),
              busy: true,
              "data-testid": "e2e-busy-stop-action",
              onClick: function () {
                record("busy-stop-activated");
              },
            })
          : null;
        var standardActionGroup = ui.ActionGroup
          ? jsx(
              ui.ActionGroup,
              { label: "Fixture composer actions" },
              standardAction,
              secondStandardAction,
            )
          : jsx("span", null, standardAction, secondStandardAction);

        return jsx(
          "span",
          {
            "data-testid": "e2e-composer-action",
            "data-surface": String(slotProps.surface),
            "data-presentation": String(slotProps.presentation),
            "data-task-id": String(slotProps.taskId || ""),
            "data-session-id": String(slotProps.activeSessionId || ""),
            "data-disabled": String(Boolean(slotProps.disabled)),
            "data-submittable": String(Boolean(slotProps.submittable)),
            "data-status": status,
          },
          standardActionGroup,
          jsx(
            "button",
            {
              type: "button",
              "data-testid": "e2e-composer-insert",
              style: COMPOSER_BUTTON_STYLE,
              onClick: function () {
                record(composer.insertText("DICTATED"));
              },
            },
            "insert",
          ),
          jsx(
            "button",
            {
              type: "button",
              "data-testid": "e2e-composer-capture",
              style: COMPOSER_BUTTON_STYLE,
              onClick: function () {
                capturedRef.current = composer;
                setStatus("captured");
              },
            },
            "capture",
          ),
          jsx(
            "button",
            {
              type: "button",
              "data-testid": "e2e-composer-insert-captured",
              style: COMPOSER_BUTTON_STYLE,
              onClick: function () {
                record(
                  capturedRef.current
                    ? capturedRef.current.insertText("DICTATED")
                    : { status: "not-captured" },
                );
              },
            },
            "insert captured",
          ),
          jsx(
            "button",
            {
              type: "button",
              "data-testid": "e2e-composer-submit",
              style: COMPOSER_BUTTON_STYLE,
              onClick: function () {
                var target = capturedRef.current || composer;
                target.submit().then(record);
              },
            },
            "submit",
          ),
          jsx(
            "button",
            {
              type: "button",
              "data-testid": "e2e-composer-focus",
              style: COMPOSER_BUTTON_STYLE,
              onClick: function () {
                record(composer.focus());
              },
            },
            "focus",
          ),
        );
      }

      function FixtureBitbucketIcon(props) {
        return jsx(
          "svg",
          {
            className: props.className,
            viewBox: "0 0 24 24",
            fill: "none",
            stroke: "currentColor",
            "aria-hidden": props["aria-hidden"] || true,
            "data-testid": "fixture-bitbucket-icon",
          },
          jsx("path", { d: "M4 5h16l-2.5 14h-11z" }),
          jsx("path", { d: "M9 9h6l-1 6h-4z" }),
        );
      }

      registry.registerNavItem({
        id: "e2e-hello",
        label: "Hello E2E",
        path: FIXTURE_HELLO_PATH,
        section: "main",
      });
      registry.registerNavItem({
        id: "e2e-insights-tools",
        label: "E2E Insights Tools",
        path: FIXTURE_HELLO_PATH,
        section: FIXTURE_SIDEBAR_SECTION,
      });
      // Three more sidebar-footer items so this one plugin install alone
      // provides four ordered entries for the desktop utilities menu.
      // The browser test verifies that every destination remains reachable.
      // These entries are labeled
      // "E2E Overflow Item N" rather than a numbered suffix of the first
      // item's own label ("E2E Insights Tools") so Playwright's default
      // substring name matching can't accidentally match more than one of
      // these from an existing test written against the first item's label.
      registry.registerNavItem({
        id: "e2e-insights-tools-2",
        label: "E2E Overflow Item 2",
        path: FIXTURE_HELLO_PATH,
        section: FIXTURE_SIDEBAR_SECTION,
      });
      registry.registerNavItem({
        id: "e2e-insights-tools-3",
        label: "E2E Overflow Item 3",
        path: FIXTURE_HELLO_PATH,
        section: FIXTURE_SIDEBAR_SECTION,
      });
      registry.registerNavItem({
        id: "e2e-insights-tools-4",
        label: "E2E Overflow Item 4",
        path: FIXTURE_HELLO_PATH,
        section: FIXTURE_SIDEBAR_SECTION,
      });
      registry.registerIntegrationSettings({
        id: FIXTURE_INTEGRATION_ID,
        label: "E2E Integration",
        description: "Fixture integration used by navigation availability tests.",
        Component: IntegrationSettingsPage,
      });
      registry.registerNavItem({
        id: "e2e-integration",
        label: "E2E Integration",
        path: FIXTURE_HELLO_PATH,
        section: "integrations",
        integrationId: FIXTURE_INTEGRATION_ID,
      });
      registry.registerRoute(FIXTURE_HELLO_PATH, PluginPage);
      registry.registerRoute(FIXTURE_MANAGED_CHAT_PATH, ManagedChatPage);
      registry.registerComponent("task-sidebar", SidebarSlot);
      registry.registerComponent("main-top-bar", MainTopBarSlot);
      registry.registerComponent("main-top-bar", LegacyCompatibilitySlot);
      registry.registerComponent("chat-top-bar", ChatTopBarStatus);
      registry.registerComponent("chat-top-bar", ChatTopBarAction);
      registry.registerComponent("app-status-bar-left", StatusSlot);
      registry.registerComponent("app-status-bar-right", StatusSlot);
      registry.registerWsHandler("task.created", function () {
        incrementCount();
      });

      registry.registerRepositoryProvider({
        id: PROVIDER_ID,
        label: "Bitbucket",
        icon: FixtureBitbucketIcon,
        getAvailability: function (context) {
          return host.api
            .invokeAction(
              "connection-status",
              { workspaceId: context.workspaceId },
              { signal: context.signal },
            )
            .then(function (result) {
              return {
                configured: true,
                enabled: true,
                tested: result.connected === true,
              };
            });
        },
        listRepositories: function () {
          return Promise.resolve([fixtureRepository()]);
        },
        matchesURL: function (url) {
          if (typeof url !== "string") return false;
          try {
            return new URL(url).hostname === "bitbucket.example.test";
          } catch (_error) {
            return false;
          }
        },
        listBranches: function (_context) {
          return Promise.resolve([{ name: "main" }, { name: "feature/provider-contract" }]);
        },
        inspectURL: function (_context) {
          return Promise.resolve({
            providerId: PROVIDER_ID,
            providerHost: "bitbucket.example.test",
            ownerOrProject: "TEAM",
            repositoryId: FIXTURE_REPOSITORY_ID,
            repositoryName: "fixture",
            cloneUrl: REPOSITORY_URL,
            defaultBranch: "main",
            baseBranch: "main",
            headBranch: "feature/provider-contract",
            pullRequest: { number: 42, title: "Provider-neutral contract" },
          });
        },
      });

      registry.registerTaskAction({
        id: "link-bitbucket-pull-request",
        label: "Bitbucket Pull Request",
        icon: FixtureBitbucketIcon,
        placement: "link",
        group: "Link",
        run: openLinkResult,
      });

      registry.registerReviewProvider({
        id: PROVIDER_ID,
        label: "Bitbucket",
        icon: FixtureBitbucketIcon,
        changeRequestNoun: "Pull Request",
        order: 50,
        getSnapshot: function (taskId) {
          return [
            {
              providerId: PROVIDER_ID,
              reviewKey: "pull-request-42",
              title: "Bitbucket Pull Request #42",
              url: PULL_REQUEST_URL,
              connectionScope: "https://bitbucket.example.test",
              repositoryId: FIXTURE_REPOSITORY_ID,
              changeRequestNumber: 42,
              state: "OPEN",
              statusBadge: { label: "Open" },
              taskId: taskId,
            },
            {
              providerId: PROVIDER_ID,
              reviewKey: "pull-request-43",
              title: "Bitbucket Pull Request #43",
              url: "https://bitbucket.example.test/projects/TEAM/repos/fixture/pull-requests/43",
              connectionScope: "https://bitbucket.example.test",
              repositoryId: FIXTURE_REPOSITORY_ID,
              changeRequestNumber: 43,
              state: "OPEN",
              statusBadge: { label: "Open" },
              taskId: taskId,
            },
          ];
        },
        subscribe: function () {
          return function () {};
        },
        refresh: function (_taskId, signal) {
          return abortableRefresh(signal);
        },
        ReviewPanel: FixtureReviewPanel,
        Selector: FixtureReviewSelector,
      });

      registry.registerTranslations({
        en: {
          formatterPreview: "Preview fixture formatter",
          formatterActivate: "Activate fixture formatter",
          formatterActive: "Fixture formatter active",
          formatterPrepared: "Configuration prepared. Activate it explicitly.",
          promptHistoryTitle: "Prompt history fixture",
          loading: "Loading prompt history",
          retry: "Retry",
          empty: "No prompts yet",
          prompt: "Prompt {{index}}",
          sentByAgent: "Sent by agent",
          openPrompt: "Open prompt",
          loadOlder: "Load older prompts",
          durationSeconds: "s",
          durationMinutes: "m",
          durationHours: "h",
          providerDisplayName: "Fixture Remote Sandbox",
          providerDescription: "A bounded remote environment used to verify provider profiles.",
          profileRegion: "Region",
          profileRegionDescription: "Select the environment region.",
          profileCredential: "Credential",
          profileCredentialDescription:
            "The credential is stored as a secret and never returned by profile reads.",
          profileWorkspaceLabel: "Environment label with additional context for long names",
          profileWorkspaceLabelDescription:
            "A long optional label that verifies narrow form layouts.",
        },
        ko: {
          formatterPreview: "예제 포매터 미리보기",
          formatterActivate: "예제 포매터 활성화",
          formatterActive: "예제 포매터 활성화됨",
          formatterPrepared: "설정이 준비됐습니다. 명시적으로 활성화하세요.",
        },
        ja: {
          formatterPreview: "サンプルフォーマッターをプレビュー",
          formatterActivate: "サンプルフォーマッターを有効化",
          formatterActive: "サンプルフォーマッターは有効です",
          formatterPrepared: "設定を準備しました。明示的に有効化してください。",
        },
        "pt-pt": {
          formatterPreview: "Pré-visualizar o formatador de exemplo",
          formatterActivate: "Ativar o formatador de exemplo",
          formatterActive: "Formatador de exemplo ativo",
          formatterPrepared: "Configuração preparada. Ative-a explicitamente.",
        },
        "zh-cn": {
          formatterPreview: "预览示例格式器",
          formatterActivate: "启用示例格式器",
          formatterActive: "示例格式器已启用",
          formatterPrepared: "配置已准备。请明确启用。",
        },
        // Generated from zh-cn with the shared OpenCC/glossary converter.
        "zh-tw": {
          formatterPreview: "預覽示例格式器",
          formatterActivate: "啟用示例格式器",
          formatterActive: "示例格式器已啟用",
          formatterPrepared: "設定已準備。請明確啟用。",
        },
        "zh-hk": {
          formatterPreview: "預覽示例格式器",
          formatterActivate: "啓用示例格式器",
          formatterActive: "示例格式器已啓用",
          formatterPrepared: "設定已準備。請明確啓用。",
        },
        pseudo: {
          formatterPreview: "Ƥřḗṽīḗẇ ƒīẋŧŭřḗ ƒǿřḿȧŧŧḗř",
          formatterActivate: "Ȧƈŧīṽȧŧḗ ƒīẋŧŭřḗ ƒǿřḿȧŧŧḗř",
          formatterActive: "Ƒīẋŧŭřḗ ƒǿřḿȧŧŧḗř ȧƈŧīṽḗ",
          formatterPrepared: "Ƈǿƞƒīɠŭřȧŧīǿƞ ƥřḗƥȧřḗḓ. Ȧƈŧīṽȧŧḗ īŧ ḗẋƥŀīƈīŧŀẏ.",
          promptHistoryTitle: "Ƥřǿɱƥŧ ħīşŧǿřẏ ƒīẋŧŭřḗ",
          loading: "Ŀǿȧḓīƞɠ ƥřǿɱƥŧ ħīşŧǿřẏ",
          retry: "Řḗŧřẏ",
          empty: "Ƞǿ ƥřǿɱƥŧş ẏḗŧ",
          prompt: "Ƥřǿɱƥŧ {{index}}",
          sentByAgent: "Şḗƞŧ ƀẏ ȧɠḗƞŧ",
          openPrompt: "Ǿƥḗƞ ƥřǿɱƥŧ",
          loadOlder: "Ŀǿȧḓ ǿŀḓḗř ƥřǿɱƥŧş",
          durationSeconds: "ş",
          durationMinutes: "ɱ",
          durationHours: "ħ",
          providerDisplayName: "Ƒĩẋŧũŕē Ŕēḿōŧē Śàńďƀōẋ",
          providerDescription: "À ƀōũńďēď ŕēḿōŧē ēńvĩŕōńḿēńŧ ũśēď ŧō vēŕĩƒẏ ƥŕōvĩďēŕ ƥŕōƒĩĺēś.",
          profileRegion: "Ŕēģĩōń",
          profileRegionDescription: "Śēĺēćŧ ŧħē ēńvĩŕōńḿēńŧ ŕēģĩōń.",
          profileCredential: "Ćŕēďēńŧĩàĺ",
          profileCredentialDescription:
            "Ŧħē ćŕēďēńŧĩàĺ ĩś śŧōŕēď àś à śēćŕēŧ àńď ńēvēŕ ŕēŧũŕńēď ƀẏ ƥŕōƒĩĺē ŕēàďś.",
          profileWorkspaceLabel: "Ēńvĩŕōńḿēńŧ ĺàƀēĺ wĩŧħ àďďĩŧĩōńàĺ ćōńŧēẋŧ ƒōŕ ĺōńģ ńàḿēś",
          profileWorkspaceLabelDescription:
            "À ĺōńģ ōƥŧĩōńàĺ ĺàƀēĺ ŧħàŧ vēŕĩƒĩēś ńàŕŕōw ƒōŕḿ ĺàẏōũŧś.",
        },
      });
      registry.registerChangesView?.({
        version: 1,
        id: "by-layer",
        label: "By layer",
        render({ files }) {
          const buckets = { Frontend: [], Tests: [], Other: [] };
          for (const { id, path } of files) {
            if (path.startsWith("tests/")) buckets.Tests.push(id);
            else if (path.startsWith("apps/web/")) buckets.Frontend.push(id);
            else buckets.Other.push(id);
          }
          return {
            kind: "groups",
            groups: Object.entries(buckets)
              .filter(([, ids]) => ids.length)
              .map(([label, fileIds]) => ({ id: label, label, fileIds })),
          };
        },
      });
      registry.registerChangesView?.({
        version: 1,
        id: "invalid",
        label: "Incomplete view",
        render: () => ({ kind: "groups", groups: [] }),
      });

      registry.registerTaskPanel({
        id: "prompt-history-plugin",
        title: "Prompt history fixture",
        titleKey: "promptHistoryTitle",
        icon: "history",
        Component: PromptHistoryPluginPanel,
        mobileEnabled: true,
        visible: function (context) {
          return context.sessionKind === "managed";
        },
      });

      registry.registerTaskPanel({
        id: "notes",
        title: "Notes",
        icon: "book",
        Component: NotesPanel,
        mobileEnabled: true,
      });

      if (Array.isArray(window.__e2eTaskPanelWorkspaces)) {
        registry.registerTaskPanel({
          id: "workspace-scope",
          title: "Workspace Notes",
          icon: "book",
          Component: WorkspaceScopePanel,
          mobileEnabled: true,
          visible: function (context) {
            return workspaceScopeAllows(context.workspaceId);
          },
        });
      }
      var facetByWorkspace = new Map();
      function ensureFacetWorkspace(workspaceId) {
        var cached = facetByWorkspace.get(workspaceId);
        if (cached) return cached;
        cached = { values: {}, generation: 0 };
        facetByWorkspace.set(workspaceId, cached);
        function refresh() {
          var generation = ++cached.generation;
          host.storage.get("workspace", workspaceId, "facet-values").then(
            function (entry) {
              if (generation !== cached.generation) return;
              cached.values = entry ? entry.value : {};
              notifyFacetListeners();
            },
            function () {
              // Preserve the last available document if a refresh fails.
            },
          );
        }
        host.storage.subscribe(
          { scope: "workspace", scopeId: workspaceId, key: "facet-values" },
          refresh,
        );
        refresh();
        return cached;
      }

      registry.registerTaskListFacet({
        id: "fixture-tags",
        label: "Fixture tag",
        getValues: function (context) {
          if (window.__e2eFacetValues?.__throwFor === context.taskId) {
            throw new Error("fixture facet boom");
          }
          if (!context.workspaceId) return [];
          return ensureFacetWorkspace(context.workspaceId).values[context.taskId] || [];
        },
        subscribe: function (listener) {
          facetListeners.add(listener);
          window.__e2eFacetNotify = notifyFacetListeners;
          return function () {
            facetListeners.delete(listener);
          };
        },
      });
      function FixturePersonalSettings() {
        const React = host.React;
        const h = host.jsx;
        const [enabled, setEnabled] = React.useState(false);
        const interacted = React.useRef(false);
        React.useEffect(function () {
          let cancelled = false;
          host.storage
            .get("instance", "global", "fixture-personal")
            .then(function (entry) {
              if (!cancelled && !interacted.current) {
                setEnabled(Boolean(entry && entry.value && entry.value.enabled));
              }
            })
            .catch(function () {});
          return function () {
            cancelled = true;
          };
        }, []);
        const toggle = function (next) {
          interacted.current = true;
          setEnabled(next);
          host.storage
            .set("instance", "global", "fixture-personal", { enabled: next })
            .catch(function () {});
        };
        return h(
          "div",
          { "data-testid": "fixture-personal-settings", className: "space-y-3" },
          h("p", { className: "text-sm text-muted-foreground" }, "Personal fixture preferences"),
          h(host.ui.SettingsRow, {
            label: "Personal fixture switch",
            description: "Stored for the signed-in user only.",
            controlId: "fixture-personal-enabled",
            touchTarget: "switch",
            control: h(host.ui.Switch, {
              id: "fixture-personal-enabled",
              "data-testid": "fixture-personal-enabled",
              checked: enabled,
              onCheckedChange: toggle,
            }),
          }),
        );
      }

      function FixtureAdminSettings() {
        const h = host.jsx;
        return h(
          "div",
          { "data-testid": "fixture-admin-settings", className: "space-y-2" },
          h("h3", { className: "text-base font-semibold" }, "Administrator fixture settings"),
          h("p", { className: "text-sm text-muted-foreground" }, "Visible only to administrators."),
        );
      }

      registry.registerComponent("plugin-personal-settings", FixturePersonalSettings);
      registry.registerComponent("plugin-settings", FixtureAdminSettings);
      registry.registerComponent("chat-input-actions", ComposerAction);
      registry.registerComponent("task-create-input-actions", ComposerAction);
      registry.registerComponent("new-session-input-actions", ComposerAction);
      registry.registerComponent("task-card-indicators", CardIndicator);
      registry.registerComponent("task-card-tags", CardTags);
      registry.registerComponent("task-row-metadata", RowMetadata);
      registry.registerComponent("sidebar-workspace-actions", WorkspaceActionsSlot);
      registry.registerTaskMenuAction({
        id: "enhance-notes",
        label: "Enhance notes",
        group: "edit",
        run: function (context) {
          return host.storage
            .set("task", context.taskId, "note", "Enhanced via plugin action")
            .then(function () {
              // Keep the received responsive context observable to the E2E
              // fixture without changing the plugin-facing action contract.
              return host.storage.set(
                "task",
                context.taskId,
                "menu-presentation",
                context.presentation,
              );
            });
        },
      });
      registry.registerTaskMenuAction({
        id: "inspect-task-metadata",
        label: "Inspect task metadata",
        group: "primary",
        run: function (context) {
          return host.storage.set(
            "task",
            context.taskId,
            "primary-menu-presentation",
            context.presentation,
          );
        },
      });
      registry.registerTaskMenuAction({
        id: "task-shortcuts",
        label: "Task shortcuts",
        group: "primary",
        items: function () {
          return [
            {
              id: "record-presentation",
              label: "Record menu presentation",
              run: function (childContext) {
                return host.storage.set(
                  "task",
                  childContext.taskId,
                  "primary-submenu-presentation",
                  childContext.presentation,
                );
              },
            },
          ];
        },
        run: function (context) {
          return host.storage.set(
            "task",
            context.taskId,
            "primary-submenu-presentation",
            context.presentation,
          );
        },
      });

      registry.registerKeybinding("open-demo", function () {
        function DemoModalContent() {
          var completedState = React.useState(false);
          var completed = completedState[0];
          var setCompleted = completedState[1];
          var longRows = [];
          for (var index = 0; index < 32; index += 1) {
            longRows.push(
              jsx(
                "p",
                { key: "long-modal-row-" + index },
                "Long plugin modal content row " +
                  String(index + 1) +
                  " keeps the opaque plugin surface growing beyond the viewport.",
              ),
            );
          }

          // The Tooltip is the point of this modal in e2e: PluginModalHost
          // mounts outside AppShell, so without its own TooltipProvider a
          // Tooltip here throws on render and the error boundary swallows the
          // whole modal. jsdom cannot open a Radix tooltip from synthetic
          // hover, so real pointer hover is only assertable here.
          return jsx(
            "div",
            {
              id: "hello-demo-modal",
              "data-testid": "hello-demo-modal",
              style: { display: "grid", gap: "8px" },
            },
            "Hello from the plugin modal",
            jsx(
              ui.Tooltip,
              null,
              jsx(ui.TooltipTrigger, { "data-testid": "hello-modal-tooltip-trigger" }, "hover me"),
              jsx(ui.TooltipContent, null, "Tooltip inside a plugin modal"),
            ),
            jsx("div", { "data-testid": "hello-long-modal-content" }, longRows),
            jsx(
              "button",
              {
                type: "button",
                "data-testid": "hello-long-modal-final-action",
                style: { minHeight: "44px", padding: "8px 12px" },
                onClick: function () {
                  setCompleted(true);
                },
              },
              completed ? "Plugin modal action complete" : "Complete plugin modal action",
            ),
          );
        }
        host.openModal({
          title: "Demo Modal",
          content: DemoModalContent,
          size: "md",
        });
      });
    },
  });
})();
