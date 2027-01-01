export const SETUP_WIZARD_STEPS = {
  WORKSPACE: 0,
  AGENT: 1,
  TASK: 2,
  REVIEW: 3,
} as const;

export const SETUP_WIZARD_STEP_COUNT = Object.keys(SETUP_WIZARD_STEPS).length;
