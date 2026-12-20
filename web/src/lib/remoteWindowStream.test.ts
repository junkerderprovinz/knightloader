// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { connectWS } from "./api";

describe("the live stream inside another instance’s window", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.stubGlobal("WebSocket", vi.fn());
    const base = document.createElement("base");
    base.setAttribute(
      "href",
      "/remote/4ad3d271a451eb40/PJTPZ2CIWEUNKRXG6SLN5NBA4I/",
    );
    document.head.append(base);
  });

  afterEach(() => {
    document.querySelector("base")?.remove();
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it("opens no socket and reports down once, so the lists keep polling", () => {
    const down = vi.fn();
    const close = connectWS(() => {}, ["task"], false, down);
    vi.advanceTimersByTime(10_000);
    expect(WebSocket).not.toHaveBeenCalled();
    expect(down).toHaveBeenCalledTimes(1);
    close();
  });

  it("reports nothing once it is closed before it began", () => {
    const down = vi.fn();
    connectWS(() => {}, ["task"], false, down)();
    vi.advanceTimersByTime(10_000);
    expect(down).not.toHaveBeenCalled();
  });
});
