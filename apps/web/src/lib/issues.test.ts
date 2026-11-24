import { describe, expect, it } from "vitest";
import { shouldShowRuntimeSetupGuide } from "./issues";

const base = {
  issueStatus: "active",
  interventionActive: false,
  showRuntimePicker: false,
  agentWaiting: false,
  runtimes: [],
};

describe("shouldShowRuntimeSetupGuide", () => {
  it("非智能体等待时不显示运行时安装引导", () => {
    expect(shouldShowRuntimeSetupGuide(base)).toBe(false);
  });

  it("智能体等待且没有运行时时显示安装引导", () => {
    expect(shouldShowRuntimeSetupGuide({ ...base, agentWaiting: true })).toBe(
      true,
    );
  });

  it("智能体等待且运行时全部离线时显示安装引导", () => {
    expect(
      shouldShowRuntimeSetupGuide({
        ...base,
        agentWaiting: true,
        runtimes: [{ online: false }],
      }),
    ).toBe(true);
  });

  it("可以选择在线运行时时不再显示安装引导", () => {
    expect(
      shouldShowRuntimeSetupGuide({
        ...base,
        agentWaiting: true,
        showRuntimePicker: true,
        runtimes: [{ online: true }],
      }),
    ).toBe(false);
  });

  it("失败介入和非进行中任务不显示安装引导", () => {
    expect(
      shouldShowRuntimeSetupGuide({
        ...base,
        agentWaiting: true,
        interventionActive: true,
      }),
    ).toBe(false);
    expect(
      shouldShowRuntimeSetupGuide({
        ...base,
        agentWaiting: true,
        issueStatus: "done",
      }),
    ).toBe(false);
  });
});
