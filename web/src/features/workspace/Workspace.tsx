// WHAT: Coordinates the authenticated Tutor workspace.
// HOW: Preserves project, editor, execution, lesson, chat, audio, and layout lifecycles behind the parent session gate.
import { Children, isValidElement, useCallback, useEffect, useRef, useState, type ChangeEvent, type DragEvent, type FormEvent, type KeyboardEvent, type PointerEvent, type ReactNode } from "react";
import Editor from "@monaco-editor/react";
import * as monaco from "monaco-editor";
import ReactMarkdown from "react-markdown";
import type { Components } from "react-markdown";
import { Prism as SyntaxHighlighter } from "react-syntax-highlighter";
import { vscDarkPlus } from "react-syntax-highlighter/dist/esm/styles/prism";
import remarkBreaks from "remark-breaks";
import remarkGfm from "remark-gfm";
import type { PythonWorkerRequest, PythonWorkerResponse } from "../../contracts";
import type { VariableChange, VariableSnapshot, PointerEvent as LearnerPointerEvent } from "../execution/interpreter";
import { mergeVariableChanges, type VariableChangeMap } from "../execution/variable-changes";
import type { GraphicsCommand } from "../execution/interpreter";
import { unifiedDiff } from "../execution/diff";
import {
  ApiError,
  archiveProject,
  createProject,
  deleteAsset,
  getProject,
  getLesson,
  getLayoutPreferences,
  getSoundPreferences,
  listAssets,
  listLessons,
  listProjects,
  renameProject,
  resetLesson,
  saveProjectFile,
  saveProjectGoals,
  saveLayoutPreferences,
  saveSoundPreferences,
  startLesson,
  streamTutorChat,
  fetchTutorSpeech,
  fetchAssetContent,
  uploadAsset,
  type AssetSummary,
  type AvailableLanguage,
  type AuthUser,
  type LessonDetail,
  type LessonSummary,
  type ProjectDetail,
  type ProjectContextMessage,
  type ProjectSummary,
  type TutorChatEvent,
  type TutorChatRequest,
  type TutorExecutionEvidenceRequest,
  type TutorSessionOpeningRequest,
  type TutorToolResult,
  submitTutorToolResult,
} from "../../api";
import { formatDiagnostic, type Locale, type MessageKey, type Translator } from "../../localization";
import { LessonsView } from "../learning";
import { AdminDashboard } from "../admin/AdminDashboard";
import { exportGraphicsPng, GraphicsCanvas } from "../graphics";
import { playVictoryFanfare } from "../celebration/sound";
import { LearnerAudioController } from "../execution/learner-audio";
import { WorkspaceHeader } from "./WorkspaceHeader";

const DEFAULT_MAIN_RATIO = 0.5;
const DEFAULT_RIGHT_RATIO = 0.5;
const DEFAULT_ASSET_RATIO = 0.15;
const MIN_RATIO = 0.25;
const MAX_RATIO = 0.75;
const MIN_ASSET_RATIO = 0.1;
const MAX_ASSET_RATIO = 0.5;
const PROJECT_ERROR: MessageKey = "projectUpdateError";

type AssetDragData = {
  kind: "project" | "global";
  assetId: string;
  path: string;
};

type ChatMessage =
  | { id: string; role: "user"; text: string }
  | {
      id: string;
      role: "assistant";
      text: string;
       outcome: "pending" | "completed" | "cancelled" | "failed";
       failureKey?: MessageKey;
       speech_available: boolean;
    };

type ActiveChatRequest = {
  requestId: string;
  controller: AbortController;
};

type ExecutionAttempt = {
  attemptId: string;
  requestId: number;
  projectId: number;
  source: string;
  sourceRevision: number;
  inputValues: string[];
  origin: "learner" | "tutor";
  signature: string;
};

type TerminalExecutionAttempt = ExecutionAttempt & {
  status: TutorExecutionEvidenceRequest["status"];
  diagnosticLine?: number;
  diagnosticMessage?: string;
  consoleText: string;
};

type LearnerAudioPlaybackToken = {
  workerGeneration: number;
  requestId: number;
  commandId: number;
  projectId: number;
  attemptId: string;
};
type PendingLearnerAudioFailure = { token: LearnerAudioPlaybackToken; message: string; line: number };

type PendingTutorTool = {
  callId: string;
  projectId: number;
  requestId: string;
  userMessageId: string;
  assistantMessageId: string;
};

type TutorEventHandler = (
  event: TutorChatEvent,
  projectId: number,
  requestId: string,
  userMessageId: string,
  assistantMessageId: string,
) => void;

type StagedCodeProposal = {
  expectedRevision: number;
  startLine: number;
  endLine: number;
  oldText: string;
  newText: string;
  explanation: string;
};

type ToolArguments = Record<string, unknown>;

function decodeToolArguments(text: string): ToolArguments | null {
  try {
    const value: unknown = JSON.parse(text);
    return typeof value === "object" && value !== null && !Array.isArray(value)
      ? value as ToolArguments
      : null;
  } catch {
    return null;
  }
}

function sourceLines(source: string): string[] {
  return source.split(/\r?\n/);
}

function numberedSource(source: string, startLine: number, endLine: number): string {
  return sourceLines(source)
    .slice(startLine - 1, endLine)
    .map((line, index) => `${startLine + index} | ${line}`)
    .join("\n");
}

function sourceSelection(source: string, startLine: number, endLine: number): string {
  return sourceLines(source).slice(startLine - 1, endLine).join("\n");
}

function reduceConsoleText(text: string): string {
  const trailingNewline = text.endsWith("\n");
  const lines = text.split(/\r?\n/);
  if (trailingNewline) lines.pop();
  if (lines.length <= 10) return text;
  const omitted = lines.length - 10;
  const reduced = [...lines.slice(0, 5), `… ${omitted} lines omitted …`, ...lines.slice(-5)].join("\n");
  return trailingNewline ? `${reduced}\n` : reduced;
}

function executionResultText(attempt: TerminalExecutionAttempt): string {
  let text = `RUN ${attempt.attemptId} — ${attempt.status}`;
  if (attempt.diagnosticLine !== undefined || attempt.diagnosticMessage !== undefined) {
    text += "\n\nDiagnostic:\n";
    if (attempt.diagnosticLine !== undefined) {
      text += `Line ${attempt.diagnosticLine}`;
      if (attempt.diagnosticMessage !== undefined) text += ": ";
    }
    if (attempt.diagnosticMessage !== undefined) text += attempt.diagnosticMessage;
  }
  return `${text}\n\nConsole:\n${reduceConsoleText(attempt.consoleText)}`;
}

const assistantMarkdownComponents: Components = {
  pre({ children, ...props }) {
    const codeChildren = Children.toArray(children);
    const codeChild = codeChildren.length === 1 && isValidElement<{ className?: string; children?: ReactNode }>(codeChildren[0])
      ? codeChildren[0]
      : null;
    const className = codeChild?.props.className ?? "";
    const codeText = codeChild?.props.children;

    if (codeChild && typeof codeText === "string" && className.split(/\s+/).includes("language-python")) {
      return (
        <div className="chat-python-highlight">
          <SyntaxHighlighter
            language="python"
            style={vscDarkPlus}
            customStyle={{
              margin: "0.75em 0",
              padding: "0.7em",
              overflowX: "auto",
              background: "#1e1e1e",
              font: "1em/1.2 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
              whiteSpace: "pre",
            }}
          >
            {codeText.replace(/\n$/, "")}
          </SyntaxHighlighter>
        </div>
      );
    }

    return <pre {...props}>{children}</pre>;
  },
};

function ControlIcon({ kind }: { kind: "stop" | "send" }) {
  if (kind === "stop") {
    return <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6h12v12H6z" fill="currentColor" /></svg>;
  }
  return <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m7 4 13 8-13 8z" fill="currentColor" /></svg>;
}

function isAbortError(error: unknown, signal: AbortSignal): boolean {
  return signal.aborted || (error instanceof DOMException && error.name === "AbortError");
}

function tutorFailureKey(error: unknown): MessageKey {
  const code = error instanceof ApiError
    ? error.code
    : typeof error === "string"
      ? error
      : null;
  if ((error instanceof ApiError && error.status === 429) || code === "ai_limit_reached") {
    return "tutorLimit";
  }
  if ((error instanceof ApiError && error.status === 503)
    || code === "provider_auth_required"
    || code === "provider_unavailable"
    || code === "provider_configuration"
    || code === "ai_unavailable") {
    return "tutorUnavailable";
  }
  if (code === "ai_queue_full" || code === "ai_queue_timeout" || code === "queue_full" || code === "timeout") {
    return "tutorBusy";
  }
  if ((error instanceof ApiError && error.status === 409) || code === "ai_request_active") {
    return "tutorAlreadyAnswering";
  }
  return "tutorCouldNotAnswer";
}

function isTutorEventForRequest(
  event: TutorChatEvent,
  projectId: number,
  requestId: string,
  userMessageId: string,
  assistantMessageId: string,
): boolean {
  return event.project_id === projectId
    && event.request_id === requestId
    && event.user_message_id === userMessageId
    && event.assistant_message_id === assistantMessageId;
}

function contextMessagesToChat(messages: ProjectContextMessage[]): ChatMessage[] {
  return messages
    .filter((message) => !(message.role === "user" && message.text.startsWith("I ran the code.")))
    .map((message) => message.role === "user"
    ? { id: message.id, role: "user", text: message.text }
    : {
         id: message.id,
         role: "assistant",
         text: message.text,
         outcome: message.outcome,
           ...(message.failure === null ? {} : { failureKey: tutorFailureKey(message.failure) }),
           speech_available: message.speech_available,
       });
}

