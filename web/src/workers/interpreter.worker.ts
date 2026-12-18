// WHAT: Runs the dependency-free educational interpreter in an isolated browser worker.
// HOW: Buffers each time slice's graphics, output, and snapshot into at most one message per kind, flushed at slice
// boundaries and before any message that must reflect the latest state (input requests, sleeps, pauses, terminal results).
import { Interpreter, InterpreterError } from "../features/execution/interpreter";
import type { GraphicsCommand, InterpreterStep, VariableChange } from "../features/execution/interpreter";
import type { PythonWorkerRequest, PythonWorkerResponse } from "../contracts";

const SLICE_BUDGET_MS = 12;

let interpreter: Interpreter | null = null;
let activeRequestId: number | null = null;
let running = false;
let runMode: "run" | "step" = "run";
let startedAt = 0;
let sleepTimer: number | null = null;
let sleepStarted = 0;
let sleepRemaining = 0;
let sleepingRequestId: number | null = null;
let eventIdle = false;
let lastDragIds = "";
let paused = false;
let stepArmed = false;
let nextAudioCommandId = 0;
let latestAudioCommandId = 0;

let pendingGraphics: GraphicsCommand[] = [];
let pendingOutput = "";
let lastLine = 0;
let lastChangeLine: number | null = null;
let lastChanges: VariableChange[] = [];
let dirty = false;

function post(message: PythonWorkerResponse): void {
  self.postMessage(message);
}

function duration(): number {
  return performance.now() - startedAt;
}

function flush(requestId: number): void {
  if (pendingGraphics.length > 0) {
    post({ type: "graphics", requestId, surfaceId: "main", commands: pendingGraphics });
    pendingGraphics = [];
  }
  if (pendingOutput.length > 0) {
    post({ type: "output", requestId, line: lastLine, text: pendingOutput });
    pendingOutput = "";
  }
  if (dirty) {
    post({ type: "snapshot", requestId, line: lastChangeLine ?? lastLine, variables: interpreter?.snapshot ?? [], changes: lastChanges });
    dirty = false;
    lastChanges = [];
  }
}

function postStep(requestId: number, result: InterpreterStep): void {
  if (result.kind === "step") {
    if (result.graphics !== undefined) {
      pendingGraphics.push(result.graphics);
    }
    if (result.output.length > 0) {
      pendingOutput += result.output;
    }
    if (result.audio !== undefined) {
      flush(requestId);
      const commandId = ++nextAudioCommandId;
      latestAudioCommandId = commandId;
      post({ type: "audio-command", requestId, commandId, line: result.line, command: result.audio });
    }
    lastLine = result.line;
    if (result.changes.length > 0) lastChangeLine = result.line;
    for (const change of result.changes) {
      const index = lastChanges.findIndex((item) => item.name === change.name);
      if (index === -1) lastChanges.push(change);
      else lastChanges[index] = change;
    }
    dirty = true;
    return;
  }
  if (result.kind === "event-idle") {
    flush(requestId);
    eventIdle = true;
    running = false;
    const ids = interpreter?.registeredDragSpriteIds ?? [];
    lastDragIds = JSON.stringify(ids);
    post({ type: "event-idle", requestId, dragSpriteIds: ids });
  } else if (result.kind === "waiting-input") {
    flush(requestId);
    post({
      type: "input-request",
      requestId,
      line: result.line,
      prompt: result.prompt,
      mode: runMode,
      variables: result.snapshot,
      changes: result.changes,
    });
  } else if (result.kind === "sleeping") {
    flush(requestId);
    sleepRemaining = result.seconds * 1000;
    sleepingRequestId = requestId;
    running = false;
    if (sleepRemaining === 0) {
      sleepRemaining = 0;
      running = runMode === "run";
      void runBatches(requestId);
    } else {
      sleepStarted = performance.now();
      sleepTimer = self.setTimeout(() => {
        sleepTimer = null;
        sleepRemaining = 0;
        sleepingRequestId = null;
        running = runMode === "run";
        void runBatches(requestId);
      }, sleepRemaining);
    }
  }
}

function terminal(requestId: number, result: Extract<InterpreterStep, { kind: "terminal" }>): void {
  flush(requestId);
  if (result.line !== undefined) {
    post({ type: "snapshot", requestId, line: result.line, variables: result.snapshot, changes: result.changes });
  }
  post({
    type: "terminal-result",
    requestId,
    status: result.status,
    ...(result.line === undefined ? {} : { line: result.line }),
    durationMs: duration(),
    ...(result.error === undefined ? {} : { error: result.error }),
    ...(result.diagnostic === undefined ? {} : { diagnostic: result.diagnostic }),
    outputTruncated: result.outputTruncated,
  });
  running = false;
  interpreter = result.status === "completed" ? interpreter : null;
}

function executeOne(requestId: number): boolean {
  if (interpreter === null) return false;
  const result = interpreter.step();
  if (result.kind === "terminal") {
    terminal(requestId, result);
    return false;
  }
  postStep(requestId, result);
  const dragIds = JSON.stringify(interpreter.registeredDragSpriteIds);
  if (dragIds !== lastDragIds) {
    flush(requestId);
    lastDragIds = dragIds;
    post({ type: "drag-registration", requestId, spriteIds: interpreter.registeredDragSpriteIds });
  }
  if (result.kind === "event-idle") return false;
  if (result.kind === "waiting-input") {
    running = false;
    return false;
  }
  return result.kind !== "sleeping";
}

