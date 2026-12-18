// WHAT: Regression coverage for the educational interpreter's structured diagnostics and time-slice-batchable step API.
// HOW: Drives Interpreter.step()/submitInput() to completion with a small harness, since the worker's batching lives
// in interpreter.worker.ts and is out of scope for this direct interpreter-level suite.
import { describe, expect, it } from "vitest";
import { INTERPRETER_MESSAGES_EN, Interpreter, InterpreterError } from "./interpreter";
import type { GraphicsCommand, InterpreterDiagnostic, InterpreterErrorCode, InterpreterStep } from "./interpreter";
import { LOCALES, createTranslator, formatDiagnostic, messages } from "../../localization";

type RunResult = {
  output: string;
  graphics: GraphicsCommand[];
  status: Extract<InterpreterStep, { kind: "terminal" }>["status"] | "event-idle";
  diagnostic?: InterpreterDiagnostic;
  error?: string;
};

// Steps an Interpreter to completion, feeding queued answers to input() prompts in order.
// Parsing (syntax) errors throw directly from the constructor, mirroring interpreter.worker.ts's start(); this
// harness folds that into the same terminal shape step()/submitInput() return for runtime and limit errors.
function runAll(source: string, inputs: string[] = []): RunResult {
  let interpreter: Interpreter;
  try {
    interpreter = new Interpreter(source);
  } catch (error: unknown) {
    if (error instanceof InterpreterError) {
      return {
        output: "",
        graphics: [],
        status: error.category === "limit" ? "limit-error" : error.category === "syntax" ? "syntax-error" : "runtime-error",
        diagnostic: { category: error.category, code: error.code, params: error.params, line: error.line, column: error.column },
        error: error.message,
      };
    }
    throw error;
  }
  let output = "";
  const graphics: GraphicsCommand[] = [];
  let inputIndex = 0;
  let result: InterpreterStep = interpreter.step();
  let guard = 0;
  while (true) {
    if (result.kind === "step") {
      output += result.output;
      if (result.graphics !== undefined) graphics.push(result.graphics);
    }
    if (result.kind === "terminal") {
      return { output, graphics, status: result.status, diagnostic: result.diagnostic, error: result.error };
    }
    if (result.kind === "event-idle") return { output, graphics, status: "event-idle" };
    guard += 1;
    if (guard > 200_000) throw new Error("runAll: exceeded step guard without reaching a terminal result");
    result = result.kind === "waiting-input" ? interpreter.submitInput(inputs[inputIndex++] ?? "") : interpreter.step();
  }
}

describe("Interpreter", () => {
  it("prints arithmetic and string concatenation", () => {
    const result = runAll('print(1 + 2)\nprint("a" + "b")\n');
    expect(result.status).toBe("completed");
    expect(result.output).toBe("3\nab\n");
  });

  it("runs if/elif/else and a for loop with a negative step", () => {
    const branch = runAll("x = 5\nif x < 0:\n    print(\"neg\")\nelif x == 0:\n    print(\"zero\")\nelse:\n    print(\"pos\")\n");
    expect(branch.status).toBe("completed");
    expect(branch.output).toBe("pos\n");

    const loop = runAll("for i in range(5, 0, -1):\n    print(i)\n");
    expect(loop.status).toBe("completed");
    expect(loop.output).toBe("5\n4\n3\n2\n1\n");
  });

  it("runs a while loop with a counter", () => {
    const result = runAll("x = 0\nwhile x < 3:\n    print(x)\n    x = x + 1\n");
    expect(result.status).toBe("completed");
    expect(result.output).toBe("0\n1\n2\n");
  });

  it("reads input() through int() and uses it", () => {
    const result = runAll("x = int(input())\nprint(x * 2)\n", ["21"]);
    expect(result.status).toBe("completed");
    expect(result.output).toBe("42\n");
  });

  it("reports variable_not_defined for an unknown variable", () => {
    const result = runAll("print(y)\n");
    expect(result.status).toBe("runtime-error");
    expect(result.diagnostic?.code).toBe("variable_not_defined");
    expect(result.diagnostic?.params.name).toBe("y");
    expect(result.diagnostic?.line).toBe(1);
    expect(result.error?.startsWith("Line 1, column")).toBe(true);
  });

  it("reports unsupported_keyword for an unimplemented keyword", () => {
    const result = runAll("def f():\n    pass\n");
    expect(result.status).toBe("syntax-error");
    expect(result.diagnostic?.code).toBe("unsupported_keyword");
    expect(result.diagnostic?.params.word).toBe("def");
  });

  it("accepts identifiers that merely start with a reserved keyword", () => {
    const result = runAll("passes = 1\ndefine = 2\nprint(passes + define)\n");
    expect(result.status).toBe("completed");
    expect(result.output).toBe("3\n");
  });

  it("reports augmented_assignment for +=", () => {
    const result = runAll("x = 1\nx += 1\n");
    expect(result.status).toBe("syntax-error");
    expect(result.diagnostic?.code).toBe("augmented_assignment");
    expect(result.diagnostic?.params).toEqual({ name: "x", op: "+" });
  });

  it("reports unsupported_character for a list literal", () => {
    const result = runAll("x = [1]\n");
    expect(result.status).toBe("syntax-error");
    expect(result.diagnostic?.code).toBe("unsupported_character");
    expect(result.diagnostic?.params.char).toBe("[");
  });

  it("reports division_by_zero for print(1 / 0)", () => {
    const result = runAll("print(1 / 0)\n");
    expect(result.status).toBe("runtime-error");
    expect(result.diagnostic?.code).toBe("division_by_zero");
  });

  it("emits one circle graphics command", () => {
    const result = runAll("circle(100, 100, 20)\n");
    expect(result.status).toBe("completed");
    expect(result.graphics).toHaveLength(1);
    expect(result.graphics[0]?.type).toBe("circle");
  });

  it("reports a statement-limit error for an infinite loop", () => {
    const result = runAll("while True:\n    x = 1\n");
    expect(result.status).toBe("limit-error");
    expect(result.diagnostic?.code).toBe("statement_limit");
  });
});

