// WHAT: Verifies correlated interactive and audio behavior at the worker protocol boundary.
// HOW: Reimports the worker with a stubbed self and Vitest fake timers, without adding a worker harness dependency.
import { afterEach, describe, expect, it, vi } from "vitest";
import type { PythonWorkerRequest, PythonWorkerResponse } from "../contracts";

type WorkerScope = {
  onmessage: ((event: MessageEvent<PythonWorkerRequest>) => void) | null;
  postMessage: ReturnType<typeof vi.fn>;
  setTimeout: typeof globalThis.setTimeout;
  clearTimeout: typeof globalThis.clearTimeout;
};

async function createWorker() {
  vi.resetModules();
  vi.useFakeTimers();
  const messages: PythonWorkerResponse[] = [];
  const scope: WorkerScope = {
    onmessage: null,
    postMessage: vi.fn((message: PythonWorkerResponse) => messages.push(message)),
    setTimeout: globalThis.setTimeout,
    clearTimeout: globalThis.clearTimeout,
  };
  vi.stubGlobal("self", scope);
  await import("./interpreter.worker");
  return {
    messages,
    send(request: PythonWorkerRequest) { scope.onmessage?.({ data: request } as MessageEvent<PythonWorkerRequest>); },
  };
}

const audioAssets = [{ id: "audio-1", path: "tone.mp3", media_type: "audio/mpeg" }];
const eventSource = 'events:\n    on_click:\n        value = 1\n        print(value)\n';

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("interpreter worker interactive protocol", () => {
  it("starts event programs idle and dispatches pointer handlers serially back to idle", async () => {
    const worker = await createWorker();
    worker.send({ type: "start-run", requestId: 1, source: eventSource, mode: "run", assets: [] });
    expect(worker.messages.some((message) => message.type === "event-idle" && message.requestId === 1)).toBe(true);
    worker.send({ type: "pointer", requestId: 1, event: { type: "click", x: 10, y: 20 } });
    expect(worker.messages.some((message) => message.type === "output" && message.text === "1\n")).toBe(true);
    expect(worker.messages.filter((message) => message.type === "event-idle" && message.requestId === 1)).toHaveLength(2);
  });

  it("holds a pointer received while paused until resume", async () => {
    const worker = await createWorker();
    worker.send({ type: "start-run", requestId: 2, source: eventSource, mode: "run", assets: [] });
    worker.send({ type: "pause", requestId: 2 });
    worker.send({ type: "pointer", requestId: 2, event: { type: "click", x: 1, y: 1 } });
    expect(worker.messages.some((message) => message.type === "output")).toBe(false);
    worker.send({ type: "resume-run", requestId: 2 });
    expect(worker.messages.some((message) => message.type === "output" && message.text === "1\n")).toBe(true);
  });

  it("uses Step from event-idle for one handler statement at a time", async () => {
    const worker = await createWorker();
    worker.send({ type: "start-run", requestId: 3, source: eventSource, mode: "run", assets: [] });
    worker.send({ type: "step", requestId: 3 });
    worker.send({ type: "pointer", requestId: 3, event: { type: "click", x: 0, y: 0 } });
    expect(worker.messages.some((message) => message.type === "output")).toBe(false);
    const assignmentSnapshot = worker.messages.find((message) => message.type === "snapshot" && message.variables.some(({ name }) => name === "value"));
    expect(assignmentSnapshot).toBeDefined();
    worker.send({ type: "step", requestId: 3 });
    expect(worker.messages.some((message) => message.type === "output" && message.text === "1\n")).toBe(true);
  });

  it("ignores pointer events from a replaced request", async () => {
    const worker = await createWorker();
    worker.send({ type: "start-run", requestId: 4, source: eventSource, mode: "run", assets: [] });
    worker.send({ type: "start-run", requestId: 5, source: 'print("fresh")\n', mode: "run", assets: [] });
    worker.send({ type: "pointer", requestId: 4, event: { type: "click", x: 1, y: 2 } });
    expect(worker.messages.filter((message) => message.type === "output").map((message) => message.text)).toEqual(["fresh\n"]);
    expect(worker.messages.some((message) => message.type === "event-idle" && message.requestId === 4)).toBe(true);
  });

  it("accepts only the current audio command failure for the current request", async () => {
    const worker = await createWorker();
    worker.send({ type: "start-run", requestId: 6, source: 'play("tone.mp3")\n', mode: "run", assets: audioAssets });
    const command = worker.messages.find((message) => message.type === "audio-command");
    expect(command?.type).toBe("audio-command");
    if (command?.type !== "audio-command") throw new Error("expected audio command");
    worker.send({ type: "audio-failure", requestId: 6, commandId: command.commandId + 1, message: "stale command", line: command.line });
    expect(worker.messages.filter((message) => message.type === "terminal-result" && message.status === "runtime-error")).toHaveLength(0);
    worker.send({ type: "start-run", requestId: 7, source: 'print("fresh")\n', mode: "run", assets: [] });
    worker.send({ type: "audio-failure", requestId: 6, commandId: command.commandId, message: "stale request", line: command.line });
    expect(worker.messages.filter((message) => message.type === "terminal-result" && message.status === "runtime-error")).toHaveLength(0);
    worker.send({ type: "audio-failure", requestId: 7, commandId: command.commandId, message: "current failure", line: command.line });
    expect(worker.messages.filter((message) => message.type === "terminal-result" && message.status === "runtime-error")).toHaveLength(0);
    worker.send({ type: "start-run", requestId: 8, source: 'play("tone.mp3")\n', mode: "run", assets: audioAssets });
    const current = worker.messages.filter((message) => message.type === "audio-command").at(-1);
    expect(current?.type).toBe("audio-command");
    if (current?.type !== "audio-command") throw new Error("expected current audio command");
    worker.send({ type: "audio-failure", requestId: 8, commandId: current.commandId, message: "current failure", line: current.line });
    expect(worker.messages.filter((message) => message.type === "terminal-result" && message.status === "runtime-error")).toHaveLength(1);
  });
});

