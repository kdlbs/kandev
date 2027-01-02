import { test } from "../../fixtures/test-base";
import { useWorkbenchMode } from "../../helpers/workbench-mode";
import { uiOnlyFlow } from "./ui-only-flow";
useWorkbenchMode(test);
uiOnlyFlow(360, 800);
uiOnlyFlow(390, 844);