describe("interactive interpreter and learner audio", () => {
  const assets = [
    { id: "audio-1", path: "tone.mp3", media_type: "audio/mpeg" },
    { id: "image-1", path: "ball.png", media_type: "image/png" },
  ];

  function idle(source: string, suppliedAssets = assets) {
    const interpreter = new Interpreter(source, suppliedAssets);
    let output = "";
    const graphics: GraphicsCommand[] = [];
    let result: InterpreterStep;
    for (let guard = 0; guard < 200_000; guard += 1) {
      result = interpreter.step();
      if (result.kind === "step") { output += result.output; if (result.graphics) graphics.push(result.graphics); }
      if (result.kind === "event-idle" || result.kind === "terminal") return { interpreter, output, graphics, result };
      if (result.kind === "waiting-input") throw new Error("idle: unexpected input request");
    }
    throw new Error("idle: exceeded step guard");
  }

  function toIdle(interpreter: Interpreter, startingOutput = "", startingGraphics: GraphicsCommand[] = []) {
    let output = startingOutput;
    const graphics = startingGraphics;
    for (let guard = 0; guard < 200_000; guard += 1) {
      const result = interpreter.step();
      if (result.kind === "step") { output += result.output; if (result.graphics) graphics.push(result.graphics); }
      if (result.kind === "event-idle" || result.kind === "terminal") return { output, graphics, result };
      if (result.kind === "waiting-input") return { output, graphics, result };
    }
    throw new Error("toIdle: exceeded step guard");
  }

  it("emits standalone play, play_loop, and stop_sound commands with default and explicit volume", () => {
    const interpreter = new Interpreter('play("tone.mp3")\nplay_loop("tone.mp3", 0.4)\nstop_sound()\n', assets);
    expect(interpreter.step()).toMatchObject({ kind: "step", audio: { type: "play", assetId: "audio-1", loop: false, volume: 1 } });
    expect(interpreter.step()).toMatchObject({ kind: "step", audio: { type: "play-loop", assetId: "audio-1", loop: true, volume: 0.4 } });
    expect(interpreter.step()).toMatchObject({ kind: "step", audio: { type: "stop-sound" } });
    expect(interpreter.step()).toMatchObject({ kind: "terminal", status: "completed" });
  });

  it.each([
    ["play()", "syntax-error"],
    ["play(1)", "runtime-error"],
    ['play("tone.mp3", 1.1)', "runtime-error"],
    ['play("missing.mp3")', "runtime-error"],
    ['play("ball.png")', "runtime-error"],
  ] as const)("rejects invalid audio statement %s", (source, expectedStatus) => {
    expect(runAll(source, []).status).toBe(expectedStatus);
  });

  it("accepts one final events section and rejects duplicate, nested, or later sequential handlers", () => {
    const valid = idle('ready = 1\nevents:\n    on_click:\n        print(click_x)\n');
    expect(valid.result.kind).toBe("event-idle");
    for (const source of [
      'events:\n    on_click:\n        print(1)\n    on_click:\n        print(2)\n',
      'events:\n    on_click:\n        if True:\n            events:\n                on_click:\n                    print(1)\n',
      'events:\n    on_click:\n        print(1)\nafter = 2\n',
    ]) expect(runAll(source, []).status).toBe("syntax-error");
    expect(runAll('events:\n    on_drag(ball):\n        print(drag_x)\n').status).toBe("runtime-error");
  });

  it("runs initialization once, dispatches click coordinates, and persists handler variables", () => {
    const session = idle('starts = 1\nclicks = 0\nevents:\n    on_click:\n        clicks = clicks + 1\n        print(click_x, click_y)\n');
    expect(session.result.kind).toBe("event-idle");
    expect(session.interpreter.snapshot).toContainEqual({ name: "starts", type: "number", value: "1" });
    session.interpreter.receivePointer({ type: "click", x: 12, y: 34 });
    const after = toIdle(session.interpreter, session.output, session.graphics);
    expect(after.output).toBe("12 34\n");
    expect(session.interpreter.snapshot).toContainEqual({ name: "clicks", type: "number", value: "1" });
    expect(after.result.kind).toBe("event-idle");
  });

  it("reports sprite property changes with the property name and old and new property values", () => {
    const interpreter = new Interpreter('ball = Sprite("ball.png")\nball.center_x = 395\n', assets);
    interpreter.step();
    expect(interpreter.step()).toMatchObject({
      kind: "step",
      changes: [{
        name: "ball",
        property: "center_x",
        previous: { type: "number", value: "400" },
        current: { type: "number", value: "395" },
        kind: "changed",
      }],
    });
  });

  it("reports plain variable assignments with the variable's own value and no property", () => {
    const interpreter = new Interpreter("x = 1\nx = 2\n", assets);
    interpreter.step();
    const result = interpreter.step();
    expect(result).toMatchObject({
      kind: "step",
      changes: [{ name: "x", previous: { type: "number", value: "1" }, current: { type: "number", value: "2" }, kind: "changed" }],
    });
    if (result.kind !== "step") throw new Error("expected step result");
    expect(result.changes[0]?.property).toBeUndefined();
  });

  it("registers the initialized sprite and emits proposed-center assignments from its drag handler", () => {
    const session = idle('ball = Sprite("ball.png")\nevents:\n    on_drag(ball):\n        ball.center_x = drag_x\n        ball.center_y = drag_y\n        proposed_x = drag_x\n        proposed_y = drag_y\n');
    expect(session.interpreter.registeredDragSpriteIds).toEqual([1]);
    session.interpreter.receivePointer({ type: "drag", spriteId: 1, x: 530, y: 180 });
    const after = toIdle(session.interpreter, session.output, session.graphics);
    expect(after.graphics.filter((command) => command.type === "sprite-update")).toEqual([
      expect.objectContaining({ type: "sprite-update", spriteId: 1, center_x: 530, center_y: 225 }),
      expect.objectContaining({ type: "sprite-update", spriteId: 1, center_x: 530, center_y: 180 }),
    ]);
    expect(session.interpreter.snapshot).toContainEqual({ name: "proposed_x", type: "number", value: "530" });
    expect(session.interpreter.snapshot).toContainEqual({ name: "proposed_y", type: "number", value: "180" });
  });

  it("ignores stale drags after the registered sprite is removed", () => {
    const session = idle('ball = Sprite("ball.png")\nevents:\n    on_drag(ball):\n        ball.remove()\n        print("dragged")\n');
    session.interpreter.receivePointer({ type: "drag", spriteId: 1, x: 1, y: 2 });
    const afterRemoval = toIdle(session.interpreter, session.output, session.graphics);
    expect(afterRemoval.output).toBe("dragged\n");
    expect(session.interpreter.registeredDragSpriteIds).toEqual([]);
    session.interpreter.receivePointer({ type: "drag", spriteId: 1, x: 3, y: 4 });
    expect(session.interpreter.step().kind).toBe("event-idle");
    expect(session.interpreter.snapshot.find(({ name }) => name === "ball")?.value).toBe("Sprite(ball.png)");
  });

  it("keeps event coordinates contextual and read-only", () => {
    for (const source of [
      'print(click_x)\nevents:\n    on_click:\n        print(1)\n',
      'click_x = 1\nevents:\n    on_click:\n        print(1)\n',
      'events:\n    on_click:\n        click_x = 1\n',
    ]) expect(runAll(source, []).status).not.toBe("completed");
  });

  it("parses Sprite and key_pressed calls only in assignments and rejects nested or unsupported calls", () => {
    const sprite = new Interpreter('ball = Sprite("ball.png")\n', assets);
    expect(sprite.step()).toMatchObject({ kind: "step", graphics: { type: "sprite-create", spriteId: 1 } });
    expect(sprite.step()).toMatchObject({ kind: "terminal", status: "completed" });
    const keyQuery = new Interpreter('space_down = key_pressed("space")\n');
    expect(keyQuery.step()).toMatchObject({ kind: "step", changes: [{ name: "space_down", current: { type: "boolean", value: "False" } }] });
    for (const source of [
      'value = unknown(1)\n',
      'ball = Sprite(key_pressed("space"))\n',
      'print(key_pressed("space"))\n',
    ]) expect(runAll(source, []).status).toBe("syntax-error");
  });

  it("serializes queued clicks, coalesces same-sprite drags, and caps pending clicks at 32", () => {
    const session = idle('ball = Sprite("ball.png")\nevents:\n    on_click:\n        print(click_x)\n    on_drag(ball):\n        print(drag_x)\n');
    for (let index = 0; index < 40; index += 1) session.interpreter.receivePointer({ type: "click", x: index, y: 0 });
    session.interpreter.receivePointer({ type: "drag", spriteId: 1, x: 10, y: 0 });
    session.interpreter.receivePointer({ type: "drag", spriteId: 1, x: 20, y: 0 });
    const after = toIdle(session.interpreter, session.output, session.graphics);
    expect(after.output).toBe(`${Array.from({ length: 32 }, (_, index) => `${index}\n`).join("")}20\n`);
  });

  it("completes ordinary and one-shot programs but keeps an active loop interactive until stop_sound", () => {
    expect(runAll('print("done")\n').status).toBe("completed");
    const oneShot = new Interpreter('play("tone.mp3")\n', assets);
    expect(oneShot.step()).toMatchObject({ kind: "step", audio: { type: "play" } });
    expect(oneShot.step()).toMatchObject({ kind: "terminal", status: "completed" });
    const session = idle('play_loop("tone.mp3")\nevents:\n    on_click:\n        stop_sound()\n');
    expect(session.result.kind).toBe("event-idle");
    expect(session.interpreter.hasActiveLoop).toBe(true);
    session.interpreter.receivePointer({ type: "click", x: 1, y: 1 });
    const stopped = toIdle(session.interpreter);
    expect(session.interpreter.hasActiveLoop).toBe(false);
    expect(stopped.result.kind).toBe("event-idle");
  });

  it("supports handler input and sleep and enforces per-handler statement bounds", () => {
    const session = idle('events:\n    on_click:\n        answer = input()\n        sleep(0)\n        print(answer)\n');
    session.interpreter.receivePointer({ type: "click", x: 0, y: 0 });
    let waiting = session.interpreter.step();
    expect(waiting.kind).toBe("waiting-input");
    const submitted = session.interpreter.submitInput("ok");
    expect(submitted.kind).toBe("step");
    expect(session.interpreter.step()).toMatchObject({ kind: "sleeping", seconds: 0 });
    expect(toIdle(session.interpreter).output).toBe("ok\n");

    const bounded = idle('events:\n    on_click:\n        while True:\n            x = 1\n');
    bounded.interpreter.receivePointer({ type: "click", x: 0, y: 0 });
    let result: InterpreterStep = bounded.interpreter.step();
    for (let guard = 0; guard < 100_002 && result.kind !== "terminal"; guard += 1) result = bounded.interpreter.step();
    expect(result).toMatchObject({ kind: "terminal", status: "limit-error", diagnostic: { code: "statement_limit" } });
  });
});

describe("localization", () => {
  const codes = Object.keys(INTERPRETER_MESSAGES_EN) as InterpreterErrorCode[];

  it("supplies every interp_ key with non-empty text for every locale", () => {
    for (const locale of LOCALES) {
      const dictionary = messages[locale];
      expect(dictionary.interp_location.length).toBeGreaterThan(0);
      for (const code of codes) {
        const key = `interp_${code}` as const;
        expect(dictionary[key], `${locale}.${key}`).toBeTruthy();
        expect((dictionary[key] as string).length, `${locale}.${key}`).toBeGreaterThan(0);
      }
    }
  });

  it("formats a diagnostic with substituted params and no leftover placeholders", () => {
    const t = createTranslator("ro");
    const text = formatDiagnostic(t, { category: "runtime", code: "variable_not_defined", params: { name: "y" }, line: 1, column: 7 });
    expect(text).toContain("y");
    expect(text).toContain("1");
    expect(text).not.toContain("{");
  });
});