describe("interpreter worker accumulated slice changes", () => {
  function snapshotsFor(messages: PythonWorkerResponse[], requestId: number) {
    return messages.filter((message): message is Extract<PythonWorkerResponse, { type: "snapshot" }> => message.type === "snapshot" && message.requestId === requestId);
  }

  it("reports a change followed by a statement that changes nothing before sleep", async () => {
    const worker = await createWorker();
    worker.send({ type: "start-run", requestId: 14, source: 'print("start")\nx = 1\nprint("hi")\nsleep(1)\n', mode: "run", assets: [] });
    const snapshot = snapshotsFor(worker.messages, 14).at(-1);
    expect(snapshot?.changes).toContainEqual(expect.objectContaining({ name: "x", current: { type: "number", value: "1" } }));
  });

  it("reports changes for every variable changed in one slice", async () => {
    const worker = await createWorker();
    worker.send({ type: "start-run", requestId: 15, source: 'print("start")\nx = 1\ny = 2\nsleep(1)\n', mode: "run", assets: [] });
    const snapshot = snapshotsFor(worker.messages, 15).at(-1);
    expect(snapshot?.changes.map((change) => change.name).sort()).toEqual(["x", "y"]);
  });

  it("reports only the last change of a variable changed twice in one slice", async () => {
    const worker = await createWorker();
    worker.send({ type: "start-run", requestId: 16, source: 'print("start")\nx = 1\nx = 2\nsleep(1)\n', mode: "run", assets: [] });
    const changes = snapshotsFor(worker.messages, 16).at(-1)?.changes.filter((change) => change.name === "x") ?? [];
    expect(changes).toHaveLength(1);
    expect(changes[0]?.current).toEqual({ type: "number", value: "2" });
  });
});

describe("interpreter worker execution highlight", () => {
  it("highlights the last changing statement instead of a later print or sleep", async () => {
    const worker = await createWorker();
    worker.send({
      type: "start-run",
      requestId: 10,
      source: 'x = 1\nwhile x < 3:\n    x = x + 1\n    print(x)\n    sleep(1)\n',
      mode: "run",
      assets: [],
    });
    const snapshots = worker.messages.filter((message): message is Extract<PythonWorkerResponse, { type: "snapshot" }> => message.type === "snapshot" && message.requestId === 10);
    expect(snapshots.length).toBeGreaterThan(0);
    expect(snapshots.at(-1)?.line).toBe(3);
    expect(snapshots.at(-1)?.line).not.toBe(5);
  });

  it("highlights the executed line when no statement has changed a variable", async () => {
    const worker = await createWorker();
    worker.send({ type: "start-run", requestId: 11, source: 'print("hello")\n', mode: "run", assets: [] });
    const snapshots = worker.messages.filter((message): message is Extract<PythonWorkerResponse, { type: "snapshot" }> => message.type === "snapshot" && message.requestId === 11);
    expect(snapshots.length).toBeGreaterThan(0);
    expect(snapshots.at(-1)?.line).toBe(1);
  });

  it("does not highlight a changing line from a previous run", async () => {
    const worker = await createWorker();
    worker.send({ type: "start-run", requestId: 12, source: 'print("a")\nprint("b")\nx = 1\n', mode: "run", assets: [] });
    const firstRun = worker.messages.filter((message): message is Extract<PythonWorkerResponse, { type: "snapshot" }> => message.type === "snapshot" && message.requestId === 12);
    expect(firstRun.at(-1)?.line).toBe(3);
    worker.send({ type: "start-run", requestId: 13, source: 'print("fresh")\n', mode: "run", assets: [] });
    const secondRun = worker.messages.filter((message): message is Extract<PythonWorkerResponse, { type: "snapshot" }> => message.type === "snapshot" && message.requestId === 13);
    expect(secondRun.length).toBeGreaterThan(0);
    expect(secondRun.every((message) => message.line === 1)).toBe(true);
  });
});
