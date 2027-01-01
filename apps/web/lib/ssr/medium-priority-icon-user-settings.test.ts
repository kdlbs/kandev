import { describe, expect, it } from "vitest";
import { createDefaultUserSettings, mapUserSettingsData } from "./user-settings";

describe("medium priority icon preference", () => {
  it("defaults off when the server does not send it", () => {
    expect(createDefaultUserSettings().showMediumPriorityIcon).toBe(false);
    expect(mapUserSettingsData({}).showMediumPriorityIcon).toBe(false);
  });

  it.each([true, false])("maps an explicit %s and keeps it across partial updates", (value) => {
    const settings = mapUserSettingsData({ show_medium_priority_icon: value });
    expect(settings.showMediumPriorityIcon).toBe(value);
    expect(mapUserSettingsData({}, settings).showMediumPriorityIcon).toBe(value);
  });
});