async function runBatches(requestId: number): Promise<void> {
  while (running && activeRequestId === requestId && interpreter !== null) {
    eventIdle = false;
    paused = false;
    stepArmed = false;
    const sliceStart = performance.now();
    while (performance.now() - sliceStart < SLICE_BUDGET_MS && running && activeRequestId === requestId) {
      if (!executeOne(requestId)) return;
    }
    flush(requestId);
    await new Promise<void>((resolve) => setTimeout(resolve, 0));
  }
  if (activeRequestId === requestId && !running && interpreter !== null && !interpreter.hasPendingInput && !eventIdle) {
    flush(requestId);
    post({ type: "paused", requestId });
  }
}

function start(request: Extract<PythonWorkerRequest, { type: "start-run" }>): void {
  nextAudioCommandId = 0;
  lastChangeLine = null;
  lastChanges = [];
  latestAudioCommandId = 0;
  try {
    interpreter = new Interpreter(request.source, request.assets);
    eventIdle = false;
    lastDragIds = "";
    activeRequestId = request.requestId;
    runMode = request.mode;
    startedAt = performance.now();
    running = request.mode === "run";
    if (request.mode === "step") {
      executeOne(request.requestId);
      flush(request.requestId);
      if (interpreter !== null && !interpreter.hasPendingInput && !interpreter.isSleeping) post({ type: "paused", requestId: request.requestId });
    } else {
      void runBatches(request.requestId);
    }
  } catch (error: unknown) {
    const issue = error instanceof InterpreterError ? error : null;
    const message = issue?.message ?? "Unable to start the interpreter.";
    const status = issue?.category === "limit" ? "limit-error" : issue?.category === "syntax" ? "syntax-error" : "runtime-error";
    post({
      type: "terminal-result",
      requestId: request.requestId,
      status,
      ...(issue === null ? {} : { line: issue.line }),
      durationMs: 0,
      error: message,
      ...(issue === null ? {} : { diagnostic: { category: issue.category, code: issue.code, params: issue.params, line: issue.line, column: issue.column } }),
      outputTruncated: false,
    });
    interpreter = null;
    running = false;
  }
}

function handleInput(request: Extract<PythonWorkerRequest, { type: "input" }>): void {
  if (interpreter === null || activeRequestId !== request.requestId || !interpreter.hasPendingInput) return;
  const result = interpreter.submitInput(request.text);
  if (result.kind === "terminal") {
    terminal(request.requestId, result);
    return;
  }
  postStep(request.requestId, result);
  if (runMode === "run") {
    running = true;
    void runBatches(request.requestId);
  } else {
    flush(request.requestId);
    post({ type: "paused", requestId: request.requestId });
  }
}

self.onmessage = (event: MessageEvent<PythonWorkerRequest>) => {
  const request = event.data;
  if (request.type === "start-run") {
    start(request);
  } else if (request.type === "resume-run" && interpreter !== null && activeRequestId === request.requestId && sleepingRequestId !== request.requestId) {
    running = true;
    paused = false;
    runMode = "run";
    void runBatches(request.requestId);
  } else if (request.type === "step" && interpreter !== null && activeRequestId === request.requestId) {
    running = false;
    paused = false;
    runMode = "step";
    if (eventIdle) { stepArmed = true; return; }
    executeOne(request.requestId);
    flush(request.requestId);
    if (interpreter !== null && !interpreter.hasPendingInput && !interpreter.isSleeping) post({ type: "paused", requestId: request.requestId });
  } else if (request.type === "pause" && interpreter !== null && activeRequestId === request.requestId) {
    running = false;
    paused = true;
    if (eventIdle) { flush(request.requestId); post({ type: "paused", requestId: request.requestId }); }
    if (sleepTimer !== null) {
      self.clearTimeout(sleepTimer);
      sleepTimer = null;
      sleepRemaining = Math.max(0, sleepRemaining - (performance.now() - sleepStarted));
    }
  } else if ((request.type === "keys" || request.type === "clear-keys") && interpreter !== null && activeRequestId === request.requestId) {
    interpreter.setKeys(request.type === "keys" ? request.keys : []);
  } else if (request.type === "resume-run" && interpreter !== null && activeRequestId === request.requestId && sleepingRequestId === request.requestId && sleepRemaining > 0) {
    running = false;
    sleepStarted = performance.now();
    sleepTimer = self.setTimeout(() => {
      sleepTimer = null;
      sleepRemaining = 0;
      sleepingRequestId = null;
      running = true;
      void runBatches(request.requestId);
    }, sleepRemaining);
  } else if (request.type === "input") {
    handleInput(request);
  } else if (request.type === "pointer" && interpreter !== null && activeRequestId === request.requestId) {
    interpreter.receivePointer(request.event);
    if (eventIdle && !paused && runMode === "run") { eventIdle = false; running = true; void runBatches(request.requestId); }
    else if (eventIdle && stepArmed && !paused) { eventIdle = false; stepArmed = false; executeOne(request.requestId); flush(request.requestId); if (interpreter !== null && !interpreter.isSleeping && !interpreter.hasPendingInput) post({ type: "paused", requestId: request.requestId }); }
  } else if (request.type === "audio-failure" && interpreter !== null && activeRequestId === request.requestId && latestAudioCommandId === request.commandId) {
    terminal(request.requestId, { kind: "terminal", status: "runtime-error", error: request.message, line: request.line, snapshot: interpreter.snapshot, changes: [], outputTruncated: false });
  }
};

post({ type: "ready" });
