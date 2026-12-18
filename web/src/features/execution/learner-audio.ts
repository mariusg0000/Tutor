// WHAT: Plays authenticated learner audio independently from Tutor speech.
// HOW: A generation token cancels in-flight fetch/decode work; paused Web Audio sources resume from elapsed buffer time.
import { fetchAssetContent } from "../../api";
import type { AudioCommand } from "./interpreter";

export class LearnerAudioController {
  private context: AudioContext | null = null;
  private source: AudioBufferSourceNode | null = null;
  private gain: GainNode | null = null;
  private buffer: AudioBuffer | null = null;
  private assetId: string | null = null;
  private loop = false;
  private volume = 1;
  private offset = 0;
  private startedAt = 0;
  private paused = false;
  private token = 0;
  private abort: AbortController | null = null;

  unlock(): void {
    this.context ??= new AudioContext();
    if (this.context.state === "suspended") void this.context.resume().catch(() => {});
  }

  async command(command: AudioCommand, onFailure: (message: string) => void): Promise<void> {
    this.stop();
    if (command.type === "stop-sound") return;
    this.unlock();
    const token = this.token;
    const context = this.context;
    const abort = new AbortController();
    this.abort = abort;
    try {
      const blob = await fetchAssetContent(command.assetId, abort.signal);
      const bytes = await blob.arrayBuffer();
      await context!.resume();
      const decoded = await context!.decodeAudioData(bytes);
      if (token !== this.token) return;
      this.assetId = command.assetId;
      this.buffer = decoded;
      this.loop = command.loop;
      this.volume = command.volume;
      this.offset = 0;
      this.startSource();
    } catch (error) {
      if (token === this.token) onFailure(error instanceof Error ? error.message : "Unable to play audio asset.");
    }
  }

  pause(): void {
    if (!this.source || !this.context || !this.buffer) return;
    this.offset = (this.offset + this.context.currentTime - this.startedAt) % this.buffer.duration;
    if (this.loop) this.offset %= this.buffer.duration;
    this.source.onended = null;
    this.source.stop();
    this.source.disconnect();
    this.source = null;
    this.paused = true;
  }

  async resume(onFailure: (message: string) => void): Promise<void> {
    if (!this.paused || !this.context) return;
    try {
      await this.context.resume();
      this.paused = false;
      this.startSource();
    } catch (error) {
      onFailure(error instanceof Error ? error.message : "Unable to resume audio playback.");
    }
  }

  stop(): void {
    this.token += 1;
    this.abort?.abort();
    this.abort = null;
    if (this.source) { this.source.onended = null; try { this.source.stop(); } catch { /* already ended */ } this.source.disconnect(); }
    this.source = null;
    this.gain?.disconnect();
    this.gain = null;
    this.buffer = null;
    this.assetId = null;
    this.paused = false;
    this.offset = 0;
  }

  close(): void { this.stop(); void this.context?.close(); this.context = null; }

  private startSource(): void {
    if (!this.context || !this.buffer || !this.assetId) return;
    const source = this.context.createBufferSource();
    const gain = this.context.createGain();
    source.buffer = this.buffer;
    source.loop = this.loop;
    gain.gain.value = this.volume;
    source.connect(gain);
    gain.connect(this.context.destination);
    this.source = source;
    this.gain = gain;
    this.startedAt = this.context.currentTime;
    source.onended = () => { if (this.source === source && !this.loop) this.stop(); };
    source.start(0, this.offset);
  }
}
