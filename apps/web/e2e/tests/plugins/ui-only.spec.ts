import { test } from "../../fixtures/test-base";
import { useWorkbenchMode } from "../../helpers/workbench-mode";
import { uiOnlyFlow } from "./ui-only-flow";
useWorkbenchMode(test);
uiOnlyFlow(1440, 900);
uiOnlyFlow(768, 1024);
uiOnlyFlow(1024, 768);
