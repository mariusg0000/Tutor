// WHAT: Verifies browser-owned learner audio lifecycle and stale asynchronous work handling.
// HOW: Mocks authenticated asset loading and Web Audio nodes with deterministic local fixtures.
import { beforeEach, describe, expect, it, vi } from "vitest";
import { fetchAssetContent } from "../../api";
import { LearnerAudioController } from "./learner-audio";

vi.mock("../../api", () => ({ fetchAssetContent: vi.fn() }));

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((resolvePromise, rejectPromise) => { resolve = resolvePromise; reject = rejectPromise; });
  return { promise, resolve, reject };
}

describe("LearnerAudioController", () => {
  const buffer = { duration: 10 } as AudioBuffer;
  let sources: Array<{ buffer: AudioBuffer | null; loop: boolean; start: ReturnType<typeof vi.fn>; stop: ReturnType<typeof vi.fn>; disconnect: ReturnType<typeof vi.fn>; connect: ReturnType<typeof vi.fn>; onended: (() => void) | null }>;
  let gains: Array<{ gain: { value: number }; disconnect: ReturnType<typeof vi.fn>; connect: ReturnType<typeof vi.fn> }>;
  let context: AudioContext & { currentTime: number; resume: ReturnType<typeof vi.fn>; decodeAudioData: ReturnType<typeof vi.fn>; close: ReturnType<typeof vi.fn> };

  beforeEach(() => {
    vi.clearAllMocks();
    sources = [];
    gains = [];
    context = {
      state: "suspended",
      currentTime: 0,
      destination: {},
      resume: vi.fn(async () => undefined),
      decodeAudioData: vi.fn(async () => buffer),
      close: vi.fn(async () => undefined),
      createBufferSource: vi.fn(() => {
        const source = { buffer: null, loop: false, start: vi.fn(), stop: vi.fn(), disconnect: vi.fn(), connect: vi.fn(), onended: null };
        sources.push(source);
        return source;
      }),
      createGain: vi.fn(() => {
        const gain = { gain: { value: 1 }, disconnect: vi.fn(), connect: vi.fn() };
        gains.push(gain);
        return gain;
      }),
    } as unknown as typeof context;
    vi.stubGlobal("AudioContext", class { constructor() { return context; } });
    vi.mocked(fetchAssetContent).mockResolvedValue(new Blob(["audio"]));
  });

  it("replaces the previous sound and configures loop and gain", async () => {
    const controller = new LearnerAudioController();
    await controller.command({ type: "play", assetId: "first", loop: false, volume: 1 }, vi.fn());
    const first = sources[0]!;
    await controller.command({ type: "play-loop", assetId: "second", loop: true, volume: 0.35 }, vi.fn());
    expect(first.stop).toHaveBeenCalledOnce();
    expect(sources).toHaveLength(2);
    expect(sources[1]?.loop).toBe(true);
    expect(gains[1]?.gain.value).toBe(0.35);
    controller.close();
  });

  it("ignores delayed fetch and decode work after stop or stop_sound", async () => {
    const fetchResult = deferred<Blob>();
    vi.mocked(fetchAssetContent).mockReturnValueOnce(fetchResult.promise);
    const controller = new LearnerAudioController();
    const report = vi.fn();
    const loading = controller.command({ type: "play", assetId: "late-fetch", loop: false, volume: 1 }, report);
    controller.stop();
    fetchResult.resolve(new Blob(["late"]));
    await loading;
    expect(sources).toHaveLength(0);
    expect(report).not.toHaveBeenCalled();

    const decodeResult = deferred<AudioBuffer>();
    vi.mocked(context.decodeAudioData).mockReturnValueOnce(decodeResult.promise);
    const decoding = controller.command({ type: "play", assetId: "late-decode", loop: false, volume: 1 }, report);
    await Promise.resolve(); await Promise.resolve(); await Promise.resolve();
    expect(context.decodeAudioData).toHaveBeenCalledOnce();
    await controller.command({ type: "stop-sound" }, report);
    decodeResult.resolve(buffer);
    await decoding;
    expect(sources).toHaveLength(0);
    expect(report).not.toHaveBeenCalled();
    controller.close();
  });

  it("reports a current failure but suppresses a stale failure after replacement", async () => {
    const staleFetch = deferred<Blob>();
    vi.mocked(fetchAssetContent).mockReturnValueOnce(staleFetch.promise).mockResolvedValueOnce(new Blob(["current"]));
    const controller = new LearnerAudioController();
    const staleFailure = vi.fn();
    const currentFailure = vi.fn();
    const stale = controller.command({ type: "play", assetId: "stale", loop: false, volume: 1 }, staleFailure);
    await controller.command({ type: "play", assetId: "current", loop: false, volume: 1 }, currentFailure);
    staleFetch.reject(new Error("stale fetch failed"));
    await stale;
    expect(staleFailure).not.toHaveBeenCalled();

    vi.mocked(fetchAssetContent).mockRejectedValueOnce(new Error("current fetch failed"));
    await controller.command({ type: "play", assetId: "failure", loop: false, volume: 1 }, currentFailure);
    expect(currentFailure).toHaveBeenCalledWith("current fetch failed");
    controller.close();
  });

  it("pauses and resumes from the elapsed buffer offset", async () => {
    const controller = new LearnerAudioController();
    await controller.command({ type: "play", assetId: "audio", loop: false, volume: 1 }, vi.fn());
    context.currentTime = 4;
    controller.pause();
    expect(sources[0]?.stop).toHaveBeenCalledOnce();
    await controller.resume(vi.fn());
    expect(sources).toHaveLength(2);
    expect(sources[1]?.start).toHaveBeenCalledWith(0, 4);
    controller.close();
  });

  it("closes its owned AudioContext on dispose", () => {
    const controller = new LearnerAudioController();
    controller.unlock();
    controller.close();
    expect(context.close).toHaveBeenCalledOnce();
  });
});