export function Workspace({ user, availableLanguages, logoutBusy, logoutError, languageBusy, languageError, onLanguage, onLogout, onSessionExpired, t, locale }: {
  user: AuthUser;
  availableLanguages: AvailableLanguage[];
  logoutBusy: boolean;
  logoutError: MessageKey | "";
  languageBusy: boolean;
  languageError: MessageKey | "";
  onLanguage: (language: Locale) => Promise<boolean>;
  onLogout: () => void;
  onSessionExpired: () => void;
  t: Translator;
  locale: Locale;
}) {
  const mainSplitRef = useRef<HTMLDivElement>(null);
  const rightSplitRef = useRef<HTMLDivElement>(null);
  const assetSplitRef = useRef<HTMLDivElement>(null);
  const editorRef = useRef<monaco.editor.IStandaloneCodeEditor | null>(null);
  const workerRef = useRef<Worker | null>(null);
  const workerGenerationRef = useRef(0);
  const nextRequestIdRef = useRef(0);
  const activeRequestIdRef = useRef<number | null>(null);
  const assetRequestIdRef = useRef(0);
  const globalAssetLoadRequestRef = useRef(0);
  const sessionUserIdRef = useRef(user.id);
  const activeChatRequestRef = useRef<ActiveChatRequest | null>(null);
  const tutorEventHandlerRef = useRef<TutorEventHandler | null>(null);
  const pendingTutorToolRef = useRef<PendingTutorTool | null>(null);
  const sourceRevisionRef = useRef(0);
  const executionAttemptRef = useRef<ExecutionAttempt | null>(null);
  const precedingTerminalAttemptRef = useRef<TerminalExecutionAttempt | null>(null);
  const lastExecutionResultRef = useRef<TerminalExecutionAttempt | null>(null);
  const firstGraphicsCommandRef = useRef(false);
  const saveTimerRef = useRef<number | null>(null);
  const goalsSaveTimerRef = useRef<number | null>(null);
  const layoutSaveTimerRef = useRef<number | null>(null);
  const savePromiseRef = useRef<Promise<boolean> | null>(null);
  const goalsSavePromiseRef = useRef<Promise<boolean> | null>(null);
  const sourceRef = useRef("");
  const transcriptRef = useRef("");
  const executionConsoleRef = useRef("");
  const graphicsCommandsRef = useRef<GraphicsCommand[]>([]);
  const assetUrlsRef = useRef(new Map<string, string>());
  const [assetUrls, setAssetUrls] = useState<ReadonlyMap<string, string>>(new Map());
  const pressedKeysRef = useRef(new Set<string>());
  const sceneGenerationRef = useRef(0);
  const savedSourceRef = useRef("");
  const goalsRef = useRef("");
  const savedGoalsRef = useRef("");
  const tutorPreparationRef = useRef(false);
  const chatInputRef = useRef("");
  const chatPhaseRef = useRef<"idle" | "waiting" | "replying">("idle");
  const [mainRatio, setMainRatio] = useState(DEFAULT_MAIN_RATIO);
  const [rightRatio, setRightRatio] = useState(DEFAULT_RIGHT_RATIO);
  const [assetRatio, setAssetRatio] = useState(DEFAULT_ASSET_RATIO);
  const [layoutHydrated, setLayoutHydrated] = useState(false);
  const [mode, setMode] = useState<"code" | "lessons" | "admin">("code");
  const [projectSummaries, setProjectSummaries] = useState<ProjectSummary[]>([]);
  const [activeProject, setActiveProject] = useState<ProjectDetail | null>(null);
  const [source, setSource] = useState("");
  const [savedSource, setSavedSource] = useState("");
  const [stagedProposal, setStagedProposal] = useState<StagedCodeProposal | null>(null);
  const [goals, setGoals] = useState("");
  const [savedGoals, setSavedGoals] = useState("");
  const [projectState, setProjectState] = useState<"loading" | "ready" | "error">("loading");
  const [operationBusy, setOperationBusy] = useState(false);
  const [operationError, setOperationError] = useState<MessageKey | "">("");
  const [selectedProjectId, setSelectedProjectId] = useState<number | null>(null);
  const [runtimeState, setRuntimeState] = useState<"loading" | "ready" | "running" | "paused" | "waiting-input" | "failed">("loading");
  const [terminalState, setTerminalState] = useState<
    "idle" | "success" | "exception" | "cancelled" | "timeout" | "unsupported" | "load-error" | "file-error"
  >("idle");
  const [transcript, setTranscript] = useState("");
  const [outputTab, setOutputTab] = useState<"console" | "graphics">("console");
  const [graphicsCommands, setGraphicsCommands] = useState<GraphicsCommand[]>([]);
  const [outOfViewSpritePaths, setOutOfViewSpritePaths] = useState<string[]>([]);
  const [executionError, setExecutionError] = useState<string | null>(null);
  const [outputTruncated, setOutputTruncated] = useState(false);
  const [variables, setVariables] = useState<VariableSnapshot[]>([]);
  const [variableChanges, setVariableChanges] = useState<VariableChange[]>([]);
  const [latestVariableChanges, setLatestVariableChanges] = useState<VariableChangeMap>({});
  const [highlightLine, setHighlightLine] = useState<number | null>(null);
  const [lowerTab, setLowerTab] = useState<"goals" | "variables" | "assets">("variables");
  const [inputPrompt, setInputPrompt] = useState("");
  const [inputValue, setInputValue] = useState("");
  const inputRef = useRef<HTMLTextAreaElement | null>(null);
  const highlightRef = useRef<monaco.editor.IEditorDecorationsCollection | null>(null);
  const inputRunModeRef = useRef<"run" | "step">("run");
  const [lessonSummaries, setLessonSummaries] = useState<LessonSummary[]>([]);
  const [selectedLessonId, setSelectedLessonId] = useState<string | null>(null);
  const [selectedLesson, setSelectedLesson] = useState<LessonDetail | null>(null);
  const [lessonCatalogLoading, setLessonCatalogLoading] = useState(false);
  const [lessonDetailLoading, setLessonDetailLoading] = useState(false);
  const [lessonError, setLessonError] = useState<MessageKey | "">("");
  const [lessonsEntry, setLessonsEntry] = useState(0);
  const [chatMessages, setChatMessages] = useState<ChatMessage[]>([]);
  const [chatInput, setChatInput] = useState("");
  const [chatPhase, setChatPhase] = useState<"idle" | "waiting" | "replying">("idle");
  const [soundOn, setSoundOn] = useState(true);
  const [playingMessageId, setPlayingMessageId] = useState<string | null>(null);
  const [loadingMessageId, setLoadingMessageId] = useState<string | null>(null);
  const audioContextRef = useRef<AudioContext | null>(null);
  const audioSourceRef = useRef<AudioBufferSourceNode | null>(null);
  const audioTokenRef = useRef(0);
  const soundOnRef = useRef(soundOn);
  const [celebration, setCelebration] = useState<{ outcome: "success" | "partial" } | null>(null);
  const chatTranscriptEndRef = useRef<HTMLDivElement | null>(null);
  const [globalAssets, setGlobalAssets] = useState<AssetSummary[]>([]);
  const [assetError, setAssetError] = useState<MessageKey | "">("");
  const currentProjectIdRef = useRef<number | null>(null);
  const proposalExplanationRef = useRef<HTMLDetailsElement | null>(null);
  const learnerAudioRef = useRef<LearnerAudioController | null>(null);
  const learnerAudioPlaybackRef = useRef<LearnerAudioPlaybackToken | null>(null);
  const pendingLearnerAudioFailureRef = useRef<PendingLearnerAudioFailure | null>(null);
  const learnerAudioLineRef = useRef(1);
  const learnerAudioRequestRef = useRef<number | null>(null);
  const learnerAudioCommandIdRef = useRef<number | null>(null);
  const [dragEligibleSpriteIds, setDragEligibleSpriteIds] = useState<number[]>([]);
  const [eventIdle, setEventIdle] = useState(false);
  const [interactionCancelVersion, setInteractionCancelVersion] = useState(0);

  const unlockTutorAudio = useCallback(() => {
    if (audioContextRef.current === null) {
      audioContextRef.current = new AudioContext();
    }
    if (audioContextRef.current.state === "suspended") {
      void audioContextRef.current.resume();
    }
  }, []);

  const clearAudio = useCallback(() => {
    audioTokenRef.current += 1;
    const source = audioSourceRef.current;
    audioSourceRef.current = null;
    if (source !== null) {
      source.onended = null;
      source.stop();
      source.disconnect();
    }
    setPlayingMessageId(null);
    setLoadingMessageId(null);
  }, []);

  const playTutorSpeech = useCallback((projectId: number, messageId: string) => {
    unlockTutorAudio();
    if (playingMessageId === messageId) {
      clearAudio();
      return;
    }
    clearAudio();
    const token = audioTokenRef.current;
    setLoadingMessageId(messageId);
    void fetchTutorSpeech(projectId, messageId).then(async (blob) => {
      const context = audioContextRef.current;
      if (context === null || token !== audioTokenRef.current) return;
      await context.resume();
      if (token !== audioTokenRef.current) return;
      const data = await blob.arrayBuffer();
      const buffer = await context.decodeAudioData(data);
      if (token !== audioTokenRef.current) return;
      const source = context.createBufferSource();
      source.buffer = buffer;
      source.connect(context.destination);
      audioSourceRef.current = source;
      source.onended = () => {
        if (audioSourceRef.current === source) clearAudio();
      };
      source.start();
      setLoadingMessageId(null);
      setPlayingMessageId(messageId);
    }).catch(() => {
      if (token === audioTokenRef.current) clearAudio();
    });
  }, [clearAudio, playingMessageId, unlockTutorAudio]);

  useEffect(() => () => clearAudio(), [clearAudio]);
  useEffect(() => {
    const controller = new LearnerAudioController();
    learnerAudioRef.current = controller;
    return () => { controller.close(); learnerAudioRef.current = null; };
  }, []);

  const updateSource = (value: string) => {
    sourceRevisionRef.current += 1;
    sourceRef.current = value;
    setStagedProposal(null);
    setSource(value);
  };

  const replaceTranscript = (value: string) => {
    transcriptRef.current = value;
    setTranscript(value);
  };

  const appendTranscript = (value: string) => {
    transcriptRef.current += value;
    setTranscript(transcriptRef.current);
  };

  const appendExecutionOutput = (value: string) => {
    executionConsoleRef.current += value;
    appendTranscript(value);
  };

  const clearSceneResources = () => {
    sceneGenerationRef.current += 1;
    for (const url of assetUrlsRef.current.values()) URL.revokeObjectURL(url);
    assetUrlsRef.current.clear();
    setAssetUrls(new Map());
    pressedKeysRef.current.clear();
    setDragEligibleSpriteIds([]);
    setEventIdle(false);
    setInteractionCancelVersion((value) => value + 1);
  };

  useEffect(() => {
    sourceRef.current = source;
  }, [source]);

  useEffect(() => {
    savedSourceRef.current = savedSource;
  }, [savedSource]);

  useEffect(() => {
    goalsRef.current = goals;
  }, [goals]);

  useEffect(() => {
    savedGoalsRef.current = savedGoals;
  }, [savedGoals]);

  useEffect(() => {
    chatInputRef.current = chatInput;
  }, [chatInput]);

  useEffect(() => {
    chatPhaseRef.current = chatPhase;
  }, [chatPhase]);

  useEffect(() => {
    const editor = editorRef.current;
    if (editor === null) return;
    highlightRef.current?.clear();
    if (highlightLine === null) return;
    highlightRef.current = editor.createDecorationsCollection([{
      range: new monaco.Range(highlightLine, 1, highlightLine, 1),
      options: { isWholeLine: true, className: "tutor-execution-line" },
    }]);
    editor.revealLineInCenterIfOutsideViewport(highlightLine);
  }, [highlightLine]);

  useEffect(() => {
    currentProjectIdRef.current = selectedProjectId;
  }, [selectedProjectId]);

  useEffect(() => {
    chatTranscriptEndRef.current?.scrollIntoView({ block: "end" });
  }, [chatMessages, mode]);

  const cancelTutorResponse = useCallback(() => {
    setStagedProposal(null);
    pendingTutorToolRef.current = null;
    const activeRequest = activeChatRequestRef.current;
    if (activeRequest === null) {
      return;
    }
    activeRequest.controller.abort();
    activeChatRequestRef.current = null;
    setChatMessages((current) => current.map((message) => message.role === "assistant" && message.outcome === "pending"
      ? { ...message, outcome: "cancelled" }
      : message));
    setChatPhase("idle");
  }, []);

  const stopTutorResponse = useCallback(() => {
    setStagedProposal(null);
    pendingTutorToolRef.current = null;
    const activeRequest = activeChatRequestRef.current;
    if (activeRequest === null) {
      return;
    }
    activeRequest.controller.abort();
    setChatMessages((current) => current.map((message) => message.role === "assistant" && message.outcome === "pending"
      ? { ...message, outcome: "cancelled" }
      : message));
  }, []);

  const handleSessionExpired = useCallback(() => {
    cancelTutorResponse();
    clearAudio();
    onSessionExpired();
  }, [cancelTutorResponse, onSessionExpired]);

  useEffect(() => {
    let active = true;
    getSoundPreferences().then((preferences) => {
      if (active) {
        soundOnRef.current = preferences.sound_on;
        setSoundOn(preferences.sound_on);
      }
    }).catch((error: unknown) => {
      if (error instanceof ApiError && error.status === 401) handleSessionExpired();
    });
    return () => { active = false; };
  }, [handleSessionExpired, user.id]);

  useEffect(() => () => {
    cancelTutorResponse();
    if (saveTimerRef.current !== null) {
      window.clearTimeout(saveTimerRef.current);
    }
    if (goalsSaveTimerRef.current !== null) {
      window.clearTimeout(goalsSaveTimerRef.current);
    }
  }, [cancelTutorResponse]);

  useEffect(() => () => cancelTutorResponse(), [cancelTutorResponse]);

  useEffect(() => {
    let active = true;
    getLayoutPreferences()
      .then((preferences) => {
        if (!active) {
          return;
        }
        setMainRatio(Math.min(MAX_RATIO, Math.max(MIN_RATIO, preferences.mainSplitRatio)));
        setRightRatio(Math.min(MAX_RATIO, Math.max(MIN_RATIO, preferences.rightSplitRatio)));
        setAssetRatio(Math.min(MAX_ASSET_RATIO, Math.max(MIN_ASSET_RATIO, preferences.assetSplitRatio)));
        setLayoutHydrated(true);
      })
      .catch((error: unknown) => {
        if (!active) {
          return;
        }
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
        }
      });
    return () => {
      active = false;
    };
  }, [handleSessionExpired, user.id]);

  useEffect(() => {
    if (!layoutHydrated) {
      return;
    }
    if (layoutSaveTimerRef.current !== null) {
      window.clearTimeout(layoutSaveTimerRef.current);
    }
    let active = true;
    layoutSaveTimerRef.current = window.setTimeout(() => {
      layoutSaveTimerRef.current = null;
      void saveLayoutPreferences({
        mainSplitRatio: mainRatio,
        rightSplitRatio: rightRatio,
        assetSplitRatio: assetRatio,
      }).catch((error: unknown) => {
        if (!active) {
          return;
        }
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
        }
      });
    }, 500);
    return () => {
      active = false;
      if (layoutSaveTimerRef.current !== null) {
        window.clearTimeout(layoutSaveTimerRef.current);
        layoutSaveTimerRef.current = null;
      }
    };
  }, [assetRatio, handleSessionExpired, layoutHydrated, mainRatio, rightRatio]);

  useEffect(() => {
    const requestId = globalAssetLoadRequestRef.current + 1;
    globalAssetLoadRequestRef.current = requestId;
    let active = true;
    listAssets()
      .then((assets) => {
        if (active && globalAssetLoadRequestRef.current === requestId && sessionUserIdRef.current === user.id) {
          setGlobalAssets(assets);
        }
      })
      .catch((error: unknown) => {
        if (!active || globalAssetLoadRequestRef.current !== requestId) {
          return;
        }
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return;
        }
         setAssetError("assetsLoadError");
      });
    return () => {
      active = false;
    };
  }, [handleSessionExpired, t, user.id]);

  useEffect(() => {
    let active = true;
    setProjectState("loading");
    setOperationError("");

    listProjects()
      .then((summaries) => {
        if (!active) {
          return;
        }
        setProjectSummaries(summaries);
        if (summaries.length === 0) {
          setSelectedProjectId(null);
          setActiveProject(null);
           updateSource("");
          setSavedSource("");
          goalsRef.current = "";
          savedGoalsRef.current = "";
          setGoals("");
          setSavedGoals("");
          setProjectState("ready");
        } else {
          const lastProjectId = window.localStorage.getItem(`ui.lastProjectId.${user.id}`);
          const lastProject = lastProjectId === null
            ? undefined
            : summaries.find((project) => String(project.id) === lastProjectId);
          setSelectedProjectId(lastProject?.id ?? summaries[0].id);
        }
      })
      .catch((error: unknown) => {
        if (!active) {
          return;
        }
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return;
        }
        setProjectState("error");
         setOperationError(PROJECT_ERROR);
      });

    return () => {
      active = false;
    };
  }, [handleSessionExpired]);

  useEffect(() => {
    if (mode !== "lessons") {
      return;
    }

    let active = true;
    setLessonCatalogLoading(true);
    setLessonError("");

    listLessons()
      .then((summaries) => {
        if (!active) {
          return;
        }
        setLessonSummaries(summaries);
        setSelectedLessonId((current) => current !== null && summaries.some((lesson) => lesson.id === current)
          ? current
          : summaries[0]?.id ?? null);
      })
      .catch((error: unknown) => {
        if (!active) {
          return;
        }
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return;
        }
         setLessonError("lessonsLoadError");
      })
      .finally(() => {
        if (active) {
          setLessonCatalogLoading(false);
        }
      });

    return () => {
      active = false;
    };
  }, [handleSessionExpired, lessonsEntry, locale, mode]);

  useEffect(() => {
    if (mode !== "lessons" || selectedLessonId === null) {
      return;
    }

    let active = true;
    setLessonDetailLoading(true);
    setLessonError("");

    getLesson(selectedLessonId)
      .then((detail) => {
        if (active) {
          setSelectedLesson(detail);
        }
      })
      .catch((error: unknown) => {
        if (!active) {
          return;
        }
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return;
        }
         setLessonError("lessonsLoadError");
      })
      .finally(() => {
        if (active) {
          setLessonDetailLoading(false);
        }
      });

    return () => {
      active = false;
    };
  }, [handleSessionExpired, locale, mode, selectedLessonId]);

  useEffect(() => {
    clearAudio();
    if (selectedProjectId === null) {
      return;
    }
    if (activeProject !== null && activeProject.id === selectedProjectId) {
      return;
    }

    let active = true;
    cancelTutorResponse();
    if (goalsSaveTimerRef.current !== null) {
      window.clearTimeout(goalsSaveTimerRef.current);
      goalsSaveTimerRef.current = null;
    }
    setProjectState("loading");
    setOperationError("");

    getProject(selectedProjectId)
      .then((detail) => {
        if (!active) {
          return;
        }
        const mainFile = detail.files.find((file) => file.path === "main.py");
        const content = mainFile?.content ?? "";
        currentProjectIdRef.current = detail.id;
        goalsRef.current = detail.goals;
        savedGoalsRef.current = detail.goals;
        setActiveProject(detail);
         updateSource(content);
        setSavedSource(content);
        setGoals(detail.goals);
        setSavedGoals(detail.goals);
        setChatMessages(contextMessagesToChat(detail.context.messages));
        window.localStorage.setItem(`ui.lastProjectId.${user.id}`, String(detail.id));
        setProjectState("ready");
      })
      .catch((error: unknown) => {
        if (!active) {
          return;
        }
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return;
        }
        setProjectState("error");
        setOperationError(PROJECT_ERROR);
      });

    return () => {
      active = false;
    };
  }, [cancelTutorResponse, clearAudio, handleSessionExpired, selectedProjectId, user.id]);

  const sendExecutionEvidence = useCallback((attempt: TerminalExecutionAttempt, codeChange: string) => {
    if (activeChatRequestRef.current !== null) {
      return;
    }
    const projectId = attempt.projectId;
    const requestId = crypto.randomUUID();
    const userMessageId = crypto.randomUUID();
    const assistantMessageId = crypto.randomUUID();
    const request: TutorExecutionEvidenceRequest = {
      type: "execution_evidence",
      project_id: projectId,
      request_id: requestId,
      user_message_id: userMessageId,
      assistant_message_id: assistantMessageId,
      attempt_id: attempt.attemptId,
      status: attempt.status,
      console_text: reduceConsoleText(attempt.consoleText),
      code_change: codeChange,
      ...(attempt.diagnosticLine === undefined ? {} : { diagnostic_line: attempt.diagnosticLine }),
      ...(attempt.diagnosticMessage === undefined ? {} : { diagnostic_message: attempt.diagnosticMessage }),
    };
    const controller = new AbortController();
    activeChatRequestRef.current = { requestId, controller };
    setChatMessages((current) => [
      ...current,
       { id: assistantMessageId, role: "assistant", text: "", outcome: "pending", speech_available: false },
    ]);
    setChatPhase("waiting");
    void streamTutorChat(request, controller.signal, (event) => {
      tutorEventHandlerRef.current!(event, projectId, requestId, userMessageId, assistantMessageId);
    }).catch((error: unknown) => {
      if (isAbortError(error, controller.signal)) {
        if (activeChatRequestRef.current?.requestId === requestId) {
          activeChatRequestRef.current = null;
          setChatPhase("idle");
        }
        return;
      }
      if (activeChatRequestRef.current?.requestId !== requestId) {
        return;
      }
      if (error instanceof ApiError && error.status === 401) {
        setStagedProposal(null);
        pendingTutorToolRef.current = null;
        handleSessionExpired();
        return;
      }
      activeChatRequestRef.current = null;
      setChatPhase("idle");
      setStagedProposal(null);
      pendingTutorToolRef.current = null;
      setChatMessages((current) => current.map((message) => message.id === assistantMessageId
        && message.role === "assistant"
        && message.outcome === "pending"
        ? { ...message, outcome: "failed", failureKey: tutorFailureKey(error) }
        : message));
    });
  }, [handleSessionExpired]);

  const sendSessionOpening = useCallback((projectId: number) => {
    if (activeChatRequestRef.current !== null) {
      return;
    }
    const requestId = crypto.randomUUID();
    const userMessageId = crypto.randomUUID();
    const assistantMessageId = crypto.randomUUID();
    const request: TutorSessionOpeningRequest = {
      type: "session_opening",
      project_id: projectId,
      request_id: requestId,
      user_message_id: userMessageId,
      assistant_message_id: assistantMessageId,
    };
    const controller = new AbortController();
    activeChatRequestRef.current = { requestId, controller };
    setChatMessages((current) => [
      ...current,
       { id: assistantMessageId, role: "assistant", text: "", outcome: "pending", speech_available: false },
    ]);
    setChatPhase("waiting");
    void streamTutorChat(request, controller.signal, (event) => {
      tutorEventHandlerRef.current!(event, projectId, requestId, userMessageId, assistantMessageId);
    }).catch((error: unknown) => {
      if (isAbortError(error, controller.signal)) {
        if (activeChatRequestRef.current?.requestId === requestId) {
          activeChatRequestRef.current = null;
          setChatPhase("idle");
        }
        return;
      }
      if (activeChatRequestRef.current?.requestId !== requestId) {
        return;
      }
      if (error instanceof ApiError && error.status === 401) {
        setStagedProposal(null);
        pendingTutorToolRef.current = null;
        handleSessionExpired();
        return;
      }
      activeChatRequestRef.current = null;
      setChatPhase("idle");
      setStagedProposal(null);
      pendingTutorToolRef.current = null;
      setChatMessages((current) => current.map((message) => message.id === assistantMessageId
        && message.role === "assistant"
        && message.outcome === "pending"
        ? { ...message, outcome: "failed", failureKey: tutorFailureKey(error) }
        : message));
    });
  }, [handleSessionExpired]);

  const submitPendingTutorToolResult = useCallback((pending: PendingTutorTool, result: TutorToolResult) => {
    void submitTutorToolResult(
      {
        project_id: pending.projectId,
        request_id: pending.requestId,
        user_message_id: pending.userMessageId,
        assistant_message_id: pending.assistantMessageId,
      },
      pending.callId,
      "run_code",
      result,
    ).catch((error: unknown) => {
      if (error instanceof ApiError && error.status === 401) {
        handleSessionExpired();
      }
    });
  }, [handleSessionExpired]);

  const completeExecution = useCallback((terminalResult: Extract<PythonWorkerResponse, { type: "terminal-result" }>) => {
    const attempt = executionAttemptRef.current;
    let message = terminalResult;
    const pendingAudioFailure = pendingLearnerAudioFailureRef.current;
    if (pendingAudioFailure !== null
      && learnerAudioPlaybackRef.current === pendingAudioFailure.token
      && pendingAudioFailure.token.commandId === learnerAudioCommandIdRef.current
      && pendingAudioFailure.token.workerGeneration === workerGenerationRef.current
      && attempt?.requestId === pendingAudioFailure.token.requestId
      && attempt.attemptId === pendingAudioFailure.token.attemptId) {
      pendingLearnerAudioFailureRef.current = null;
      if (message.status === "completed") {
        message = {
          ...message,
          status: "runtime-error",
          line: pendingAudioFailure.line,
          error: pendingAudioFailure.message,
        };
      }
    }
    activeRequestIdRef.current = null;
    if (message.status !== "completed") {
      learnerAudioPlaybackRef.current = null;
      pendingLearnerAudioFailureRef.current = null;
      learnerAudioRef.current?.stop();
    }
    clearSceneResources();
    setRuntimeState(message.status === "completed" ? "ready" : "failed");
    setTerminalState(message.status === "completed" ? "success" : message.status === "limit-error" || message.status === "syntax-error" ? "unsupported" : "exception");
    const shown = message.diagnostic ? formatDiagnostic(t, message.diagnostic) : message.error;
    setExecutionError(shown ?? null);
    if (message.status !== "completed") setOutputTab("console");
    if (message.line !== undefined) setHighlightLine(message.line);
    if (shown) appendTranscript(`${shown}\n`);
    setOutputTruncated(message.outputTruncated);
    if (message.outputTruncated) appendTranscript(t("outputWarning"));
    if (attempt === null || attempt.requestId !== message.requestId) {
      return;
    }

    const result: TerminalExecutionAttempt = {
      ...attempt,
      status: message.status,
      consoleText: executionConsoleRef.current,
      ...(message.line === undefined ? {} : { diagnosticLine: message.line }),
      ...(message.error === undefined ? {} : { diagnosticMessage: message.error }),
    };
    const preceding = precedingTerminalAttemptRef.current;
    const sameResult = preceding !== null
      && preceding.signature === result.signature
      && preceding.status === result.status
      && preceding.diagnosticLine === result.diagnosticLine
      && preceding.diagnosticMessage === result.diagnosticMessage
      && preceding.consoleText === result.consoleText;
    const previousSource = preceding !== null && preceding.projectId === result.projectId ? preceding.source : null;
    let codeChange = "";
    if (previousSource === null) {
      codeChange = `The full code at this run, with line numbers:\n${numberedSource(result.source, 1, sourceLines(result.source).length)}`;
    } else if (previousSource !== result.source) {
      if (sourceLines(previousSource).length > 500 || sourceLines(result.source).length > 500) {
        codeChange = `The full code at this run, with line numbers:\n${numberedSource(result.source, 1, sourceLines(result.source).length)}`;
      } else {
        const diff = unifiedDiff(previousSource, result.source);
        if (diff.length > 0) {
          codeChange = `The code changes since the previous run, as a diff:\n${diff}`;
        }
      }
    }
    if (codeChange.length > 8_000) {
      codeChange = `${codeChange.slice(0, 7_950)}\n(truncated)`;
    }
    precedingTerminalAttemptRef.current = result;
    lastExecutionResultRef.current = result;
    executionAttemptRef.current = null;

    if (result.origin === "learner" && !sameResult) {
      sendExecutionEvidence(result, codeChange);
    }
    const pendingTool = pendingTutorToolRef.current;
    if (result.origin === "tutor" && pendingTool !== null && pendingTool.callId.length > 0) {
      pendingTutorToolRef.current = null;
      const text = sameResult
        ? `RUN ${result.attemptId} — same result as RUN ${preceding?.attemptId ?? result.attemptId}; source unchanged`
        : executionResultText(result);
      submitPendingTutorToolResult(pendingTool, { type: "text", text });
    }
  }, [sendExecutionEvidence, submitPendingTutorToolResult, t]);

  const createWorker = useCallback(() => {
    workerRef.current?.terminate();
    learnerAudioPlaybackRef.current = null;
    pendingLearnerAudioFailureRef.current = null;
    learnerAudioRef.current?.stop();
    clearSceneResources();
    workerGenerationRef.current += 1;
    const generation = workerGenerationRef.current;
    activeRequestIdRef.current = null;
    setRuntimeState("loading");
    const worker = new Worker(new URL("../../workers/interpreter.worker.ts", import.meta.url), { type: "module" });
    worker.onmessage = (event: MessageEvent<PythonWorkerResponse>) => {
      if (workerGenerationRef.current !== generation) return;
      const message = event.data;
      if (message.type === "ready") {
        setRuntimeState("ready");
        return;
      }
      if (message.requestId !== activeRequestIdRef.current) return;
      if (message.type === "output") {
        appendExecutionOutput(message.text);
        setHighlightLine(message.line);
      } else if (message.type === "snapshot") {
        setVariables(message.variables);
        setVariableChanges(message.changes);
        setLatestVariableChanges((current) => mergeVariableChanges(current, message.changes));
        setHighlightLine(message.line);
      } else if (message.type === "input-request") {
        setVariables(message.variables);
        setVariableChanges(message.changes);
        setLatestVariableChanges((current) => mergeVariableChanges(current, message.changes));
        setHighlightLine(message.line);
        setInputPrompt(message.prompt);
        inputRunModeRef.current = message.mode;
        setInputValue("");
        setRuntimeState("waiting-input");
        setOutputTab("console");
        const pendingTool = pendingTutorToolRef.current;
        const attempt = executionAttemptRef.current;
        if (pendingTool !== null && attempt?.origin === "tutor" && pendingTool.callId.length > 0) {
          pendingTutorToolRef.current = null;
          submitPendingTutorToolResult(pendingTool, {
            type: "text",
            text: `RUN ${attempt.attemptId} — waiting_for_input\n\nPrompt:\n${message.prompt}\n\nConsole:\n${reduceConsoleText(executionConsoleRef.current)}`,
          });
        }
        window.setTimeout(() => inputRef.current?.focus(), 0);
          } else if (message.type === "graphics") {
          if (message.surfaceId !== "main") return;
           const loadSprite = (spriteCommand: Extract<GraphicsCommand, { type: "sprite-create" }>) => {
            const sceneGeneration = sceneGenerationRef.current;
            const requestId = message.requestId;
            void fetchAssetContent(spriteCommand.assetId).then(async (blob) => {
              const url = URL.createObjectURL(blob);
              if (sceneGeneration !== sceneGenerationRef.current || generation !== workerGenerationRef.current || activeRequestIdRef.current !== requestId) { URL.revokeObjectURL(url); return; }
              try {
                const image = new Image(); image.src = url; await image.decode();
                if (sceneGeneration !== sceneGenerationRef.current || generation !== workerGenerationRef.current || activeRequestIdRef.current !== requestId) { URL.revokeObjectURL(url); return; }
                 assetUrlsRef.current.set(spriteCommand.assetId, url); setAssetUrls(new Map(assetUrlsRef.current));
              } catch { URL.revokeObjectURL(url); if (sceneGeneration === sceneGenerationRef.current && activeRequestIdRef.current === requestId) { setExecutionError("Unable to load sprite image."); selectOutputTab("console"); } }
            }).catch(() => { if (sceneGeneration === sceneGenerationRef.current && activeRequestIdRef.current === requestId) { setExecutionError("Unable to fetch sprite asset."); selectOutputTab("console"); } });
          };
          let next: GraphicsCommand[] | null = null;
           for (const command of message.commands) {
             if (command.type === "sprite-create") {
               if (next === null) next = graphicsCommandsRef.current.slice();
               next.push(command);
               loadSprite(command);
               continue;
             }
             if (next === null) next = graphicsCommandsRef.current.slice();
             if (command.type === "clear") { next = [command]; clearSceneResources(); }
             else next.push(command);
          }
          if (next !== null) {
            graphicsCommandsRef.current = next;
            setGraphicsCommands(next);
          }
        if (message.commands.length > 0 && !firstGraphicsCommandRef.current) {
          firstGraphicsCommandRef.current = true;
          setOutputTab("graphics");
        }
        } else if (message.type === "audio-command") {
          pendingLearnerAudioFailureRef.current = null;
          learnerAudioPlaybackRef.current = null;
          learnerAudioCommandIdRef.current = message.commandId;
          learnerAudioRequestRef.current = message.requestId;
          const attempt = executionAttemptRef.current;
          if (attempt?.origin === "learner") {
            const playbackToken: LearnerAudioPlaybackToken = {
              workerGeneration: generation,
              requestId: message.requestId,
              commandId: message.commandId,
              projectId: attempt.projectId,
              attemptId: attempt.attemptId,
            };
            learnerAudioPlaybackRef.current = playbackToken;
            learnerAudioLineRef.current = message.line;
            learnerAudioRequestRef.current = message.requestId;
            void learnerAudioRef.current?.command(message.command, (failure) => {
              if (learnerAudioPlaybackRef.current !== playbackToken
                || workerGenerationRef.current !== playbackToken.workerGeneration
                || learnerAudioCommandIdRef.current !== playbackToken.commandId) return;
              const messageText = `Unable to play sound: ${failure}`;
              if (activeRequestIdRef.current === playbackToken.requestId
                && executionAttemptRef.current?.attemptId === playbackToken.attemptId) {
                pendingLearnerAudioFailureRef.current = { token: playbackToken, message: messageText, line: message.line };
                workerRef.current?.postMessage({ type: "audio-failure", requestId: playbackToken.requestId, commandId: playbackToken.commandId, message: messageText, line: message.line } satisfies PythonWorkerRequest);
                return;
              }
              const completed = lastExecutionResultRef.current;
              if (currentProjectIdRef.current !== playbackToken.projectId
                || completed === null
                || completed.requestId !== playbackToken.requestId
                || completed.attemptId !== playbackToken.attemptId
                || completed.projectId !== playbackToken.projectId
                || completed.origin !== "learner"
                || completed.status !== "completed"
                || learnerAudioCommandIdRef.current !== playbackToken.commandId) return;
              learnerAudioPlaybackRef.current = null;
              pendingLearnerAudioFailureRef.current = null;
              learnerAudioRef.current?.stop();
              setRuntimeState("failed");
              setTerminalState("exception");
              setExecutionError(messageText);
              setOutputTab("console");
              setHighlightLine(message.line);
              appendExecutionOutput(`${messageText}\n`);
              const failedResult: TerminalExecutionAttempt = {
                ...completed,
                status: "runtime-error",
                diagnosticLine: message.line,
                diagnosticMessage: messageText,
                consoleText: executionConsoleRef.current,
              };
              lastExecutionResultRef.current = failedResult;
              precedingTerminalAttemptRef.current = failedResult;
            });
          }
        } else if (message.type === "drag-registration") {
          setDragEligibleSpriteIds(message.spriteIds);
        } else if (message.type === "event-idle") {
          setEventIdle(true);
          setDragEligibleSpriteIds(message.dragSpriteIds);
          const pendingTool = pendingTutorToolRef.current;
          const attempt = executionAttemptRef.current;
          if (pendingTool !== null && attempt?.origin === "tutor" && pendingTool.callId.length > 0) {
            pendingTutorToolRef.current = null;
            submitPendingTutorToolResult(pendingTool, { type: "text", text: `RUN ${attempt.attemptId} — waiting_for_input\n\nProgram is waiting for a graphics interaction.` });
          }
        } else if (message.type === "paused") {
          setRuntimeState("paused");
      } else if (message.type === "terminal-result") {
        completeExecution(message);
      }
    };
    worker.onerror = () => {
      if (workerGenerationRef.current !== generation) return;
      activeRequestIdRef.current = null;
      learnerAudioPlaybackRef.current = null;
      pendingLearnerAudioFailureRef.current = null;
      learnerAudioRef.current?.stop();
      setRuntimeState("failed");
      setTerminalState("exception");
      setExecutionError(t("interpreterStopped"));
      setOutputTab("console");
    };
    workerRef.current = worker;
  }, [completeExecution, submitPendingTutorToolResult, t]);

  useEffect(() => {
    createWorker();
    return () => {
      workerRef.current?.terminate();
      workerRef.current = null;
      activeRequestIdRef.current = null;
      learnerAudioPlaybackRef.current = null;
      pendingLearnerAudioFailureRef.current = null;
      clearSceneResources();
      workerGenerationRef.current += 1;
    };
  }, [createWorker]);

  useEffect(() => {
    if (selectedProjectId === null) return;
    precedingTerminalAttemptRef.current = null;
    lastExecutionResultRef.current = null;
    clearExecutionView();
    createWorker();
  }, [createWorker, selectedProjectId]);

  const hasLoadedProject = projectState === "ready"
    && activeProject !== null
    && activeProject.id === selectedProjectId;
  const sourceIsDirty = hasLoadedProject && source !== savedSource;
  const goalsIsDirty = hasLoadedProject && goals !== savedGoals;
  const projectIsDirty = sourceIsDirty || goalsIsDirty;

  const saveProjectSnapshot = useCallback((projectId: number, snapshot: string): Promise<boolean> => {
    const operation = saveProjectFile(projectId, "main.py", snapshot)
      .then((file) => {
        if (currentProjectIdRef.current !== projectId || sourceRef.current !== snapshot) {
          return true;
        }
        setSavedSource(snapshot);
        setActiveProject((current) => current === null || current.id !== projectId
          ? current
          : {
              ...current,
              files: current.files.map((currentFile) => currentFile.path === file.path ? file : currentFile),
            });
        setOperationError("");
        return true;
      })
      .catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return false;
        }
        if (currentProjectIdRef.current === projectId && sourceRef.current === snapshot) {
          setOperationError("notSaved");
        }
        return false;
      });
    savePromiseRef.current = operation;
    void operation.finally(() => {
      if (savePromiseRef.current === operation) {
        savePromiseRef.current = null;
      }
    });
    return operation;
  }, [handleSessionExpired]);

  const saveGoalsSnapshot = useCallback((projectId: number, snapshot: string): Promise<boolean> => {
    const operation = saveProjectGoals(projectId, snapshot)
      .then((saved) => {
        if (currentProjectIdRef.current !== projectId || goalsRef.current !== snapshot) {
          return true;
        }
        savedGoalsRef.current = saved.goals;
        setSavedGoals(saved.goals);
        setActiveProject((current) => current === null || current.id !== projectId
          ? current
          : { ...current, goals: saved.goals, goals_read_only: saved.goals_read_only });
        setOperationError("");
        return true;
      })
      .catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return false;
        }
        if (currentProjectIdRef.current === projectId && goalsRef.current === snapshot) {
          setOperationError("notSaved");
        }
        return false;
      });
    goalsSavePromiseRef.current = operation;
    void operation.finally(() => {
      if (goalsSavePromiseRef.current === operation) {
        goalsSavePromiseRef.current = null;
      }
    });
    return operation;
  }, [handleSessionExpired]);

  const flushCodeSave = useCallback(async (): Promise<boolean> => {
    if (saveTimerRef.current !== null) {
      window.clearTimeout(saveTimerRef.current);
      saveTimerRef.current = null;
    }
    const pending = savePromiseRef.current;
    if (pending !== null) {
      const saved = await pending;
      if (!saved) {
        return false;
      }
      if (!hasLoadedProject || activeProject === null || sourceRef.current === savedSourceRef.current) {
        return true;
      }
      return saveProjectSnapshot(activeProject.id, sourceRef.current);
    }
    if (!hasLoadedProject || activeProject === null || sourceRef.current === savedSourceRef.current) {
      return true;
    }
    return saveProjectSnapshot(activeProject.id, sourceRef.current);
  }, [activeProject, hasLoadedProject, saveProjectSnapshot]);

  const flushPendingGoalsSave = useCallback(async (): Promise<boolean> => {
    if (goalsSaveTimerRef.current !== null) {
      window.clearTimeout(goalsSaveTimerRef.current);
      goalsSaveTimerRef.current = null;
    }
    const projectId = currentProjectIdRef.current;
    const pending = goalsSavePromiseRef.current;
    if (pending !== null && !(await pending)) {
      return false;
    }
    if (currentProjectIdRef.current !== projectId) {
      return false;
    }
    if (projectId === null || !hasLoadedProject || activeProject === null || activeProject.id !== projectId
      || activeProject.goals_read_only) {
      return true;
    }
    while (currentProjectIdRef.current === projectId) {
      if (goalsRef.current === savedGoalsRef.current) {
        return true;
      }
      const saved = await saveGoalsSnapshot(projectId, goalsRef.current);
      if (!saved) {
        return false;
      }
    }
    return false;
  }, [activeProject, hasLoadedProject, saveGoalsSnapshot]);

  const prepareProjectSwitch = useCallback(() => {
    cancelTutorResponse();
    clearAudio();
    learnerAudioPlaybackRef.current = null;
    pendingLearnerAudioFailureRef.current = null;
    learnerAudioRef.current?.stop();
    return flushCodeSave().then((saved) => saved ? flushPendingGoalsSave() : false);
  }, [cancelTutorResponse, clearAudio, flushCodeSave, flushPendingGoalsSave]);

  useEffect(() => {
    if (!hasLoadedProject || selectedProjectId === null || source === savedSource) {
      return;
    }
    if (saveTimerRef.current !== null) {
      window.clearTimeout(saveTimerRef.current);
    }
    const projectId = selectedProjectId;
    const snapshot = source;
    saveTimerRef.current = window.setTimeout(() => {
      saveTimerRef.current = null;
      void saveProjectSnapshot(projectId, snapshot);
    }, 500);
    return () => {
      if (saveTimerRef.current !== null) {
        window.clearTimeout(saveTimerRef.current);
        saveTimerRef.current = null;
      }
    };
  }, [hasLoadedProject, saveProjectSnapshot, savedSource, selectedProjectId, source]);

  useEffect(() => {
    if (!hasLoadedProject || selectedProjectId === null || activeProject?.goals_read_only || goals === savedGoals) {
      return;
    }
    if (goalsSaveTimerRef.current !== null) {
      window.clearTimeout(goalsSaveTimerRef.current);
    }
    const projectId = selectedProjectId;
    goalsSaveTimerRef.current = window.setTimeout(() => {
      goalsSaveTimerRef.current = null;
      const pending = goalsSavePromiseRef.current;
      void (pending === null ? Promise.resolve(true) : pending).then((saved) => {
        if (!saved || currentProjectIdRef.current !== projectId || activeProject?.goals_read_only
          || goalsRef.current === savedGoalsRef.current) {
          return;
        }
        return saveGoalsSnapshot(projectId, goalsRef.current);
      });
    }, 500);
    return () => {
      if (goalsSaveTimerRef.current !== null) {
        window.clearTimeout(goalsSaveTimerRef.current);
        goalsSaveTimerRef.current = null;
      }
    };
  }, [activeProject, goals, hasLoadedProject, saveGoalsSnapshot, savedGoals, selectedProjectId]);

  const handleEnterLessons = () => {
    if (mode === "lessons") {
      return;
    }
    if (runtimeState === "running" || runtimeState === "paused" || runtimeState === "waiting-input") {
      stopPython();
    }
    cancelTutorResponse();
    setSelectedLessonId(null);
    setSelectedLesson(null);
    setMode("lessons");
    setLessonsEntry((current) => current + 1);
  };

  const handleEnterAdmin = () => {
    if (user.role !== "admin") {
      return;
    }
    if (runtimeState === "running" || runtimeState === "paused" || runtimeState === "waiting-input") {
      stopPython();
    }
    cancelTutorResponse();
    setMode("admin");
  };

  const handleRetryLessons = () => {
    setLessonsEntry((current) => current + 1);
  };

  const handleSelectLesson = (id: string) => {
    if (id === selectedLessonId) {
      return;
    }
    setSelectedLessonId(id);
    setSelectedLesson(null);
  };

  const handleOpenLessonProject = () => {
    if (selectedLesson === null || selectedLesson.project_id === null) {
      return;
    }
     if (projectIsDirty && activeProject?.id !== selectedLesson.project_id
       && !window.confirm(t("discardChanges"))) {
      return;
    }

    setLessonError("");
    setOperationBusy(true);
    prepareProjectSwitch()
      .then((saved) => {
        if (!saved) {
           setLessonError("notSaved");
          return null;
        }
        return getProject(selectedLesson.project_id!);
      })
      .then((detail) => {
        if (detail === null) {
          return;
        }
        const mainFile = detail.files.find((file) => file.path === "main.py");
        const content = mainFile?.content ?? "";
        currentProjectIdRef.current = detail.id;
        goalsRef.current = detail.goals;
        savedGoalsRef.current = detail.goals;
        setSelectedProjectId(detail.id);
        setActiveProject(detail);
         updateSource(content);
        setSavedSource(content);
        setGoals(detail.goals);
        setSavedGoals(detail.goals);
        setChatMessages(contextMessagesToChat(detail.context.messages));
        window.localStorage.setItem(`ui.lastProjectId.${user.id}`, String(detail.id));
        setProjectState("ready");
        setMode("code");
      })
      .catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return;
        }
         setLessonError("openLessonProjectError");
      })
      .finally(() => {
        setOperationBusy(false);
      });
  };

  const handleStartLesson = () => {
    if (selectedLesson === null || selectedLesson.session_id !== null) {
      return;
    }
    if (projectIsDirty && !window.confirm(t("discardChanges"))) {
      return;
    }

    setLessonError("");
    setOperationBusy(true);
    prepareProjectSwitch()
      .then((saved) => {
        if (!saved) {
           setLessonError("notSaved");
          return null;
        }
        return startLesson(selectedLesson.id);
      })
      .then(async (detail) => {
        if (detail === null) {
          return;
        }
        const [summaries, projects] = await Promise.all([listLessons(), listProjects()]);
        const project = await getProject(detail.project_id!);
        const mainFile = project.files.find((file) => file.path === "main.py");
        const content = mainFile?.content ?? "";
        currentProjectIdRef.current = project.id;
        goalsRef.current = project.goals;
        savedGoalsRef.current = project.goals;
        setLessonSummaries(summaries);
        setProjectSummaries(projects);
        setSelectedLesson(detail);
        setSelectedProjectId(project.id);
        setActiveProject(project);
         updateSource(content);
        setSavedSource(content);
        setGoals(project.goals);
        setSavedGoals(project.goals);
        setChatMessages(contextMessagesToChat(project.context.messages));
        window.localStorage.setItem(`ui.lastProjectId.${user.id}`, String(project.id));
        setProjectState("ready");
        setMode("code");
        sendSessionOpening(project.id);
      })
      .catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return;
        }
         setLessonError("startLessonError");
      })
      .finally(() => {
        setOperationBusy(false);
      });
  };

  const handleResetLesson = () => {
    if (selectedLesson === null || selectedLesson.session_id === null) {
      return;
    }
    if (projectIsDirty && !window.confirm(t("discardChanges"))) {
      return;
    }
    if (!window.confirm(t("resetLessonConfirm"))) {
      return;
    }

    const oldProjectId = selectedLesson.project_id;
    setLessonError("");
    setOperationBusy(true);
    prepareProjectSwitch()
      .then((saved) => {
        if (!saved) {
           setLessonError("notSaved");
          return null;
        }
        return resetLesson(selectedLesson.id);
      })
      .then(async (detail) => {
        if (detail === null) {
          return;
        }
        setProjectSummaries((current) => oldProjectId === null
          ? current
          : current.filter((project) => project.id !== oldProjectId));
        const [summaries, projects] = await Promise.all([listLessons(), listProjects()]);
        const project = await getProject(detail.project_id!);
        const mainFile = project.files.find((file) => file.path === "main.py");
        const content = mainFile?.content ?? "";
        currentProjectIdRef.current = project.id;
        goalsRef.current = project.goals;
        savedGoalsRef.current = project.goals;
        setLessonSummaries(summaries);
        setProjectSummaries(projects);
        setSelectedLesson(detail);
        setSelectedProjectId(project.id);
        setActiveProject(project);
         updateSource(content);
        setSavedSource(content);
        setGoals(project.goals);
        setSavedGoals(project.goals);
        setChatMessages(contextMessagesToChat(project.context.messages));
        window.localStorage.setItem(`ui.lastProjectId.${user.id}`, String(project.id));
        clearExecutionView();
        setProjectState("ready");
        setMode("code");
        sendSessionOpening(project.id);
      })
      .catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return;
        }
         setLessonError("resetLessonError");
      })
      .finally(() => {
        setOperationBusy(false);
      });
  };

  const handleProjectSelection = (event: ChangeEvent<HTMLSelectElement>) => {
    const projectId = Number(event.target.value);
    if (!Number.isFinite(projectId) || projectId === selectedProjectId) {
      return;
    }
    if (projectIsDirty && !window.confirm(t("discardChanges"))) {
      return;
    }
    setOperationBusy(true);
    void prepareProjectSwitch().then((saved) => {
      if (!saved) {
        setOperationBusy(false);
         setOperationError("notSaved");
        return;
      }
      setOperationBusy(false);
      setSelectedProjectId(projectId);
    });
  };

  const handleNewProject = () => {
    const name = window.prompt(t("projectName"));
    if (name === null) {
      return;
    }
    setOperationError("");
    setOperationBusy(true);
    prepareProjectSwitch()
      .then((saved) => {
        if (!saved) {
           setOperationError("notSaved");
          return null;
        }
        return createProject(name);
      })
      .then((detail) => {
        if (detail === null) {
          return;
        }
        const mainFile = detail.files.find((file) => file.path === "main.py");
        const content = mainFile?.content ?? "";
        currentProjectIdRef.current = detail.id;
        goalsRef.current = detail.goals;
        savedGoalsRef.current = detail.goals;
        const summary: ProjectSummary = {
          id: detail.id,
          name: detail.name,
          created_at: detail.created_at,
          updated_at: detail.updated_at,
        };
        setProjectSummaries((current) => [summary, ...current.filter((project) => project.id !== detail.id)]);
        setSelectedProjectId(detail.id);
        setActiveProject(detail);
         updateSource(content);
        setSavedSource(content);
        setGoals(detail.goals);
        setSavedGoals(detail.goals);
        setChatMessages(contextMessagesToChat(detail.context.messages));
        window.localStorage.setItem(`ui.lastProjectId.${user.id}`, String(detail.id));
        setProjectState("ready");
        sendSessionOpening(detail.id);
      })
      .catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return;
        }
        setOperationError(PROJECT_ERROR);
      })
      .finally(() => {
        setOperationBusy(false);
      });
  };

  const handleRenameProject = () => {
    if (!hasLoadedProject || activeProject === null) {
      return;
    }
    const name = window.prompt(t("projectName"), activeProject.name);
    if (name === null) {
      return;
    }
    setOperationError("");
    setOperationBusy(true);
    renameProject(activeProject.id, name)
      .then((detail) => {
        setActiveProject(detail);
        setProjectSummaries((current) => current.map((project) => project.id === detail.id
          ? {
              id: detail.id,
              name: detail.name,
              created_at: detail.created_at,
              updated_at: detail.updated_at,
            }
          : project));
      })
      .catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return;
        }
        setOperationError(PROJECT_ERROR);
      })
      .finally(() => {
        setOperationBusy(false);
      });
  };

  const handleArchiveProject = () => {
    if (!hasLoadedProject || activeProject === null) {
      return;
    }
    const projectId = activeProject.id;
    setOperationError("");
    setOperationBusy(true);
    prepareProjectSwitch()
      .then((saved) => {
        if (!saved) {
          setOperationError("notSaved");
          return null;
        }
        return archiveProject(projectId).then(() => true);
      })
      .then((archived) => {
        if (archived === null) {
          return;
        }
        const remaining = projectSummaries.filter((project) => project.id !== projectId);
        setProjectSummaries(remaining);
        currentProjectIdRef.current = null;
        setSelectedProjectId(remaining[0]?.id ?? null);
        setActiveProject(null);
         updateSource("");
        setSavedSource("");
        sourceRef.current = "";
        setGoals("");
        setSavedGoals("");
        goalsRef.current = "";
        savedGoalsRef.current = "";
        setChatMessages([]);
        clearExecutionView();
        if (remaining.length === 0) {
          setProjectState("ready");
        }
      })
      .catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 401) {
          handleSessionExpired();
          return;
        }
        setOperationError(PROJECT_ERROR);
      })
      .finally(() => setOperationBusy(false));
  };

  const handleWorkspaceLogout = () => {
    if (projectIsDirty && !window.confirm(t("discardChanges"))) {
      return;
    }
    cancelTutorResponse();
    onLogout();
  };

  const submitToolCallResult = (event: Extract<TutorChatEvent, { type: "tool_call" }>, result: TutorToolResult) => {
    void submitTutorToolResult(
      {
        project_id: event.project_id,
        request_id: event.request_id,
        user_message_id: event.user_message_id,
        assistant_message_id: event.assistant_message_id,
      },
      event.call_id,
      event.name,
      result,
    ).catch((error: unknown) => {
      if (error instanceof ApiError && error.status === 401) {
        handleSessionExpired();
      }
    });
  };

  const handleTutorEvent: TutorEventHandler = (event, projectId, requestId, userMessageId, assistantMessageId) => {
    const activeRequest = activeChatRequestRef.current;
    if (activeRequest === null
      || activeRequest.requestId !== requestId
      || currentProjectIdRef.current !== projectId
      || !isTutorEventForRequest(event, projectId, requestId, userMessageId, assistantMessageId)) {
      return;
    }

    if (event.type === "phase") {
      setChatPhase(event.phase === "queued" ? "waiting" : "replying");
      return;
    }
    if (event.type === "text_delta") {
      setChatPhase("replying");
      setChatMessages((current) => current.map((message) => message.id === assistantMessageId
        && message.role === "assistant"
        && message.outcome === "pending"
        ? { ...message, text: message.text + event.delta }
        : message));
      return;
    }

    if (event.type === "tool_call") {
      const toolArguments = decodeToolArguments(event.arguments);
      if (event.name === "read_code") {
        const lineStart = toolArguments?.line_start;
        const lineEnd = toolArguments?.line_end;
        const lines = sourceLines(sourceRef.current);
        const startLine = lineStart === undefined ? 1 : lineStart as number;
        const returnedEnd = lineEnd === undefined ? lines.length : Math.min(lineEnd as number, lines.length);
        if (toolArguments === null
          || (lineStart !== undefined && (typeof lineStart !== "number" || !Number.isSafeInteger(lineStart) || lineStart < 1))
          || (lineEnd !== undefined && (typeof lineEnd !== "number" || !Number.isSafeInteger(lineEnd) || lineEnd < 1))
          || (lineStart !== undefined && lineEnd !== undefined && (lineEnd as number) < (lineStart as number))
          || (lineStart !== undefined && (lineStart as number) > lines.length)) {
          submitToolCallResult(event, { type: "text", text: "Rejected read_code: invalid line range." });
          return;
        }
        submitToolCallResult(event, {
          type: "text",
          text: `Source revision: ${sourceRevisionRef.current}\nLines ${startLine}–${returnedEnd} of ${lines.length}\n\n${numberedSource(sourceRef.current, startLine, returnedEnd)}`,
        });
        return;
      }

      if (event.name === "read_graphics") {
        const analysisRequest = toolArguments?.analysis_request;
        if (toolArguments === null || typeof analysisRequest !== "string" || analysisRequest.trim().length === 0) {
          submitToolCallResult(event, { type: "text", text: "Rejected read_graphics: analysis_request must be nonempty." });
          return;
        }
        const png = exportGraphicsPng(graphicsCommandsRef.current);
        submitToolCallResult(event, png === null
          ? { type: "text", text: "No graphics commands were executed; the retained graphics scene is empty." }
          : { type: "png", base64: png });
        return;
      }

      if (event.name === "run_code") {
        if (toolArguments === null || Object.keys(toolArguments).length !== 0) {
          submitToolCallResult(event, { type: "text", text: "Rejected run_code: invalid arguments." });
          return;
        }
        const pendingTool: PendingTutorTool = {
          callId: event.call_id,
          projectId,
          requestId,
          userMessageId,
          assistantMessageId,
        };
        pendingTutorToolRef.current = {
          ...pendingTool,
        };
        prepareNewPython("run", "tutor", () => {
          if (pendingTutorToolRef.current === pendingTool) {
            pendingTutorToolRef.current = null;
            submitToolCallResult(event, { type: "text", text: "Tutor could not run the current source." });
          }
        });
        return;
      }

      if (event.name === "propose_code_edit") {
        const expectedRevision = toolArguments?.expected_revision;
        const startLine = toolArguments?.start_line;
        const endLine = toolArguments?.end_line;
        const oldText = toolArguments?.old_text;
        const newText = toolArguments?.new_text;
        const explanation = toolArguments?.explanation;
        const lines = sourceLines(sourceRef.current);
        if (typeof expectedRevision !== "number" || !Number.isSafeInteger(expectedRevision)
          || typeof startLine !== "number" || !Number.isSafeInteger(startLine)
          || typeof endLine !== "number" || !Number.isSafeInteger(endLine)
          || typeof oldText !== "string" || typeof newText !== "string" || typeof explanation !== "string"
          || expectedRevision !== sourceRevisionRef.current
          || startLine < 1 || endLine < startLine || endLine > lines.length
          || (toolArguments?.file !== undefined && toolArguments.file !== "main.py")
          || stagedProposal !== null
          || sourceSelection(sourceRef.current, startLine, endLine) !== oldText) {
          submitToolCallResult(event, { type: "text", text: "Rejected propose_code_edit: the proposal is stale, malformed, out of range, overlapping, or does not match main.py." });
          return;
        }
        setStagedProposal({
          expectedRevision,
          startLine,
          endLine,
          oldText,
          newText,
          explanation,
        });
        submitToolCallResult(event, { type: "text", text: "Proposal staged for learner approval." });
        return;
      }

      submitToolCallResult(event, { type: "text", text: "Rejected tutor tool: unsupported tool." });
      return;
    }

    if (event.type === "lesson_completed") {
      setCelebration({ outcome: event.outcome });
      if (event.outcome === "success") {
        playVictoryFanfare();
      }
      return;
    }

    activeChatRequestRef.current = null;
    setChatPhase("idle");
    if (event.outcome === "failed") {
      setStagedProposal(null);
      pendingTutorToolRef.current = null;
    }
    setChatMessages((current) => current.map((message) => message.id === assistantMessageId
      && message.role === "assistant"
      && message.outcome === "pending"
      ? {
          ...message,
          outcome: event.outcome,
           ...(event.outcome === "failed" ? { failureKey: tutorFailureKey(event.error ?? "") } : {}),
           speech_available: event.speech_available,
         }
       : message));
    if (event.outcome === "completed" && event.speech_available && soundOnRef.current) {
      playTutorSpeech(event.project_id, assistantMessageId);
    }
  };

  tutorEventHandlerRef.current = handleTutorEvent;

  const rejectStagedProposal = () => {
    setStagedProposal(null);
  };

  const explainStagedProposal = () => {
    if (proposalExplanationRef.current !== null) {
      proposalExplanationRef.current.open = true;
    }
  };

  const acceptStagedProposal = () => {
    const proposal = stagedProposal;
    const editor = editorRef.current;
    const model = editor?.getModel();
    if (proposal === null || editor === null || model === null || model === undefined
      || sourceRevisionRef.current !== proposal.expectedRevision
      || sourceSelection(sourceRef.current, proposal.startLine, proposal.endLine) !== proposal.oldText
      || model.getLineCount() < proposal.endLine) {
      setStagedProposal(null);
      return;
    }

    editor.pushUndoStop();
    editor.executeEdits("tutor-proposal", [{
      range: new monaco.Range(proposal.startLine, 1, proposal.endLine, model.getLineMaxColumn(proposal.endLine)),
      text: proposal.newText,
    }]);
    editor.pushUndoStop();
    setStagedProposal(null);
  };

  const submitTutorQuestion = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const initialTrimmed = chatInputRef.current.trim();
    const projectId = currentProjectIdRef.current;
    if (initialTrimmed.length === 0 || projectId === null || activeChatRequestRef.current !== null || tutorPreparationRef.current) {
      return;
    }
    if (soundOnRef.current) {
      unlockTutorAudio();
    }
    tutorPreparationRef.current = true;
    try {
      if (!await flushPendingGoalsSave()
        || currentProjectIdRef.current !== projectId
        || chatInputRef.current.trim().length === 0
        || activeChatRequestRef.current !== null
        || chatPhaseRef.current !== "idle") {
        return;
      }
      tutorPreparationRef.current = false;
    } finally {
      if (tutorPreparationRef.current) {
        tutorPreparationRef.current = false;
      }
    }
    const trimmed = chatInputRef.current.trim();
    const requestId = crypto.randomUUID();
    const userMessageId = crypto.randomUUID();
    const assistantId = crypto.randomUUID();
    const request: TutorChatRequest = {
      project_id: projectId,
      request_id: requestId,
      user_message_id: userMessageId,
      assistant_message_id: assistantId,
      text: trimmed,
    };
    const controller = new AbortController();
    activeChatRequestRef.current = { requestId, controller };
    setChatMessages((current) => [
      ...current,
      { id: userMessageId, role: "user", text: trimmed },
       { id: assistantId, role: "assistant", text: "", outcome: "pending", speech_available: false },
    ]);
    setChatInput("");
    setChatPhase("waiting");

    void streamTutorChat(request, controller.signal, (event) => {
      handleTutorEvent(event, projectId, requestId, userMessageId, assistantId);
    }).catch((error: unknown) => {
      if (isAbortError(error, controller.signal)) {
        if (activeChatRequestRef.current?.requestId === requestId) {
          activeChatRequestRef.current = null;
          setChatPhase("idle");
        }
        return;
      }
      if (activeChatRequestRef.current?.requestId !== requestId) {
        return;
      }
      if (error instanceof ApiError && error.status === 401) {
        setStagedProposal(null);
        pendingTutorToolRef.current = null;
        handleSessionExpired();
        return;
      }
      activeChatRequestRef.current = null;
      setChatPhase("idle");
      setStagedProposal(null);
      pendingTutorToolRef.current = null;
      setChatMessages((current) => current.map((message) => message.id === assistantId
        && message.role === "assistant"
        && message.outcome === "pending"
         ? { ...message, outcome: "failed", failureKey: tutorFailureKey(error) }
        : message));
    });
  };

  const handleTutorQuestionKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key !== "Enter" || event.shiftKey) {
      return;
    }
    event.preventDefault();
    if (activeChatRequestRef.current !== null) {
      return;
    }
    event.currentTarget.form?.requestSubmit();
  };

  const toggleSound = () => {
    const next = !soundOn;
    soundOnRef.current = next;
    setSoundOn(next);
    if (!next) {
      clearAudio();
    }
    void saveSoundPreferences(next).catch((error: unknown) => {
      if (error instanceof ApiError && error.status === 401) handleSessionExpired();
    });
  };

  function clearExecutionView() {
    learnerAudioPlaybackRef.current = null;
    pendingLearnerAudioFailureRef.current = null;
    learnerAudioRef.current?.stop();
    replaceTranscript("");
    executionConsoleRef.current = "";
    setVariables([]);
    setVariableChanges([]);
    setLatestVariableChanges({});
    setExecutionError(null);
    setOutputTruncated(false);
    setTerminalState("idle");
    setInputPrompt("");
    setInputValue("");
    setHighlightLine(null);
    setLowerTab("variables");
    setOutputTab("console");
    graphicsCommandsRef.current = [];
    setGraphicsCommands([]);
    setOutOfViewSpritePaths([]);
    clearSceneResources();
    firstGraphicsCommandRef.current = false;
    highlightRef.current?.clear();
  }

  const postExecutionRequest = (request: PythonWorkerRequest) => {
    workerRef.current?.postMessage(request);
  };

  const beginPython = (mode: "run" | "step", origin: "learner" | "tutor" = "learner") => {
    if (!hasLoadedProject || activeProject === null || workerRef.current === null) return;
    const sourceSnapshot = source;
    const requestId = nextRequestIdRef.current + 1;
    nextRequestIdRef.current = requestId;
    const attemptId = crypto.randomUUID();
    executionAttemptRef.current = {
      attemptId,
      requestId,
      projectId: activeProject.id,
      source: sourceSnapshot,
      sourceRevision: sourceRevisionRef.current,
      inputValues: [],
      origin,
      signature: JSON.stringify([sourceSnapshot, []]),
    };
    setRuntimeState(mode === "run" ? "running" : "paused");
    activeRequestIdRef.current = requestId;
    postExecutionRequest({ type: "start-run", requestId, source: sourceSnapshot, mode, assets: globalAssets.map(({ id, path, media_type }) => ({ id, path, media_type })) });
  };

  const prepareNewPython = (
    mode: "run" | "step",
    origin: "learner" | "tutor" = "learner",
    onFailure?: () => void,
  ) => {
    if (!hasLoadedProject || activeProject === null || workerRef.current === null) {
      onFailure?.();
      return;
    }
    learnerAudioPlaybackRef.current = null;
    pendingLearnerAudioFailureRef.current = null;
    learnerAudioRef.current?.stop();
    if (origin === "learner") learnerAudioRef.current?.unlock();
    const projectId = activeProject.id;
    const sourceSnapshot = source;
    setRuntimeState("loading");
    void saveProjectSnapshot(projectId, sourceSnapshot).then((saved) => {
        if (!saved || currentProjectIdRef.current !== projectId || workerRef.current === null) {
          onFailure?.();
          return;
        }
        clearExecutionView();
          if (mode === "run") replaceTranscript(origin === "tutor" ? t("tutorRunStarted") : t("programStarted"));
          beginPython(mode, origin);
    });
  };

  const runPython = () => {
    if (runtimeState === "paused") {
      if (activeRequestIdRef.current !== null) {
        setRuntimeState("running");
        setEventIdle(false);
        const playbackToken = learnerAudioPlaybackRef.current;
        void learnerAudioRef.current?.resume((failure) => {
          const audioRequestId = learnerAudioRequestRef.current;
          const commandId = learnerAudioCommandIdRef.current;
          if (playbackToken !== null && learnerAudioPlaybackRef.current === playbackToken
            && commandId !== null && commandId === playbackToken.commandId && audioRequestId === activeRequestIdRef.current
            && audioRequestId === playbackToken.requestId) {
            const message = `Unable to resume sound: ${failure}`;
            pendingLearnerAudioFailureRef.current = { token: playbackToken, message, line: learnerAudioLineRef.current };
            workerRef.current?.postMessage({ type: "audio-failure", requestId: audioRequestId, commandId, message, line: learnerAudioLineRef.current } satisfies PythonWorkerRequest);
          }
        });
        postExecutionRequest({ type: "resume-run", requestId: activeRequestIdRef.current });
      }
      return;
    }
    if (runtimeState === "ready" || runtimeState === "failed") prepareNewPython("run");
  };

  const stepPython = () => {
    if (runtimeState === "paused" && activeRequestIdRef.current !== null) {
      setRuntimeState("paused");
      postExecutionRequest({ type: "step", requestId: activeRequestIdRef.current });
    } else if (runtimeState === "ready" || runtimeState === "failed") {
      prepareNewPython("step");
    }
  };

  const pausePython = () => {
    if (runtimeState !== "running" || activeRequestIdRef.current === null) return;
    postExecutionRequest({ type: "pause", requestId: activeRequestIdRef.current });
    learnerAudioRef.current?.pause();
  };

  const stopPython = () => {
    if (runtimeState !== "running" && runtimeState !== "paused" && runtimeState !== "waiting-input") return;
    setTerminalState("cancelled");
    learnerAudioRef.current?.stop();
    setExecutionError(t("runStopped"));
    appendTranscript(t("runStopped"));
    setInputPrompt("");
    setInputValue("");
    activeRequestIdRef.current = null;
    postExecutionRequest({ type: "clear-keys", requestId: activeRequestIdRef.current ?? -1 });
    createWorker();
  };

  const keyName = (code: string): string | null => code === "ArrowLeft" ? "left" : code === "ArrowRight" ? "right" : code === "ArrowUp" ? "up" : code === "ArrowDown" ? "down" : code === "Space" ? "space" : code === "Enter" ? "enter" : code === "Escape" ? "escape" : /^Key[A-Z]$/.test(code) ? code.slice(3).toLowerCase() : /^Digit[0-9]$/.test(code) ? code.slice(5) : null;
  const graphicsKeyDown = (event: KeyboardEvent<HTMLCanvasElement>) => {
    if (outputTab !== "graphics" || activeRequestIdRef.current === null || !["running", "paused", "waiting-input"].includes(runtimeState)) return;
    const name = keyName(event.code); if (!name) return; if (!pressedKeysRef.current.has(name)) { pressedKeysRef.current.add(name); postExecutionRequest({ type: "keys", requestId: activeRequestIdRef.current, keys: [...pressedKeysRef.current] }); }
    if (["left", "right", "up", "down", "space"].includes(name)) event.preventDefault();
  };
  const graphicsKeyUp = (event: KeyboardEvent<HTMLCanvasElement>) => { const name = keyName(event.code); if (!name || activeRequestIdRef.current === null) return; pressedKeysRef.current.delete(name); postExecutionRequest({ type: "keys", requestId: activeRequestIdRef.current, keys: [...pressedKeysRef.current] }); };
  const clearFocusedGraphicsState = () => {
    setInteractionCancelVersion((value) => value + 1);
    pressedKeysRef.current.clear();
    if (activeRequestIdRef.current !== null) postExecutionRequest({ type: "clear-keys", requestId: activeRequestIdRef.current });
  };
  const sendPointerInteraction = (event: LearnerPointerEvent) => {
    const requestId = activeRequestIdRef.current;
    if (requestId === null || (runtimeState !== "running" && !(runtimeState === "paused" && eventIdle))) return;
    learnerAudioRef.current?.unlock();
    postExecutionRequest({ type: "pointer", requestId, event });
  };
  const selectOutputTab = (tab: "console" | "graphics") => {
    if (tab === "console" && outputTab === "graphics") clearFocusedGraphicsState();
    setOutputTab(tab);
  };

  useEffect(() => {
    const clearOnVisibilityLoss = () => { if (document.visibilityState !== "visible") clearFocusedGraphicsState(); };
    const clearOnWindowBlur = () => clearFocusedGraphicsState();
    document.addEventListener("visibilitychange", clearOnVisibilityLoss);
    window.addEventListener("blur", clearOnWindowBlur);
    return () => { document.removeEventListener("visibilitychange", clearOnVisibilityLoss); window.removeEventListener("blur", clearOnWindowBlur); };
  }, [outputTab]);

  const submitInput = () => {
    if (runtimeState !== "waiting-input" || activeRequestIdRef.current === null) return;
    const text = inputValue;
    executionConsoleRef.current += `${inputPrompt}${text}\n`;
    appendTranscript(`${inputPrompt}${text}\n`);
    setInputValue("");
    setInputPrompt("");
    setRuntimeState(inputRunModeRef.current === "run" ? "running" : "paused");
    const attempt = executionAttemptRef.current;
    if (attempt !== null) {
      const inputValues = [...attempt.inputValues, text];
      executionAttemptRef.current = { ...attempt, inputValues, signature: JSON.stringify([attempt.source, inputValues]) };
    }
    postExecutionRequest({ type: "input", requestId: activeRequestIdRef.current, text });
  };

  const renderedConsoleValue = transcript + inputPrompt + inputValue;

  const handleInputChange = (event: ChangeEvent<HTMLTextAreaElement>) => {
    if (runtimeState !== "waiting-input") {
      event.currentTarget.value = renderedConsoleValue;
      return;
    }
    const prefix = transcript + inputPrompt;
    const proposedValue = event.currentTarget.value;
    const proposedInput = proposedValue.startsWith(prefix) ? proposedValue.slice(prefix.length) : null;
    if (proposedInput === null || proposedInput.includes("\r") || proposedInput.includes("\n")) {
      event.currentTarget.value = renderedConsoleValue;
      return;
    }
    setInputValue(proposedInput);
  };

  const handleInputKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (runtimeState !== "waiting-input"
      || event.key !== "Enter"
      || event.altKey
      || event.ctrlKey
      || event.metaKey
      || event.shiftKey) {
      return;
    }
    event.preventDefault();
    submitInput();
  };

  const runLocked = runtimeState === "running" || runtimeState === "waiting-input";

  const handleMainPointerDown = (event: PointerEvent<HTMLDivElement>) => {
    event.currentTarget.setPointerCapture(event.pointerId);
  };

  const handleMainPointerMove = (event: PointerEvent<HTMLDivElement>) => {
    if (!event.currentTarget.hasPointerCapture(event.pointerId) || !mainSplitRef.current) {
      return;
    }

    const bounds = mainSplitRef.current.getBoundingClientRect();
    const ratio = (event.clientX - bounds.left) / bounds.width;
    setMainRatio(Math.min(MAX_RATIO, Math.max(MIN_RATIO, ratio)));
  };

  const handleRightPointerDown = (event: PointerEvent<HTMLDivElement>) => {
    event.currentTarget.setPointerCapture(event.pointerId);
  };

  const handleRightPointerMove = (event: PointerEvent<HTMLDivElement>) => {
    if (!event.currentTarget.hasPointerCapture(event.pointerId) || !rightSplitRef.current) {
      return;
    }

    const bounds = rightSplitRef.current.getBoundingClientRect();
    const ratio = (event.clientY - bounds.top) / bounds.height;
    setRightRatio(Math.min(MAX_RATIO, Math.max(MIN_RATIO, ratio)));
  };

  const releasePointer = (event: PointerEvent<HTMLDivElement>) => {
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId);
    }
  };

  const handleMainKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") {
      return;
    }

    event.preventDefault();
    const change = event.key === "ArrowRight" ? 0.02 : -0.02;
    setMainRatio((current) => Math.min(MAX_RATIO, Math.max(MIN_RATIO, current + change)));
  };

  const handleRightKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key !== "ArrowUp" && event.key !== "ArrowDown") {
      return;
    }

    event.preventDefault();
    const change = event.key === "ArrowDown" ? 0.02 : -0.02;
    setRightRatio((current) => Math.min(MAX_RATIO, Math.max(MIN_RATIO, current + change)));
  };

  const handleAssetPointerDown = (event: PointerEvent<HTMLDivElement>) => {
    event.currentTarget.setPointerCapture(event.pointerId);
  };

  const handleAssetPointerMove = (event: PointerEvent<HTMLDivElement>) => {
    if (!event.currentTarget.hasPointerCapture(event.pointerId) || !assetSplitRef.current) {
      return;
    }
    const bounds = assetSplitRef.current.getBoundingClientRect();
    const ratio = (event.clientY - bounds.top) / bounds.height;
    setAssetRatio(Math.min(MAX_ASSET_RATIO, Math.max(MIN_ASSET_RATIO, 1 - ratio)));
  };

  const handleAssetKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key !== "ArrowUp" && event.key !== "ArrowDown") {
      return;
    }
    event.preventDefault();
    const change = event.key === "ArrowUp" ? 0.02 : -0.02;
    setAssetRatio((current) => Math.min(MAX_ASSET_RATIO, Math.max(MIN_ASSET_RATIO, current + change)));
  };

  const setAssetFailure = (error: unknown, fallback: MessageKey) => {
    if (error instanceof ApiError && error.status === 401) {
      handleSessionExpired();
      return;
    }
    setAssetError(fallback);
  };

  const handleGlobalUpload = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (file === undefined || runLocked) {
      return;
    }
    const requestId = assetRequestIdRef.current + 1;
    assetRequestIdRef.current = requestId;
    globalAssetLoadRequestRef.current += 1;
    setAssetError("");
    uploadAsset(file)
      .then(() => listAssets())
      .then((assets) => {
        if (assetRequestIdRef.current === requestId && sessionUserIdRef.current === user.id) {
          setGlobalAssets(assets);
        }
      })
      .catch((error: unknown) => setAssetFailure(error, "assetUploadError"));
  };

  const handleDeleteGlobal = (asset: AssetSummary) => {
    if (runLocked || !window.confirm(t("deletePath", { path: asset.path }))) {
      return;
    }
    setAssetError("");
    const requestId = assetRequestIdRef.current + 1;
    assetRequestIdRef.current = requestId;
    globalAssetLoadRequestRef.current += 1;
    deleteAsset(asset.id)
      .then(() => listAssets())
      .then((assets) => {
        if (assetRequestIdRef.current === requestId && sessionUserIdRef.current === user.id) {
          setGlobalAssets(assets);
        }
      })
      .catch((error: unknown) => setAssetFailure(error, "assetDeleteError"));
  };

  const executeAssetInsertion = (path: string, position: monaco.Position, model: monaco.editor.ITextModel) => {
    const literal = JSON.stringify(path);
    const offset = model.getOffsetAt(position);
    const range = new monaco.Range(position.lineNumber, position.column, position.lineNumber, position.column);
    const editor = editorRef.current;
    if (editor === null || editor.getModel() !== model) {
      return;
    }
    editor.pushUndoStop();
    editor.executeEdits("asset-drop", [{ range, text: literal }]);
    editor.pushUndoStop();
    editor.setPosition(model.getPositionAt(offset + literal.length));
    editor.focus();
  };

  const insertAssetPath = (data: AssetDragData, position: monaco.Position, model: monaco.editor.ITextModel) => {
    executeAssetInsertion(`assets/${data.path}`, position, model);
  };

  const handleAssetDragStart = (data: AssetDragData, event: DragEvent<HTMLDivElement>) => {
    if (runLocked || currentProjectIdRef.current === null) {
      event.preventDefault();
      return;
    }
    event.dataTransfer.effectAllowed = "copy";
    event.dataTransfer.setData("application/x-tutor-asset", JSON.stringify(data));
  };

  const handleEditorDragOver = (event: DragEvent<HTMLDivElement>) => {
    if (runLocked || currentProjectIdRef.current === null
      || !event.dataTransfer.types.includes("application/x-tutor-asset")) {
      return;
    }
    event.preventDefault();
    event.dataTransfer.dropEffect = "copy";
  };

  const handleEditorDrop = (event: DragEvent<HTMLDivElement>) => {
    if (runLocked || currentProjectIdRef.current === null
      || !event.dataTransfer.types.includes("application/x-tutor-asset")) {
      return;
    }
    event.preventDefault();
    const editor = editorRef.current;
    if (editor === null) {
      return;
    }
    const model = editor.getModel();
    const target = editor.getTargetAtClientPoint(event.clientX, event.clientY);
    const targetPosition = target?.position;
    const projectId = currentProjectIdRef.current;
    const value = event.dataTransfer.getData("application/x-tutor-asset");
    if (model === null || targetPosition === null || targetPosition === undefined || projectId === null || value.length === 0) {
      return;
    }
    let data: AssetDragData;
    try {
      data = JSON.parse(value) as AssetDragData;
    } catch {
      return;
    }
    if ((data.kind !== "project" && data.kind !== "global") || typeof data.assetId !== "string" || typeof data.path !== "string") {
      return;
    }
    insertAssetPath(data, targetPosition, model);
  };

  const handleInsertAsset = (data: AssetDragData) => {
    const editor = editorRef.current;
    const projectId = currentProjectIdRef.current;
    if (runLocked || editor === null || projectId === null) {
      return;
    }
    const model = editor.getModel();
    const position = editor.getPosition();
    if (model === null || position === null) {
      return;
    }
    insertAssetPath(data, position, model);
  };

  const chatRequestActive = activeChatRequestRef.current !== null;
  const chatControlLabel = chatRequestActive ? t("stopTutorResponse") : t("sendQuestion");
  const activeProjectReady = hasLoadedProject && currentProjectIdRef.current !== null;
  const noProjectGate = projectState === "ready" && projectSummaries.length === 0;

  return (
    <main className="app-shell">
        {celebration !== null && (
          <div className="celebration-overlay" role="dialog" aria-modal="true">
            <div className="celebration-card">
              <div className="celebration-icon" aria-hidden="true">✓</div>
              <h2 className="celebration-title">{t("lessonCompletedTitle")}</h2>
              <p className="celebration-text">
                {t(celebration.outcome === "success" ? "lessonCompletedSuccess" : "lessonCompletedPartial")}
              </p>
              <button type="button" onClick={() => setCelebration(null)}>
                {t("lessonCompletedContinue")}
              </button>
            </div>
          </div>
        )}
        {mode === "admin" ? (
          <>
            <WorkspaceHeader
              mode={mode}
              user={user}
              logoutBusy={logoutBusy}
              logoutError={logoutError}
              languageBusy={languageBusy}
              languageError={languageError}
              onLanguage={onLanguage}
              availableLanguages={availableLanguages}
              t={t}
              onCode={() => setMode("code")}
              onLessons={handleEnterLessons}
              onAdmin={handleEnterAdmin}
              onLogout={handleWorkspaceLogout}
            />
            <AdminDashboard user={user} t={t} />
          </>
        ) : mode === "lessons" ? (
          <>
            <WorkspaceHeader
              mode={mode}
              user={user}
              logoutBusy={logoutBusy}
              logoutError={logoutError}
              languageBusy={languageBusy}
              languageError={languageError}
              onLanguage={onLanguage}
               availableLanguages={availableLanguages}
              t={t}
              onCode={() => setMode("code")}
              onLessons={handleEnterLessons}
              onAdmin={handleEnterAdmin}
              onLogout={handleWorkspaceLogout}
            />
            <LessonsView
              lessons={lessonSummaries}
              selectedLesson={selectedLesson}
              loading={lessonCatalogLoading || lessonDetailLoading}
              busy={operationBusy}
              error={lessonError ? t(lessonError) : ""}
              t={t}
              onSelect={handleSelectLesson}
              onStart={handleStartLesson}
              onOpenProject={handleOpenLessonProject}
              onReset={handleResetLesson}
              onRetry={handleRetryLessons}
            />
          </>
        ) : (
       <section
         className="workspace"
        ref={mainSplitRef}
        style={{
          gridTemplateColumns: `minmax(0, ${mainRatio}fr) 8px minmax(0, ${1 - mainRatio}fr)`,
        }}
         aria-label={t("workspace")}
       >
           <section className="editor-zone" aria-label={t("codeEditor")}>
           <WorkspaceHeader
             mode={mode}
             user={user}
             logoutBusy={logoutBusy}
             logoutError={logoutError}
             languageBusy={languageBusy}
             languageError={languageError}
             onLanguage={onLanguage}
             availableLanguages={availableLanguages}
             t={t}
              onCode={() => setMode("code")}
              onLessons={handleEnterLessons}
              onAdmin={handleEnterAdmin}
             onLogout={handleWorkspaceLogout}
             projectControls={(
               <div className="project-controls">
                 <label htmlFor="project-select">{t("project")}</label>
                <select
                  id="project-select"
                  value={selectedProjectId ?? ""}
                  onChange={handleProjectSelection}
                  disabled={operationBusy || runLocked}
                >
                   {projectSummaries.length === 0 && <option value="">{t("noProjects")}</option>}
                  {projectSummaries.map((project) => (
                    <option key={project.id} value={project.id}>{project.name}</option>
                  ))}
                </select>
                  <button className="icon-control" type="button" onClick={handleNewProject} disabled={operationBusy || runLocked} aria-label={t("newProject")} title={t("newProject")}>🆕</button>
                  <button className="icon-control" type="button" onClick={handleRenameProject} disabled={operationBusy || runLocked || !hasLoadedProject} aria-label={t("rename")} title={t("rename")}>✏️</button>
                  <button className="icon-control" type="button" onClick={handleArchiveProject} disabled={operationBusy || runLocked || !hasLoadedProject} aria-label={t("archiveProject")} title={t("archiveProject")}>🗄️</button>
                  {projectState === "loading" && <span className="project-status" aria-live="polite">{t("loadingProjects")}</span>}
                  {projectState === "error" && <span className="project-status project-status-error" aria-live="polite">{t(PROJECT_ERROR)}</span>}
                  {operationError && <span className="project-status project-status-error" aria-live="polite">{t(operationError)}</span>}
                 {projectState === "ready" && projectSummaries.length === 0 && (
                    <span className="project-status" aria-live="polite">{t("createProjectToStart")}</span>
                 )}
                </div>
             )}
           />
            {noProjectGate ? (
             <section className="project-required-gate" aria-labelledby="project-required-title">
                <h1 id="project-required-title">{t("createProjectToBegin")}</h1>
                <p>{t("projectRequired")}</p>
                <button type="button" onClick={handleNewProject} disabled={operationBusy}>{t("createProject")}</button>
             </section>
           ) : <>
             <div className="tabs" role="tablist" aria-label={t("openFiles")}>
               <button className="tab tab-selected" type="button" role="tab" aria-selected="true">
                 main.py
               </button>
                <div className="execution-controls" aria-label={t("executionControls")}>
                 <button
                   className="icon-control execution-control run-control"
                   type="button"
                   onClick={runPython}
                   disabled={!hasLoadedProject || runtimeState === "loading" || runtimeState === "waiting-input" || runtimeState === "running"}
                    aria-label={t("run")}
                    title={t("run")}
                 >
                   ▶️
                 </button>
                 <button
                   className="icon-control execution-control"
                   type="button"
                   onClick={stepPython}
                   disabled={!hasLoadedProject || runtimeState === "loading" || runtimeState === "running" || runtimeState === "waiting-input"}
                    aria-label={t("step")}
                    title={t("step")}
                 >
                   ⏭️
                 </button>
                 <button
                   className="icon-control execution-control"
                   type="button"
                   onClick={pausePython}
                   disabled={runtimeState !== "running"}
                    aria-label={t("pause")}
                    title={t("pause")}
                 >
                   ⏸️
                 </button>
                 <button
                   className="icon-control execution-control stop-control"
                   type="button"
                   onClick={stopPython}
                   disabled={runtimeState !== "running" && runtimeState !== "paused" && runtimeState !== "waiting-input"}
                    aria-label={t("stop")}
                    title={t("stop")}
                 >
                   ⏹️
                 </button>
               </div>
             </div>
           <div
             className="editor-content"
             ref={assetSplitRef}
             style={{ gridTemplateRows: `minmax(0, ${1 - assetRatio}fr) 8px minmax(0, ${assetRatio}fr)` }}
           >
             <div
               className="monaco-row"
               onDragOver={handleEditorDragOver}
               onDrop={handleEditorDrop}
              >
                <div className="editor-host">
                  {stagedProposal !== null && (
                    <section className="code-proposal" aria-label={t("codeProposal")}>
                      <div className="code-proposal-heading">
                        <h2>{t("codeProposal")}</h2>
                        <span>{t("proposalRange", { count: stagedProposal.startLine, path: stagedProposal.endLine })}</span>
                      </div>
                      <div className="code-proposal-diff">
                        <div className="code-proposal-part code-proposal-removed">
                          <strong>{t("proposalRemoved")}</strong>
                          <pre>{stagedProposal.oldText}</pre>
                        </div>
                        <div className="code-proposal-part code-proposal-added">
                          <strong>{t("proposalAdded")}</strong>
                          <pre>{stagedProposal.newText}</pre>
                        </div>
                      </div>
                      <details ref={proposalExplanationRef}>
                        <summary>{t("proposalExplanation")}</summary>
                        <p>{stagedProposal.explanation}</p>
                      </details>
                      <div className="code-proposal-controls">
                        <button type="button" onClick={acceptStagedProposal}>{t("acceptProposal")}</button>
                        <button type="button" onClick={rejectStagedProposal}>{t("rejectProposal")}</button>
                        <button type="button" onClick={explainStagedProposal}>{t("explainProposal")}</button>
                      </div>
                    </section>
                  )}
                  <Editor
                   language="python"
                    value={source}
                     onChange={(value) => updateSource(value ?? "")}
                     onMount={(editor) => {
                       editorRef.current = editor;
                       editor.onKeyDown((event) => {
                         if ((event.ctrlKey || event.metaKey)
                           && (event.keyCode === monaco.KeyCode.KeyZ || event.keyCode === monaco.KeyCode.KeyY)) {
                           setStagedProposal(null);
                         }
                       });
                     }}
                   theme="vs-dark"
                   height="100%"
                   options={{
                     automaticLayout: true,
                     fontSize: 16,
                     minimap: { enabled: false },
                     dropIntoEditor: { enabled: false },
                   }}
                 />
               </div>
             </div>
             <div
               className="splitter splitter-assets"
               role="separator"
               tabIndex={0}
               aria-orientation="horizontal"
               aria-valuemin={10}
               aria-valuemax={50}
               aria-valuenow={Math.round(assetRatio * 100)}
                aria-label={t("resizeEditorAssets")}
               onPointerDown={handleAssetPointerDown}
               onPointerMove={handleAssetPointerMove}
               onPointerUp={releasePointer}
               onPointerCancel={releasePointer}
               onKeyDown={handleAssetKeyDown}
             >
               <span aria-hidden="true" />
             </div>
              <div className="lower-panel">
                  <div className="lower-tabs" role="tablist" aria-label={t("lowerEditorPanel")}>
                    <button className={`tab ${lowerTab === "goals" ? "tab-selected" : ""}`} type="button" role="tab" aria-selected={lowerTab === "goals"} onClick={() => setLowerTab("goals")}>{t("goals")}</button>
                    <button className={`tab ${lowerTab === "variables" ? "tab-selected" : ""}`} type="button" role="tab" aria-selected={lowerTab === "variables"} onClick={() => setLowerTab("variables")}>{t("variables")}</button>
                    <button className={`tab ${lowerTab === "assets" ? "tab-selected" : ""}`} type="button" role="tab" aria-selected={lowerTab === "assets"} onClick={() => setLowerTab("assets")}>{t("myAssets")}</button>
                 </div>
                 {lowerTab === "goals" ? (
                    <section className="goals-panel" aria-label={t("projectGoals")}>
                     <textarea
                       className="goals-editor"
                        aria-label={t("projectGoals")}
                       value={goals}
                       maxLength={2000}
                       readOnly={activeProject?.goals_read_only === true}
                       aria-readonly={activeProject?.goals_read_only === true ? "true" : undefined}
                       onChange={(event) => {
                         const value = event.target.value;
                         goalsRef.current = value;
                         setGoals(value);
                       }}
                     />
                   </section>
                 ) : lowerTab === "variables" ? (
                   <section className="variables-panel" aria-label={t("variables")}>
                     {variables.length === 0 ? <p className="variables-empty">{t("variablesEmpty")}</p> : (
                       <div className="variables-table" role="table" aria-label={t("programVariables")}>
                         <div className="variables-row variables-heading" role="row"><span>{t("name")}</span><span>{t("type")}</span><span>{t("value")}</span><span>{t("latestChange")}</span></div>
                        {variables.map((variable) => {
                          const change = variableChanges.find((item) => item.name === variable.name);
                          const latestChange = latestVariableChanges[variable.name];
                          return <div className={`variables-row${change ? " variables-row-changed" : ""}`} role="row" key={variable.name}>
                           <span>{variable.name}</span><span>{variable.type}</span><span>{variable.value}</span><span>{latestChange?.kind === "created" ? t("created") : latestChange ? `${latestChange.property === undefined ? "" : `${latestChange.property} `}${latestChange.previous?.value} → ${latestChange.current.value}` : "—"}</span>
                          </div>;
                        })}
                      </div>
                    )}
                  </section>
                ) : (
                <section className="asset-panel" aria-label={t("myAssets")}>
                <div className="asset-column">
                 <div className="asset-heading">
                    <h2>{t("myAssets")}</h2>
                   <label className="asset-upload">
                      <span>{t("uploadFile")}</span>
                     <input type="file" onChange={handleGlobalUpload} disabled={runLocked} />
                   </label>
                 </div>
                 <div className="asset-list">
                    {globalAssets.length === 0 && <p className="asset-empty">{t("noAssets")}</p>}
                    {globalAssets.map((asset) => (
                        <div
                         className={`asset-row${runLocked ? " asset-row-disabled" : ""}`}
                         key={asset.id}
                         draggable={!runLocked && activeProjectReady}
                         onDragStart={(event) => handleAssetDragStart({ kind: "global", assetId: asset.id, path: asset.path }, event)}
                       >
                         <span className="asset-name">assets/{asset.path}</span>
                           <span className="asset-meta">{asset.size_bytes} bytes · {asset.media_type}</span>
                           <button type="button" onClick={() => handleInsertAsset({ kind: "global", assetId: asset.id, path: asset.path })} disabled={!activeProjectReady || runLocked}>{t("insertPath")}</button>
                           <button type="button" onClick={() => handleDeleteGlobal(asset)} disabled={runLocked}>{t("delete")}</button>
                        </div>
                    ))}
                 </div>
               </div>
                {assetError && <p className="asset-error" aria-live="polite">{t(assetError)}</p>}
              </section>)}
              </div>
           </div>
           </>}
          </section>

        {!noProjectGate && <>
         <div
          className="splitter splitter-main"
          role="separator"
          tabIndex={0}
          aria-orientation="vertical"
          aria-valuemin={25}
          aria-valuemax={75}
          aria-valuenow={Math.round(mainRatio * 100)}
           aria-label={t("resizeEditorRight")}
          onPointerDown={handleMainPointerDown}
          onPointerMove={handleMainPointerMove}
          onPointerUp={releasePointer}
          onPointerCancel={releasePointer}
          onKeyDown={handleMainKeyDown}
        >
          <span aria-hidden="true" />
        </div>

        <section
          className="right-zone"
          ref={rightSplitRef}
          style={{
            gridTemplateRows: `minmax(0, ${rightRatio}fr) 8px minmax(0, ${1 - rightRatio}fr)`,
          }}
           aria-label={t("tutorPanels")}
        >
           <section className="panel output-panel" aria-labelledby="output-title">
             <div className="panel-heading output-heading">
                <h2 id="output-title">{t("programOutput")}</h2>
                <div className="output-tabs" role="tablist" aria-label={t("programOutput")}>
                 <button
                   id="console-tab"
                   className={`tab ${outputTab === "console" ? "tab-selected" : ""}`}
                   type="button"
                   role="tab"
                   aria-selected={outputTab === "console"}
                   aria-controls="console-tab-panel"
                    onClick={() => selectOutputTab("console")}
                 >
                    {t("console")}
                 </button>
                 <button
                   id="graphics-tab"
                   className={`tab ${outputTab === "graphics" ? "tab-selected" : ""}`}
                   type="button"
                   role="tab"
                   aria-selected={outputTab === "graphics"}
                   aria-controls="graphics-tab-panel"
                    onClick={() => { setOutputTab("graphics"); window.setTimeout(() => document.querySelector<HTMLCanvasElement>(".graphics-canvas-host canvas")?.focus(), 0); }}
                 >
                    {t("graphics")}
                 </button>
               </div>
               </div>
              <div className="output-body">
                {outputTab === "console" ? (
                  <div id="console-tab-panel" className="console-tab-panel" role="tabpanel" aria-labelledby="console-tab">
                      <textarea
                        ref={inputRef}
                        className="console-transcript"
                        aria-label={t("orderedTranscript")}
                        value={renderedConsoleValue}
                        readOnly={runtimeState !== "waiting-input"}
                        onChange={handleInputChange}
                        onKeyDown={handleInputKeyDown}
                      />
                  </div>
               ) : (
                 <div id="graphics-tab-panel" className="graphics-tab-panel" role="tabpanel" aria-labelledby="graphics-tab">
                      <GraphicsCanvas commands={graphicsCommands} assetUrls={assetUrls} accessibilityLabel={t("graphics")} onKeyDown={graphicsKeyDown} onKeyUp={graphicsKeyUp} onBlur={clearFocusedGraphicsState} onPointerInteraction={sendPointerInteraction} dragEligibleSpriteIds={dragEligibleSpriteIds} interactionEnabled={activeRequestIdRef.current !== null && (runtimeState === "running" || eventIdle)} interactionCancelVersion={interactionCancelVersion} onOutOfViewSpritePaths={setOutOfViewSpritePaths} />
                      {outOfViewSpritePaths.length > 0 && <p className="graphics-status" role="status">{outOfViewSpritePaths.map((path) => t("spriteOutsideScreen", { name: path })).join(" ")}</p>}
                 </div>
               )}
             </div>
           </section>

          <div
            className="splitter splitter-right"
            role="separator"
            tabIndex={0}
            aria-orientation="horizontal"
            aria-valuemin={25}
            aria-valuemax={75}
            aria-valuenow={Math.round(rightRatio * 100)}
            aria-label={t("resizeOutputTutor")}
            onPointerDown={handleRightPointerDown}
            onPointerMove={handleRightPointerMove}
            onPointerUp={releasePointer}
            onPointerCancel={releasePointer}
            onKeyDown={handleRightKeyDown}
          >
            <span aria-hidden="true" />
          </div>

            <section className="panel chat-panel" aria-label={t("aiTutor")}>
               <div className="chat-transcript" role="log" aria-live="polite" aria-label={t("tutorConversation")}>
                {chatMessages.length === 0 && (
                   <p className="chat-empty">{t("askTutor")}</p>
                )}
                 {chatMessages.map((message) => {
                   if (message.role === "assistant" && message.text.length === 0) {
                     return null;
                   }

                   return (
                   <article
                     className={`chat-message chat-message-${message.role}`}
                     key={message.id}
                      aria-label={message.role === "user" ? t("learnerMessage") : t("tutorMessage")}
                   >
                      {message.role === "user" ? (
                        user.avatar === null ? (
                          <span className="chat-message-emoji" aria-hidden="true">🧑‍🎓</span>
                        ) : (
                          <img className="chat-message-avatar" src={`/assets/avatar/${user.avatar}.png`} alt="" aria-hidden="true" />
                        )
                      ) : (
                        <img className="chat-message-avatar" src="/assets/avatar/tutor.png" alt="" aria-hidden="true" />
                     )}
                       <div className="chat-message-content">
                        {message.text && (message.role === "user" ? (
                          <p className="chat-message-text">
                           {message.text.split(/\r?\n/).map((line, index) => line === ""
                             ? <span className="chat-message-blank-line" aria-hidden="true" key={index} />
                             : <span className="chat-message-line" key={index}>{line}</span>)}
                         </p>
                        ) : (
                          <div className="chat-message-text">
                             <ReactMarkdown remarkPlugins={[remarkGfm, remarkBreaks]} components={assistantMarkdownComponents}>{message.text}</ReactMarkdown>
                           </div>
                         ))}
                        {message.role === "assistant" && (
                         <button
                           className="chat-audio-control"
                           type="button"
                           disabled={message.outcome !== "completed" || !message.speech_available || loadingMessageId === message.id}
                            onClick={() => message.id === playingMessageId ? clearAudio() : playTutorSpeech(currentProjectIdRef.current!, message.id)}
                           aria-label={message.id === playingMessageId ? "Stop speech" : "Play speech"}
                         >
                           {message.id === playingMessageId ? "⏹️" : "▶️"}
                         </button>
                       )}
                       </div>
                   </article>
                   );
                 })}
                 <div ref={chatTranscriptEndRef} aria-hidden="true" />
               </div>
                 <form className="chat-compose" onSubmit={submitTutorQuestion}>
                 <div className="chat-input">
                   <textarea
                    id="tutor-question"
                     aria-label={t("askQuestion")}
                    value={chatInput}
                    maxLength={8_000}
                    disabled={chatRequestActive}
                    onChange={(event) => setChatInput(event.target.value)}
                    onKeyDown={handleTutorQuestionKeyDown}
                     rows={2}
                   />
                 </div>
                    <div className="chat-compose-controls">
                      <button className="chat-sound-control" type="button" onClick={toggleSound} aria-label={soundOn ? "Turn sound off" : "Turn sound on"} title={soundOn ? "Turn sound off" : "Turn sound on"}>
                        {soundOn ? "🔊" : "🔇"}
                      </button>
                      <button
                        type={chatRequestActive ? "button" : "submit"}
                        className={`chat-submit${chatRequestActive ? " chat-stop" : ""}`}
                        onClick={chatRequestActive ? stopTutorResponse : undefined}
                        disabled={!chatRequestActive && chatInput.trim().length === 0}
                        aria-label={chatControlLabel}
                        title={chatControlLabel}
                      >
                          <ControlIcon kind={chatRequestActive ? "stop" : "send"} />
                      </button>
                    </div>
               </form>
           </section>
        </section>
        </>}
       </section>
       )}
     </main>
  );
}
