// WHAT: Defines the correlated browser-to-interpreter worker protocol and debugger data.
// HOW: Every session request carries a request ID while snapshots preserve ordered typed learner variables.
import type { AssetDescriptor, AudioCommand, GraphicsCommand, InterpreterDiagnostic, PointerEvent, VariableChange, VariableSnapshot } from "../features/execution/interpreter";

export type PythonWorkerRequest =
  | { type: "start-run"; requestId: number; source: string; mode: "run" | "step"; assets: AssetDescriptor[] }
  | { type: "resume-run"; requestId: number }
  | { type: "step"; requestId: number }
  | { type: "pause"; requestId: number }
  | { type: "input"; requestId: number; text: string }
  | { type: "keys"; requestId: number; keys: string[] }
  | { type: "clear-keys"; requestId: number }
  | { type: "pointer"; requestId: number; event: PointerEvent }
  | { type: "audio-failure"; requestId: number; commandId: number; message: string; line: number };

export type PythonWorkerResponse =
  | { type: "ready" }
  | {
      type: "output";
      requestId: number;
      line: number;
      text: string;
    }
  | {
      type: "snapshot";
      requestId: number;
      line: number;
      variables: VariableSnapshot[];
      changes: VariableChange[];
    }
  | {
      type: "graphics";
      requestId: number;
      surfaceId: "main";
      commands: GraphicsCommand[];
    }
  | { type: "audio-command"; requestId: number; commandId: number; line: number; command: AudioCommand }
  | { type: "drag-registration"; requestId: number; spriteIds: number[] }
  | { type: "event-idle"; requestId: number; dragSpriteIds: number[] }
  | {
      type: "input-request";
      requestId: number;
      line: number;
      prompt: string;
      mode: "run" | "step";
      variables: VariableSnapshot[];
      changes: VariableChange[];
    }
  | { type: "paused"; requestId: number }
  | {
      type: "terminal-result";
      requestId: number;
      status: "completed" | "syntax-error" | "runtime-error" | "limit-error" | "cancelled";
      line?: number;
      durationMs: number;
      error?: string;
      diagnostic?: InterpreterDiagnostic;
      outputTruncated: boolean;
    };
