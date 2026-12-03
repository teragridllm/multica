// @vitest-environment node
import { describe, expect, it } from "vitest";
import { inboxTypeGroup } from "./filters";

describe("inboxTypeGroup", () => {
  it("groups the quick-create placeholder with agent runs", () => {
    expect(inboxTypeGroup("quick_create_pending")).toBe("run");
  });
});
